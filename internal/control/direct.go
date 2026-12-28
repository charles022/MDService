package control

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	ErrForbidden = errors.New("media item is outside this member's library")
	directPath   = regexp.MustCompile(`^/(?:Videos|Audio)/([a-f0-9]{32})/stream$`)
	shareID      = regexp.MustCompile(`^ocinternal:[0-9]+$`)
)

// DirectItem binds only a plain static GET to a single item. Even
// a media source selector or an alternate route requires the full member view.
func DirectItem(r *http.Request) string {
	if r.Method != http.MethodGet || r.URL.RawQuery != "static=true" || r.URL.RawPath != "" ||
		r.ContentLength != 0 || len(r.TransferEncoding) != 0 || r.Header.Get("Upgrade") != "" {
		return ""
	}
	match := directPath.FindStringSubmatch(r.URL.Path)
	if match == nil {
		return ""
	}
	return match[1]
}

type grant struct {
	MetadataOnly bool
	File         int64
	Share        string
	Epoch        uint64
}

type grants map[string]map[string]grant

// The in-memory allowlist is derived only from a successful Jellyfin scan.
// Abandoning it on restart is intentional. The durable barrier forces a full
// verification before the first admission in the new manager process.
type streams struct {
	active   grants
	staged   grants
	revision uint64
}

func bindings(view Manifest, index Index, result grants) error {
	for _, file := range view.Files {
		if subtitle(file.Name) {
			continue
		}
		item := index[file.Member][file.ID]
		if !jellyfinID.MatchString(item) {
			return errors.New("incomplete direct playback index")
		}
		own := strings.HasPrefix(file.Source, "originals/"+file.Member+"/files/")
		if own && file.Share != "" || !own && !shareID.MatchString(file.Share) {
			return errors.New("missing or inconsistent share provenance")
		}
		if result[file.Member] == nil {
			result[file.Member] = make(map[string]grant)
		}
		if _, found := result[file.Member][item]; found {
			return errors.New("ambiguous direct media authorization")
		}
		result[file.Member][item] = grant{File: file.ID, Share: file.Share, MetadataOnly: file.Category == "Pictures"}
	}
	return nil
}

func (s *streams) invalidate(uid, share string) {
	if share == "" {
		delete(s.active, uid)
		return
	}
	for id, current := range s.active[uid] {
		if current.Share == share {
			delete(s.active[uid], id)
		}
	}
}

func (s *streams) publish(revision uint64) {
	if s.revision != revision {
		s.active = nil
		return
	}
	for uid, library := range s.staged {
		for id, current := range library {
			old := s.active[uid][id]
			current.Epoch = revision
			if old.Epoch != 0 && current.Share == old.Share && current.File == old.File {
				current.Epoch = old.Epoch
			}
			library[id] = current
		}
	}
	s.active, s.staged = s.staged, nil
}

func (j *Journal) itemRevision(id, uid, item string, direct bool) (uint64, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	h, err := j.status(id)
	if err != nil {
		return 0, err
	}
	member, ok := h.Members[uid]
	if h.Closed || !ok || !direct && h.Dirty[uid] || member.Expires != 0 && member.Expires <= time.Now().Unix() {
		return 0, ErrConflict
	}
	if stream := j.streams[id]; stream != nil {
		if current, ok := stream.active[uid][item]; ok && current.Epoch > 0 {
			if !direct {
				return member.Epoch, nil
			}
			if !current.MetadataOnly {
				return current.Epoch, nil
			}
		}
	}
	if h.Dirty[uid] {
		return 0, ErrConflict
	}
	return 0, ErrForbidden
}
