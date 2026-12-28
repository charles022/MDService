// Package control persists the reconciliation barrier between Nextcloud and media.
package control

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

var (
	ErrConflict = errors.New("reconciliation revision changed or writes remain open")
	ErrMissing  = errors.New("household is unknown")
	validID     = regexp.MustCompile(`^[a-z][a-z0-9-]{1,63}$`)
)

type Household struct {
	Revision    uint64          `json:"revision"`
	Published   uint64          `json:"published"`
	Outstanding map[string]bool `json:"outstanding,omitempty"`
}

func (h Household) Ready() bool {
	return h.Revision != 0 && h.Revision == h.Published && len(h.Outstanding) == 0
}

// Journal has one writer process. Inputs and completed state survive service restarts.
type Journal struct {
	mu        sync.Mutex
	path      string
	unhealthy bool
}

func NewJournal(path string) *Journal {
	return &Journal{path: path}
}

// RequireRecovery closes previously published views after a manager restart.
// A reconciler reopens them only after it checks the projection and index.
func (j *Journal) RequireRecovery() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	households, err := j.read()
	if err != nil {
		return err
	}
	changed := false
	for id, household := range households {
		if household.Ready() {
			household.Revision++
			households[id] = household
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return syncJSON(j.path, households)
}

func (j *Journal) read() (map[string]Household, error) {
	file, err := os.Open(j.path)
	if errors.Is(err, fs.ErrNotExist) {
		return make(map[string]Household), nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var households map[string]Household
	if err := json.NewDecoder(file).Decode(&households); err != nil {
		return nil, err
	}
	if households == nil {
		return nil, errors.New("invalid journal")
	}
	return households, nil
}

func (j *Journal) Status(id string) (Household, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.unhealthy {
		return Household{}, errors.New("journal lost durability")
	}
	households, err := j.read()
	if err != nil {
		return Household{}, err
	}
	household, exists := households[id]
	if !exists {
		return Household{}, ErrMissing
	}
	return household, nil
}

func (j *Journal) change(id string, mutate func(Household, bool) (Household, error)) error {
	if !validID.MatchString(id) {
		return errors.New("invalid household identifier")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.unhealthy {
		return errors.New("journal lost durability")
	}
	households, err := j.read()
	if err != nil {
		return err
	}
	old, exists := households[id]
	next, err := mutate(old, exists)
	if err != nil {
		return err
	}
	households[id] = next
	if err := syncJSON(j.path, households); err != nil {
		j.unhealthy = true
		return err
	}
	return nil
}

func (j *Journal) Create(id string) error {
	return j.change(id, func(old Household, exists bool) (Household, error) {
		if exists {
			return old, nil
		}
		return Household{Revision: 1}, nil
	})
}

// Begin must finish before a permission-sensitive mutation is allowed to proceed.
func (j *Journal) Begin(id string) (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	operation := hex.EncodeToString(raw[:])
	err := j.change(id, func(h Household, exists bool) (Household, error) {
		if !exists {
			return Household{}, ErrMissing
		}
		if h.Outstanding == nil {
			h.Outstanding = make(map[string]bool)
		}
		h.Revision++
		h.Outstanding[operation] = true
		return h, nil
	})
	if err != nil {
		return "", err
	}
	return operation, nil
}

// End is called after the mutation commits or rolls back. The household remains
// closed until the new revision has been projected and indexed successfully.
func (j *Journal) End(id, operation string) error {
	if len(operation) != 48 {
		return errors.New("invalid operation identifier")
	}
	return j.change(id, func(h Household, exists bool) (Household, error) {
		if !exists {
			return Household{}, ErrMissing
		}
		delete(h.Outstanding, operation)
		return h, nil
	})
}

func (j *Journal) Publish(id string, revision uint64) error {
	return j.change(id, func(h Household, exists bool) (Household, error) {
		if !exists {
			return Household{}, ErrMissing
		}
		if h.Revision != revision || len(h.Outstanding) != 0 {
			return Household{}, ErrConflict
		}
		h.Published = revision
		return h, nil
	})
}

func syncJSON(path string, value any) error {
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer parent.Close()
	temp, err := os.CreateTemp(parent.Name(), ".journal-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err := json.NewEncoder(temp).Encode(value); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return err
	}
	if err := parent.Sync(); err != nil {
		return fmt.Errorf("sync journal directory: %w", err)
	}
	return nil
}
