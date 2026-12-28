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
	mux.HandleFunc("GET /households/{id}", func(w http.ResponseWriter, r *http.Request) {
		household, err := journal.Status(r.PathValue("id"))
		writeControl(w, household, err)
	})
	mux.HandleFunc("POST /households/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeControl(w, struct{}{}, journal.Create(r.PathValue("id")))
	})
	addEventRoutes(mux, journal)
	mux.HandleFunc("POST /households/{id}/publish", func(w http.ResponseWriter, r *http.Request) {
		var change struct{ Revision uint64 }
		if !readControl(w, r, &change) {
			return
		}
		writeControl(w, struct{}{}, journal.Publish(r.PathValue("id"), change.Revision))
	})
	return mux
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
		operation, err := journal.Begin(r.PathValue("id"))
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
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(payload); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid control request", http.StatusBadRequest)
		return false
	}
	return true
}

func writeControl(w http.ResponseWriter, payload any, err error) {
	switch {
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

func CheckRevision(ctx context.Context, client *http.Client, id string) (uint64, error) {
	if !validID.MatchString(id) {
		return 0, errors.New("invalid household")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://manager/households/"+id, nil)
	if err != nil {
		return 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("control service HTTP %d", response.StatusCode)
	}
	var household Household
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&household); err != nil {
		return 0, err
	}
	if !household.Ready() {
		return 0, errors.New("household media is being reconciled")
	}
	return household.Revision, nil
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
