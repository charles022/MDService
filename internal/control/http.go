package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// ControlHandler is mounted only on the private operator Unix socket.
func ControlHandler(journal *Journal) http.Handler {
	mux := http.NewServeMux()
	addStatusRoute(mux, journal)
	mux.HandleFunc("GET /households/{id}", func(w http.ResponseWriter, r *http.Request) {
		household, err := journal.Status(r.PathValue("id"))
		writeControl(w, household, err)
	})
	mux.HandleFunc("POST /households/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeControl(w, struct{}{}, journal.Create(r.PathValue("id")))
	})
	addEventRoutes(mux, journal)
	mux.HandleFunc("POST /households/{id}/expire", func(w http.ResponseWriter, r *http.Request) {
		writeControl(w, struct{}{}, journal.Expire(r.PathValue("id")))
	})
	mux.HandleFunc("POST /households/{id}/publish", func(w http.ResponseWriter, r *http.Request) {
		var change struct{ Revision uint64 }
		if !readControl(w, r, &change) {
			return
		}
		writeControl(w, struct{}{}, journal.Publish(r.PathValue("id"), change.Revision))
	})
	mux.HandleFunc("POST /households/{id}/stage", func(w http.ResponseWriter, r *http.Request) {
		var change struct {
			Revision uint64
			Members  map[string]Member
			Direct   grants
		}
		if !readControl(w, r, &change) {
			return
		}
		writeControl(w, struct{}{}, journal.stage(r.PathValue("id"), change.Revision, change.Members, change.Direct))
	})
	return mux
}

// StatusHandler is only mounted on the gateway socket. It cannot return
// operation IDs, alter the journal or publish a view.
func StatusHandler(journal *Journal) http.Handler {
	mux := http.NewServeMux()
	addStatusRoute(mux, journal)
	return mux
}

func addStatusRoute(mux *http.ServeMux, journal *Journal) {
	mux.HandleFunc("GET /households/{id}/members/{uid}/direct/{item}", func(w http.ResponseWriter, r *http.Request) {
		epoch, err := journal.itemRevision(r.PathValue("id"), r.PathValue("uid"), r.PathValue("item"), true)
		writeControl(w, epoch, err)
	})
	mux.HandleFunc("GET /households/{id}/members/{uid}/items/{item}", func(w http.ResponseWriter, r *http.Request) {
		epoch, err := journal.itemRevision(r.PathValue("id"), r.PathValue("uid"), r.PathValue("item"), false)
		writeControl(w, epoch, err)
	})
	mux.HandleFunc("GET /households/{id}/members/{uid}", func(w http.ResponseWriter, r *http.Request) {
		household, err := journal.Status(r.PathValue("id"))
		writeControl(w, household.Authorized(r.PathValue("uid")), err)
	})
}

// EventHandler is mounted on a separate socket for Nextcloud. It cannot mark
// a view ready or access the reconciliation journal.
func EventHandler(journal *Journal) http.Handler {
	mux := http.NewServeMux()
	addEventRoutes(mux, journal)
	return mux
}

func addEventRoutes(mux *http.ServeMux, journal *Journal) {
	mux.HandleFunc("POST /households/{id}/begin", func(w http.ResponseWriter, r *http.Request) {
		var change struct {
			Members []string
			Source  string
			Share   string
		}
		if r.ContentLength != 0 && !readControl(w, r, &change) {
			return
		}
		operation, err := journal.start(r.PathValue("id"), change.Members, change.Source, change.Share)
		writeControl(w, map[string]string{"operation": operation}, err)
	})
	mux.HandleFunc("POST /households/{id}/end", func(w http.ResponseWriter, r *http.Request) {
		var change struct{ Operation string }
		if !readControl(w, r, &change) {
			return
		}
		writeControl(w, struct{}{}, journal.End(r.PathValue("id"), change.Operation))
	})
}

func readControl(w http.ResponseWriter, r *http.Request, payload any) bool {
	limit := int64(1 << 20)
	if strings.HasSuffix(r.URL.Path, "/stage") {
		limit = 128 << 20
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(payload); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid control request", http.StatusBadRequest)
		return false
	}
	return true
}

func writeControl(w http.ResponseWriter, payload any, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		http.Error(w, "Item is not authorized", http.StatusForbidden)
	case errors.Is(err, ErrMissing):
		http.Error(w, "Unknown household", http.StatusNotFound)
	case errors.Is(err, ErrConflict):
		http.Error(w, "Reconciliation revision changed or writes remain open", http.StatusConflict)
	case err != nil:
		http.Error(w, "Control request failed", http.StatusServiceUnavailable)
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func Client(socket string) *http.Client {
	return &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socket)
			},
		},
	}
}

func CheckRevision(ctx context.Context, client *http.Client, id, member string, media ...*http.Request) (uint64, error) {
	if !validID.MatchString(id) || !validID.MatchString(member) {
		return 0, errors.New("invalid household")
	}
	endpoint := "http://manager/households/" + id + "/members/" + member
	if len(media) == 1 {
		if item := DirectItem(media[0]); item != "" {
			endpoint += "/direct/" + item
		}
	}
	return checkEpoch(ctx, client, endpoint)
}

// CheckItemRevision requires both a fresh member view and an item in its
// verified projection. Segmented or dynamic delivery gets no direct exception.
func CheckItemRevision(ctx context.Context, client *http.Client, id, member, item string) (uint64, error) {
	if !validID.MatchString(id) || !validID.MatchString(member) || !jellyfinID.MatchString(item) {
		return 0, ErrForbidden
	}
	return checkEpoch(ctx, client, "http://manager/households/"+id+"/members/"+member+"/items/"+item)
}

func checkEpoch(ctx context.Context, client *http.Client, endpoint string) (uint64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusForbidden {
		return 0, ErrForbidden
	}
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("control service HTTP %d", response.StatusCode)
	}
	var epoch uint64
	if err := json.NewDecoder(io.LimitReader(response.Body, 64)).Decode(&epoch); err != nil {
		return 0, err
	}
	if epoch == 0 {
		return 0, errors.New("member library is unavailable")
	}
	return epoch, nil
}

func ControlRequest(client *http.Client, method, path, body string) ([]byte, error) {
	request, err := http.NewRequest(method, "http://manager"+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("control service HTTP %d", response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, 1<<20))
}
