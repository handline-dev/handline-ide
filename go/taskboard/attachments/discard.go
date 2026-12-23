package attachments

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

const discardedDraftPrefix = "attachment-discarded:"

var draftPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// ownedDraft is private sidecar metadata. A device acts as its person.
type ownedDraft struct {
	Draft  string `json:"draft,omitempty"`
	Person string `json:"draft_person,omitempty"`
}

func (draft ownedDraft) discardKey() string {
	return fmt.Sprintf("%s%x", discardedDraftPrefix, sha256.Sum256([]byte(draft.Draft+"\x00"+draft.Person)))
}

func parseDraft(c *rpc.Conn, p map[string]any) (ownedDraft, error) {
	value, given := p["draft"]
	if !given {
		return ownedDraft{}, nil
	}
	key, ok := value.(string)
	if !ok || !draftPattern.MatchString(key) {
		return ownedDraft{}, rpc.BadParam("draft is a key of 16 to 64 letters, digits, underscores or hyphens", "draft")
	}
	return ownedDraft{Draft: key, Person: c.Caller.Actor()}, nil
}

func (s *Store) allowDraft(q db.Q, draft ownedDraft) error {
	if draft.Draft == "" {
		return nil
	}
	value, found, err := db.Meta(q, draft.discardKey())
	if err != nil || !found {
		return err
	}
	expiry, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return err
	}
	if expiry > s.now().Unix() {
		return rpc.Refused("this draft upload was discarded", "state", "")
	}
	return nil
}

func (s *Store) discard(c *rpc.Conn, p map[string]any) (any, error) {
	values, ok := p["drafts"].([]any)
	if !ok || len(values) < 1 || len(values) > 20 {
		return nil, rpc.BadParam("drafts is a list of 1 to 20 draft keys", "drafts")
	}
	drafts := make(map[ownedDraft]bool, len(values))
	for _, value := range values {
		key, ok := value.(string)
		if !ok || !draftPattern.MatchString(key) {
			return nil, rpc.BadParam("drafts contains a key that is not 16 to 64 letters, digits, underscores or hyphens", "drafts")
		}
		drafts[ownedDraft{Draft: key, Person: c.Caller.Actor()}] = true
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		discarded, kept, err := s.discardDrafts(tx, drafts)
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": "Draft uploads discarded.", "discarded": discarded, "kept": kept}, nil
	})
}

// discardDrafts runs in the same kind of write transaction as uploads and claims, so checking that a file is unsent and deleting
// it cannot overlap with a send.
func (s *Store) discardDrafts(tx *sql.Tx, drafts map[ownedDraft]bool) (discarded, kept int, err error) {
	now := s.now()
	held, err := Held(tx, now.Unix())
	if err != nil {
		return 0, 0, err
	}
	expiry := strconv.FormatInt(now.Add(UploadTTL).Unix(), 10)
	for draft := range drafts {
		if err := db.SetMeta(tx, draft.discardKey(), expiry); err != nil {
			return 0, 0, err
		}
	}
	for _, path := range s.glob("meta", "*.json") {
		var im stored
		if readJSON(path, &im) != nil || !drafts[im.ownedDraft] {
			continue
		}
		if _, held := held[im.ID]; im.Claimed != 0 || held {
			kept++
			continue
		}
		names, err := Naming(tx, im.ID)
		if err != nil {
			return 0, 0, err
		}
		if names != 0 {
			kept++
			continue
		}
		if err := s.remove(im.Info); err != nil {
			return 0, 0, err
		}
		discarded++
	}
	for _, path := range s.glob("uploads", "*.json") {
		var upload upload
		if readJSON(path, &upload) == nil && drafts[upload.ownedDraft] {
			if err := s.drop(strings.TrimSuffix(filepath.Base(path), ".json")); err != nil {
				return 0, 0, err
			}
			discarded++
		}
	}
	return discarded, kept, nil
}
