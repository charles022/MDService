package edge

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// The registry persists only paired device grants keyed by a digest. Browser
// grants, session cookies and unredeemed tickets never leave memory.
type device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type pairing struct {
	User   string
	Origin string
	Device device
}

func OpenBindings(state, upstream, host string) (*BrowserBindings, error) {
	b := NewBrowserBindings()
	b.state = state
	b.checkSession = func(ctx context.Context, s browserSession) error {
		req, err := http.NewRequestWithContext(ctx, "GET", "http://"+upstream+"/index.php/apps/mdmedia/session", nil)
		if err != nil {
			return err
		}
		req.Host = host
		req.Header.Set("Cookie", s.cookies)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Accept", "application/json")
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var identity struct{ User, Origin string }
		if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&identity) != nil ||
			identity.User != s.user || identity.Origin != s.origin {
			return ErrUnauthorized
		}
		return nil
	}
	if state == "" {
		return b, nil
	}
	info, err := os.Lstat(state)
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return nil, errors.New("unsafe device registry")
	}
	data, err := os.ReadFile(state)
	if err != nil {
		return nil, err
	}
	var grants map[string]pairing
	if err = json.Unmarshal(data, &grants); err != nil || grants == nil {
		return nil, errors.New("invalid device registry")
	}
	for key, p := range grants {
		digest, err := hex.DecodeString(key)
		if err != nil || len(digest) != 32 || p.User == "" || p.Device.ID == "" || p.Origin == "" {
			return nil, errors.New("invalid device grant")
		}
		b.credentials[[32]byte(digest)] = credential{pairing: p}
	}
	return b, nil
}

func (b *BrowserBindings) save() error {
	if b.state == "" {
		return nil
	}
	grants := make(map[string]pairing)
	for digest, c := range b.credentials {
		if c.portal == "" {
			grants[hex.EncodeToString(digest[:])] = c.pairing
		}
	}
	dir, err := os.Open(filepath.Dir(b.state))
	if err != nil {
		return err
	}
	defer dir.Close()
	f, err := os.CreateTemp(dir.Name(), ".devices-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = json.NewEncoder(f).Encode(grants); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), b.state); err != nil {
		return err
	}
	return dir.Sync()
}

// Only the Nextcloud Unix socket can enumerate or revoke devices. It cannot
// issue grants, read digests or obtain bearer credentials.
func (b *BrowserBindings) Devices() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /devices/{uid}", func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		list := []device{}
		for _, c := range b.credentials {
			if c.portal == "" && c.User == r.PathValue("uid") {
				list = append(list, c.Device)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	})
	revoke := func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		uid, id := r.PathValue("uid"), r.PathValue("id")
		if id == "" {
			for key, s := range b.browsers {
				if s.user == uid {
					b.remove(key)
				}
			}
		}
		for key, c := range b.credentials {
			if c.User == uid && (id == "" || c.Device.ID == id) {
				delete(b.credentials, key)
			}
		}
		if err := b.save(); err != nil {
			b.unhealthy = true
			http.Error(w, "Device storage unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	}
	mux.HandleFunc("DELETE /devices/{uid}", revoke)
	mux.HandleFunc("DELETE /devices/{uid}/{id}", revoke)
	return mux
}

type sessionProbe struct {
	done chan struct{}
	err  error
}

// Requests sharing a portal session also share its in-flight check. Retain
// no positive cache: the next check observes revocation immediately.
func (b *BrowserBindings) liveSession(ctx context.Context, portal string, s browserSession) error {
	if b.checkSession == nil {
		return nil
	}
	b.mu.Lock()
	if current, ok := b.browsers[portal]; !ok || current != s {
		b.mu.Unlock()
		return ErrUnauthorized
	}
	probe := b.probes[portal]
	if probe == nil {
		probe = &sessionProbe{done: make(chan struct{})}
		b.probes[portal] = probe
		go func() {
			// A canceled thumbnail request must not cancel playback's proof.
			shared, cancel := context.WithTimeout(context.Background(), 1300*time.Millisecond)
			defer cancel()
			err := b.checkSession(shared, s)
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.probes[portal] != probe {
				err = ErrUnauthorized
			} else {
				delete(b.probes, portal)
			}
			probe.err = err
			close(probe.done)
		}()
	}
	b.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-probe.done:
		return probe.err
	}
}
