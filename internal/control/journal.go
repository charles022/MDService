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
	"slices"
	"sync"
	"time"
)

var (
	ErrConflict = errors.New("reconciliation revision changed or writes remain open")
	ErrMissing  = errors.New("household is unknown")
	validID     = regexp.MustCompile(`^[a-z][a-z0-9-]{1,63}$`)
)

// Each session pins a member epoch. A change invalidates consumers of the
// affected source without interrupting a different member's library.
type Member struct {
	Epoch   uint64   `json:"epoch"`
	Expires int64    `json:"expires,omitempty"`
	Sources []string `json:"sources,omitempty"`
}

type Household struct {
	Pending     map[string]Member `json:"pending,omitempty"`
	Members     map[string]Member `json:"members"`
	Dirty       map[string]bool   `json:"dirty,omitempty"`
	Closed      bool              `json:"closed,omitempty"`
	Revision    uint64            `json:"revision"`
	Published   uint64            `json:"published"`
	Outstanding map[string]bool   `json:"outstanding,omitempty"`
}

func (h Household) Ready() bool {
	if h.Revision == 0 || h.Revision != h.Published || h.Closed || len(h.Outstanding) != 0 {
		return false
	}
	for id := range h.Members {
		if h.Authorized(id) == 0 {
			return false
		}
	}
	return true
}

// Authorized returns zero when the member does not have an authoritative view.
func (h Household) Authorized(id string) uint64 {
	if h.Closed || h.Dirty[id] {
		return 0
	}
	member, ok := h.Members[id]
	if !ok || member.Expires != 0 && member.Expires <= time.Now().Unix() {
		return 0
	}
	return member.Epoch
}

// Journal has one writer process. Inputs and completed state survive service restarts.
type Journal struct {
	mu        sync.Mutex
	path      string
	unhealthy bool
	streams   map[string]*streams
}

func NewJournal(path string) *Journal {
	return &Journal{path: path, streams: make(map[string]*streams)}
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
	clear(j.streams)
	changed := false
	for id, household := range households {
		if !household.Closed || household.Pending != nil {
			household.Pending = nil
			household.Closed = true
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
	return j.status(id)
}

func (j *Journal) status(id string) (Household, error) {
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
		return Household{Revision: 1, Closed: true}, nil
	})
}

// Begin must finish before a permission-sensitive mutation is allowed to proceed.
func (j *Journal) Begin(id string) (string, error) {
	return j.Start(id, nil, "")
}

func (j *Journal) Start(id string, members []string, source string) (string, error) {
	return j.start(id, members, source, "")
}

func (j *Journal) start(id string, members []string, source, share string) (string, error) {
	if share != "" && (!shareID.MatchString(share) || source != "" || len(members) != 1) {
		return "", errors.New("invalid share scope")
	}
	for _, member := range members {
		if !validID.MatchString(member) {
			return "", errors.New("invalid affected member")
		}
	}
	if source != "" && !validID.MatchString(source) {
		return "", errors.New("invalid media source")
	}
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
		h.Pending = nil
		if h.Dirty == nil {
			h.Dirty = make(map[string]bool)
		}
		if source != "" {
			members = append(members, source)
			for uid, member := range h.Members {
				if slices.Contains(member.Sources, source) {
					members = append(members, uid)
				}
			}
		}
		if len(members) == 0 || h.Members == nil {
			h.Closed = true
			delete(j.streams, id)
		}
		for _, member := range members {
			if stream := j.streams[id]; stream != nil {
				stream.invalidate(member, share)
			}
			h.Dirty[member] = true
		}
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

// Stage retains verified metadata until Nextcloud durably imports all item
// lookups. A failed import or interrupted pipe never reopens media access.
func (j *Journal) stage(id string, revision uint64, members map[string]Member, direct grants) error {
	return j.change(id, func(h Household, exists bool) (Household, error) {
		if !exists {
			return Household{}, ErrMissing
		}
		if members == nil || revision != h.Revision || revision == h.Published || len(h.Outstanding) != 0 {
			return Household{}, ErrConflict
		}
		if j.streams[id] == nil {
			j.streams[id] = &streams{}
		}
		j.streams[id].staged = direct
		j.streams[id].revision = revision
		h.Pending = members
		return h, nil
	})
}

func (j *Journal) Expire(id string) error {
	return j.change(id, func(h Household, exists bool) (Household, error) {
		if !exists {
			return Household{}, ErrMissing
		}
		if h.Revision != h.Published {
			return h, nil
		}
		for uid, member := range h.Members {
			if member.Expires != 0 && member.Expires <= time.Now().Unix() {
				if h.Dirty == nil {
					h.Dirty = make(map[string]bool)
				}
				h.Dirty[uid] = true
				if stream := j.streams[id]; stream != nil {
					stream.invalidate(uid, "")
				}
			}
		}
		if len(h.Dirty) > 0 || h.Members == nil {
			h.Revision++
		}
		return h, nil
	})
}

func (j *Journal) Publish(id string, revision uint64) error {
	return j.PublishView(id, revision, nil)
}

func (j *Journal) PublishView(id string, revision uint64, members map[string]Member) error {
	return j.change(id, func(h Household, exists bool) (Household, error) {
		if !exists {
			return Household{}, ErrMissing
		}
		if h.Revision != revision || len(h.Outstanding) != 0 {
			return Household{}, ErrConflict
		}
		if members == nil {
			members = h.Pending
		}
		if h.Members != nil && members == nil {
			return Household{}, ErrConflict
		}
		for id, member := range members {
			if !validID.MatchString(id) || member.Expires != 0 && member.Expires <= time.Now().Unix() {
				return Household{}, ErrConflict
			}
			member.Epoch = h.Members[id].Epoch
			if member.Epoch == 0 || h.Closed || h.Dirty[id] || h.Authorized(id) == 0 {
				member.Epoch = revision
			}
			members[id] = member
		}
		if stream := j.streams[id]; stream != nil {
			stream.publish(revision)
		}
		h.Pending = nil
		h.Members = members
		h.Closed = false
		h.Dirty = nil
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
