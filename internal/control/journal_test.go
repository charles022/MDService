package control

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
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
