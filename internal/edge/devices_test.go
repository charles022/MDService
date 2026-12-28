package edge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDeviceRestartRevocationAndOrigin(t *testing.T) {
	state := filepath.Join(t.TempDir(), "devices.json")
	load := func() *BrowserBindings {
		b, err := OpenBindings(state, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := load()
	user, id, token := randomID(), randomID(), randomID()
	origin := "https://" + randomID() + ".test"
	b.credentials[sha256.Sum256([]byte(token))] = credential{pairing: pairing{User: user, Origin: origin, Device: device{ID: id, Name: randomID()}}}
	if err := b.save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(state)
	if err != nil || bytes.Contains(data, []byte(token)) {
		t.Fatal("unsafe registry")
	}
	b = load()
	req := httptest.NewRequest("GET", origin+"/Users/Me", nil)
	req.Header.Set("X-Emby-Token", token)
	check := func(want bool) {
		t.Helper()
		got, err := b.Identity(context.Background(), req)
		if (err == nil && got == user) != want {
			t.Fatal("unexpected device decision")
		}
	}
	check(true)
	host := req.Host
	req.Host = randomID() + ".test"
	check(false)
	req.Host = host
	remove := func(uid string) {
		r := httptest.NewRecorder()
		b.Devices().ServeHTTP(r, httptest.NewRequest("DELETE", "/devices/"+uid+"/"+id, nil))
		if r.Code != 200 {
			t.Fatal(r.Code)
		}
	}
	remove(randomID())
	check(true)
	remove(user)
	check(false)
	b = load()
	check(false)
}

func TestFilesRestrictions(t *testing.T) {
	handler := FilesPolicy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, area := range []string{"principals", "addressbooks", "calendars", "files", "uploads", "versions", "trashbin"} {
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, httptest.NewRequest("PROPFIND", "/remote.php/dav/"+area+"/"+randomID(), nil))
		if (r.Code == 204) != (area == "files" || area == "uploads" || area == "versions" || area == "trashbin") {
			t.Fatal(area)
		}
	}
}

func TestStreamLimit(t *testing.T) {
	entered, release := make(chan struct{}, 1), make(chan struct{})
	handler := LimitStreams(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(204)
	}), 1)
	request := func() int {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/Videos/"+randomID()+"/stream", nil))
		return w.Code
	}
	done := make(chan int)
	go func() { done <- request() }()
	<-entered
	if request() != 429 {
		t.Fatal("excess stream admitted")
	}
	close(release)
	if <-done != 204 || request() != 204 {
		t.Fatal("slot leaked")
	}
}
