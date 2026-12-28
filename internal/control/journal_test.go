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

func TestEventSocketCannotPublishAuthorization(t *testing.T) {
	handler := EventHandler(NewJournal(filepath.Join(t.TempDir(), "journal.json")))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/households/test-household/publish", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("event socket exposed the publish route: HTTP %d", response.Code)
	}
}

func TestReconciliationStaysClosedAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "households.json")
	journal := NewJournal(path)
	const household = "test-household"
	if err := journal.Create(household); err != nil {
		t.Fatal(err)
	}
	first, err := journal.Status(household)
	if err != nil || first.Ready() {
		t.Fatalf("new household is not ready: %v", err)
	}
	if err := journal.Publish(household, first.Revision); err != nil {
		t.Fatal(err)
	}
	one, err := journal.Begin(household)
	if err != nil {
		t.Fatal(err)
	}
	two, err := journal.Begin(household)
	if err != nil {
		t.Fatal(err)
	}

	journal = NewJournal(path)
	current, err := journal.Status(household)
	if err != nil || current.Ready() || len(current.Outstanding) != 2 {
		t.Fatalf("outstanding changes were not recovered: %v", err)
	}
	if err := journal.End(household, one); err != nil {
		t.Fatal(err)
	}
	if err := journal.Publish(household, current.Revision); !errors.Is(err, ErrConflict) {
		t.Fatalf("publishing with an active writer returned %v", err)
	}
	if err := journal.End(household, two); err != nil {
		t.Fatal(err)
	}
	if err := journal.Publish(household, first.Revision); !errors.Is(err, ErrConflict) {
		t.Fatalf("publishing a stale view returned %v", err)
	}
	if err := journal.Publish(household, current.Revision); err != nil {
		t.Fatal(err)
	}
	current, err = journal.Status(household)
	if err != nil || !current.Ready() {
		t.Fatalf("current revision did not open: %v", err)
	}
	if err := NewJournal(path).RequireRecovery(); err != nil {
		t.Fatal(err)
	}
	recovered, err := journal.Status(household)
	if err != nil || recovered.Ready() || recovered.Revision <= current.Revision {
		t.Fatalf("restart did not invalidate the previously authorized revision: %v", err)
	}
}

func TestMemberEpochsSurviveUnrelatedChanges(t *testing.T) {
	journal := NewJournal(filepath.Join(t.TempDir(), "revisions.json"))
	id := "test-household"
	if err := journal.Create(id); err != nil {
		t.Fatal(err)
	}
	member := func() string { return fmt.Sprintf("member-%x", rand.Text()[:7]) }
	first, second := member(), member()
	members := map[string]Member{first: {}, second: {}}
	if err := journal.PublishView(id, 1, members); err != nil {
		t.Fatal(err)
	}
	operation, err := journal.Start(id, []string{first}, "")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := journal.Status(id)
	if h.Authorized(first) != 0 || h.Authorized(second) != 1 {
		t.Fatal("scoped invalidation broke unrelated playback")
	}
	if err := journal.End(id, operation); err != nil {
		t.Fatal(err)
	}
	members[first] = Member{Expires: time.Now().Add(-time.Minute).Unix()}
	if err := journal.PublishView(id, 2, members); !errors.Is(err, ErrConflict) {
		t.Fatal("expired manifest accepted")
	}
	members[first] = Member{Sources: []string{second}}
	if err := journal.PublishView(id, 2, members); err != nil {
		t.Fatal(err)
	}
	h, _ = journal.Status(id)
	if h.Authorized(first) != 2 || h.Authorized(second) != 1 || h.Authorized(member()) != 0 {
		t.Fatal("wrong epoch on publication")
	}
	if _, err := journal.Start(id, nil, second); err != nil {
		t.Fatal(err)
	}
	h, _ = journal.Status(id)
	if h.Authorized(first) != 0 || h.Authorized(second) != 0 {
		t.Fatal("source dependencies not invalidated")
	}
}

func TestStatusSocketIsReadOnly(t *testing.T) {
	journal := NewJournal(filepath.Join(t.TempDir(), "revisions.json"))
	id := fmt.Sprintf("household-%x", rand.Text()[:6])
	uid := fmt.Sprintf("member-%x", rand.Text()[:6])
	if err := journal.Create(id); err != nil {
		t.Fatal(err)
	}
	if err := journal.PublishView(id, 1, map[string]Member{uid: {}}); err != nil {
		t.Fatal(err)
	}
	status := StatusHandler(journal)
	base := "/households/" + id
	for _, endpoint := range []string{base, base + "/publish", base + "/begin", base + "/end", base + "/members/" + uid} {
		response := httptest.NewRecorder()
		status.ServeHTTP(response, httptest.NewRequest(http.MethodPost, endpoint, nil))
		if response.Code != 404 && response.Code != 405 {
			t.Fatal("status socket accepted mutation")
		}
	}
	response := httptest.NewRecorder()
	status.ServeHTTP(response, httptest.NewRequest(http.MethodGet, base+"/members/"+uid, nil))
	if response.Code != 200 || response.Body.String() != "1\n" {
		t.Fatal("expected only member epoch")
	}
}

func TestFailedImportAndStalePublication(t *testing.T) {
	journal := NewJournal(filepath.Join(t.TempDir(), "revisions.json"))
	id := fmt.Sprintf("household-%x", rand.Text()[:6])
	uid := fmt.Sprintf("member-%x", rand.Text()[:6])
	if err := journal.Create(id); err != nil {
		t.Fatal(err)
	}
	if err := journal.stage(id, 1, map[string]Member{uid: {}}, nil); err != nil {
		t.Fatal(err)
	}
	h, _ := journal.Status(id)
	if h.Ready() || h.Authorized(uid) != 0 {
		t.Fatal("staged view granted authorization")
	}
	if err := journal.RequireRecovery(); err != nil {
		t.Fatal(err)
	}
	if err := journal.Publish(id, 1); !errors.Is(err, ErrConflict) {
		t.Fatal("reused interrupted import")
	}
	if err := journal.stage(id, 2, map[string]Member{uid: {}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := journal.Publish(id, 2); err != nil {
		t.Fatal(err)
	}
	h, _ = journal.Status(id)
	if !h.Ready() || h.Authorized(uid) != 2 {
		t.Fatal("completed import unavailable")
	}
}
