package control

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestOnlyCanonicalStaticRequestsUseDirectGrants(t *testing.T) {
	id := fmt.Sprintf("%x", rand.Text()[:16])
	path := "/Videos/" + id + "/stream"
	if DirectItem(httptest.NewRequest("GET", path+"?static=true", nil)) != id {
		t.Fatal("missing direct binding")
	}
	for _, target := range []string{path, path + "?static=true&MediaSourceId=" + id, path + "?static=true&static=false", path + ".m3u8?static=true", "/Videos/" + id + "/hls1/main/0.ts?static=true", "/Items/" + id + "?static=true", "/Videos/" + id + "/%73tream?static=true"} {
		if DirectItem(httptest.NewRequest("GET", target, nil)) != "" {
			t.Fatal("non-static request used direct grant")
		}
	}
	if DirectItem(httptest.NewRequest("POST", path+"?static=true", nil)) != "" {
		t.Fatal("non-GET request used direct grant")
	}
}

func TestIndividualShareRevocationPreservesUnrelatedDirectPlayback(t *testing.T) {
	j := NewJournal(filepath.Join(t.TempDir(), "journal.json"))
	member := func() string { return fmt.Sprintf("member-%x", rand.Text()[:6]) }
	item := func() string { return fmt.Sprintf("%x", rand.Text()[:16]) }
	house, owner, viewer := member(), member(), member()
	own, shared, other, private := item(), item(), item(), item()
	share := fmt.Sprintf("ocinternal:%d", rand.Text()[0])
	fresh := func() grants {
		return grants{
			owner:  {private: {File: 1}},
			viewer: {own: {File: 2}, shared: {File: 1, Share: share}, other: {File: 3, Share: share + "1"}},
		}
	}
	policies := func() map[string]Member { return map[string]Member{owner: {}, viewer: {Sources: []string{owner}}} }
	if err := j.Create(house); err != nil {
		t.Fatal(err)
	}
	if err := j.stage(house, 1, policies(), fresh()); err != nil {
		t.Fatal(err)
	}
	if err := j.Publish(house, 1); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(StatusHandler(j))
	defer server.Close()
	client := server.Client()
	client.Transport = redirectToStatus{server: server}
	check := func(uid, video string, expected uint64, forbidden bool) {
		t.Helper()
		r := httptest.NewRequest("GET", "/Videos/"+video+"/stream?static=true", nil)
		epoch, err := CheckRevision(t.Context(), client, house, uid, r)
		if epoch != expected || (err == nil) != (expected != 0) || errors.Is(err, ErrForbidden) != forbidden {
			t.Fatalf("unexpected epoch %d error %v", epoch, err)
		}
	}
	check(viewer, shared, 1, false)
	if epoch, err := CheckItemRevision(t.Context(), client, house, viewer, shared); err != nil || epoch != 1 {
		t.Fatal("authorized item did not use member epoch")
	}
	if _, err := CheckItemRevision(t.Context(), client, house, viewer, private); !errors.Is(err, ErrForbidden) {
		t.Fatal("another member's item identifier was accepted")
	}
	check(viewer, private, 0, true)
	op, err := j.start(house, []string{viewer}, "", share)
	if err != nil {
		t.Fatal(err)
	}
	check(viewer, shared, 0, false)
	if epoch, err := CheckItemRevision(t.Context(), client, house, viewer, own); err == nil || epoch != 0 {
		t.Fatal("dynamic delivery inherited a direct exception")
	}
	check(viewer, own, 1, false)
	check(viewer, other, 1, false)
	check(owner, private, 1, false)
	if _, err := CheckRevision(t.Context(), client, house, viewer); err == nil {
		t.Fatal("generic access available during share change")
	}
	if err := j.End(house, op); err != nil {
		t.Fatal(err)
	}
	remaining := fresh()
	delete(remaining[viewer], shared)
	if err := j.stage(house, 2, policies(), remaining); err != nil {
		t.Fatal(err)
	}
	if err := j.Publish(house, 2); err != nil {
		t.Fatal(err)
	}
	check(viewer, own, 1, false)
	check(viewer, other, 1, false)
	check(viewer, shared, 0, true)
	if _, err := j.Start(house, []string{viewer}, ""); err != nil {
		t.Fatal(err)
	}
	check(viewer, own, 0, false)
	check(viewer, other, 0, false)
	check(owner, private, 1, false)
	if err := j.RequireRecovery(); err != nil {
		t.Fatal(err)
	}
	check(owner, private, 0, false)
}

type redirectToStatus struct{ server *httptest.Server }

func (rt redirectToStatus) RoundTrip(r *http.Request) (*http.Response, error) {
	request := r.Clone(r.Context())
	request.URL.Host = rt.server.Listener.Addr().String()
	return http.DefaultTransport.RoundTrip(request)
}

func TestDeadlinesCloseWithoutWatcherAndKeepUnrelatedEpoch(t *testing.T) {
	j := NewJournal(filepath.Join(t.TempDir(), "journal.json"))
	member := func() string { return fmt.Sprintf("member-%x", rand.Text()[:6]) }
	house, viewer, owner := member(), member(), member()
	video := fmt.Sprintf("%x", rand.Text()[:16])
	if err := j.Create(house); err != nil {
		t.Fatal(err)
	}
	if err := j.stage(house, 1, map[string]Member{viewer: {}, owner: {}}, grants{viewer: {video: {File: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := j.Publish(house, 1); err != nil {
		t.Fatal(err)
	}
	if err := j.change(house, func(h Household, _ bool) (Household, error) {
		m := h.Members[viewer]
		m.Expires = time.Now().Add(-time.Second).Unix()
		h.Members[viewer] = m
		return h, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := j.itemRevision(house, viewer, video, true); !errors.Is(err, ErrConflict) {
		t.Fatal("expired direct grant open despite missed poll")
	}
	if h, _ := j.Status(house); h.Authorized(viewer) != 0 || h.Authorized(owner) != 1 || h.Ready() {
		t.Fatal("incorrect expiration scope")
	}
	if err := j.Expire(house); err != nil {
		t.Fatal(err)
	}
	if h, _ := j.Status(house); h.Revision != 2 || !h.Dirty[viewer] || h.Dirty[owner] {
		t.Fatal("expiry sweep affected unrelated stream")
	}
}
