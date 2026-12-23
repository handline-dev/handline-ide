package attachments

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// refPattern is how a text names an image (contract x-attachments, texts): ![caption](attachment:id). Anything else is plain text.
var refPattern = regexp.MustCompile(`!\[([^\]]*)\]\(attachment:([^)]*)\)`)

// Ref is one image a text names.
type Ref struct {
	Caption, ID string
	Start, End  int // the reference's bytes in the text
}

// Refs is the images text names, in order.
func Refs(text string) []Ref {
	var out []Ref
	for _, m := range refPattern.FindAllStringSubmatchIndex(text, -1) {
		out = append(out, Ref{Caption: text[m[2]:m[3]], ID: text[m[4]:m[5]], Start: m[0], End: m[1]})
	}
	return out
}

// taskTexts are the texts that may name an image, each with its task: its brief (the first request linked to it), its comments and the notes
// it was handed on with. The LIKE filters scan every such row, which is fine at today's sizes.
const taskTexts = `SELECT l.task_id AS tid, r.body AS text FROM task_requests l JOIN requests r ON r.id = l.request_id
	WHERE l.rowid = (SELECT MIN(f.rowid) FROM task_requests f WHERE f.task_id = l.task_id) AND r.body LIKE '%](attachment:%'
UNION ALL SELECT task_id, body FROM task_comments WHERE body LIKE '%](attachment:%'
UNION ALL SELECT json_extract(payload, '$.task_id'), json_extract(payload, '$.note') FROM events
	WHERE kind = 'task_handoff' AND json_valid(payload) AND payload LIKE '%](attachment:%'`

// briefFilesHeld is, per task, the images its brief (its first linked request) was sent with.
const briefFilesHeld = `SELECT l.task_id, m.value FROM task_requests l JOIN meta m ON m.name = 'attachments:' || l.request_id
	WHERE l.rowid = (SELECT MIN(f.rowid) FROM task_requests f WHERE f.task_id = l.task_id)`

// Held is kept from now while a task naming it (or a comment file) is open or it hangs in an office, else from when the last such task
// closed or the office change that took it down was made (an undo may hang it again).
func Held(q db.Q, now int64) (map[string]int64, error) {
	held := map[string]int64{}
	err := heldBy(q, now, taskTexts, func(text string) []string {
		var ids []string
		for _, r := range Refs(text) {
			ids = append(ids, r.ID)
		}
		return ids
	}, held)
	if err != nil {
		return nil, err
	}
	if err := officeHeld(q, now, held); err != nil {
		return nil, err
	}
	return held, heldBy(q, now, commentFilesHeld+" UNION ALL "+briefFilesHeld, func(files string) []string {
		var infos []Info
		json.Unmarshal([]byte(files), &infos)
		ids := make([]string, len(infos))
		for i, in := range infos {
			ids[i] = in.ID
		}
		return ids
	}, held)
}

// officePins is each file or picture hanging in an office, or in the arrangement set aside that can come back, held from now, and each
// one an office change took down, held from that change.
const officePins = `SELECT json_extract(p.value, '$.ref'), ? FROM office_layouts o, json_each(o.layout, '$.pieces') x, json_each(x.value, '$.pins') p
	WHERE o.layout IS NOT NULL AND json_extract(p.value, '$.kind') IN ('file', 'picture')
UNION ALL SELECT json_extract(p.value, '$.ref'), ? FROM office_layouts o, json_each(o.aside, '$.pieces') x, json_each(x.value, '$.pins') p
	WHERE o.aside IS NOT NULL AND json_extract(p.value, '$.kind') IN ('file', 'picture')
UNION ALL SELECT json_extract(p.value, '$.ref'), c.at FROM office_changes c, json_each(c.touched) t, json_each(t.value, '$.before.pins') p
	WHERE json_extract(p.value, '$.kind') IN ('file', 'picture')`

func officeHeld(q db.Q, now int64, held map[string]int64) error {
	rows, err := q.Query(officePins, now, now)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var from int64
		if err := rows.Scan(&id, &from); err != nil {
			return err
		}
		held[id] = max(held[id], from)
	}
	return rows.Err()
}

func heldBy(q db.Q, now int64, rowsOf sqltext.SQL, ids func(string) []string, held map[string]int64) error {
	rows, err := q.Query(string(`SELECT x.text, CASE WHEN COALESCE(t.done_evidence, '') = '' AND COALESCE(t.discarded_by, '') = '' THEN ?
		ELSE MAX(COALESCE(t.done_at, 0), COALESCE(t.discarded_at, 0)) END FROM (`+rowsOf+`) x JOIN tasks t ON t.id = x.tid`), now)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var text string
		var from int64
		if err := rows.Scan(&text, &from); err != nil {
			return err
		}
		for _, id := range ids(text) {
			held[id] = max(held[id], from)
		}
	}
	return rows.Err()
}

// Check is what a write that sets field to text may name: at most MaxPerMessage images, each finished and still kept, and for an agent
// (which cannot upload) only one a task or a message already names. An image the replaced text (was) names is not checked again. It
// answers the ids to claim.
func (s *Store) Check(q db.Q, text, was, field string, agent bool) ([]string, error) {
	refs := Refs(text)
	if len(refs) > MaxPerMessage {
		return nil, badText(fmt.Sprintf("%s names %d images: at most %d", field, len(refs), MaxPerMessage), field)
	}
	kept := map[string]bool{}
	for _, r := range Refs(was) {
		kept[r.ID] = true
	}
	var ids []string
	for _, r := range refs {
		if !kept[r.ID] {
			kept[r.ID] = true
			ids = append(ids, r.ID)
		}
	}
	if err := s.Usable(q, ids, field, agent); err != nil {
		return nil, err
	}
	return ids, nil
}

// Usable is whether a write may name each of ids in field: finished and still kept, and for an agent one a task or a message
// already names.
func (s *Store) Usable(q db.Q, ids []string, field string, agent bool) error {
	var named map[string]bool
	for _, id := range ids {
		if err := s.checkID(id, field); err != nil {
			return err
		}
		if agent {
			if named == nil {
				var err error
				if named, err = Named(q); err != nil {
					return err
				}
			}
			if !named[id] {
				return rpc.Refused(fmt.Sprintf("attachment:%s is named by no task or message: an agent may name only an image one already shows", id), "role", "")
			}
		}
	}
	return nil
}

func (s *Store) ClaimText(q db.Q, text, was, field string, agent bool) error {
	ids, err := s.Check(q, text, was, field, agent)
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = s.Claim(ids)
	return err
}

// checkID is whether a write may name id in field: well formed, its upload finished, still kept.
func (s *Store) checkID(id, field string) error {
	if !ValidID(id) {
		return badText(fmt.Sprintf("attachment:%s in %s is not an attachment id", id, field), field)
	}
	if _, err := os.Stat(s.sub("uploads", id+".json")); err == nil {
		return badText(fmt.Sprintf("attachment:%s in %s is an upload that has not finished", id, field), field)
	}
	info, err := s.Lookup(id)
	if err == nil && info.IsFolder() && info.Files == 0 {
		return badText(fmt.Sprintf("attachment:%s in %s is a folder no file has finished in", id, field), field)
	}
	if err == nil && info.IsFolder() && s.uploadingInto(id) {
		return badText(fmt.Sprintf("attachment:%s in %s is a folder a file is still uploading into", id, field), field)
	}
	return err
}

// Named is every image a task or a message names, or an office holds or held: what an agent may pass on.
func Named(q db.Q) (map[string]bool, error) {
	held, err := Held(q, 0)
	if err != nil {
		return nil, err
	}
	named := map[string]bool{}
	for id := range held {
		named[id] = true
	}
	rows, err := q.Query(`SELECT body FROM requests WHERE body LIKE '%](attachment:%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		for _, r := range Refs(body) {
			named[r.ID] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sent, err := allSent(q)
	for _, in := range sent {
		named[in.ID] = true
	}
	return named, err
}

func badText(reason, field string) *rpc.Error {
	e := rpc.BadParam(reason, field)
	e.Data["reason"] = reason
	return e
}
