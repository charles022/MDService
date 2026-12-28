package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdservice/internal/edge"
)

func TestHotAdditionAndAuthorityCollisions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	origin := strings.TrimPrefix(server.URL, "http://")
	file := filepath.Join(t.TempDir(), "routes.json")
	configs := map[string]route{}
	bindings := edge.NewBrowserBindings()
	load := func(previous *routing) (*routing, error) {
		data, err := json.Marshal(configs)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		return loadRoutes(file, "files.test", origin, bindings, nil, previous)
	}
	configs["alpha"] = route{"alpha.test", origin, 1}
	before, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	configs["bravo"] = route{"bravo.test", origin, 1}
	after, err := load(before)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"alpha.test", "bravo.test"} {
		w := httptest.NewRecorder()
		after.handlers[host].ServeHTTP(w, httptest.NewRequest("GET", "https://"+host+"/System/Info/Public", nil))
		if w.Code != 204 {
			t.Fatal("unavailable after reload")
		}
	}
	configs["bravo"] = configs["alpha"]
	if _, err := load(after); err == nil {
		t.Fatal("duplicate household authority accepted")
	}
}
