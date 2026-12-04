package attachments

import (
	"encoding/json"

	"github.com/handline/handline/go/data/db"
)

// Kept is what messages were sent with, read for many at once: the images (Of) and the path refs (PathRefsOf) of each, by message id.
type Kept struct {
	Sent map[int64][]Info
	Refs map[int64][]PathRef
}

// KeptOf is Kept of messages rids, in one statement.
func KeptOf(q db.Q, rids []int64) (Kept, error) {
	k := Kept{Sent: map[int64][]Info{}, Refs: map[int64][]PathRef{}}
	names := make([]string, 0, 2*len(rids))
	for _, rid := range rids {
		names = append(names, linkKey(rid), pathRefsKey(rid))
	}
	vals, err := db.Metas(q, names)
	if err != nil {
		return k, err
	}
	for _, rid := range rids {
		var infos []Info
		if v, ok := vals[linkKey(rid)]; ok && json.Unmarshal([]byte(v), &infos) == nil {
			k.Sent[rid] = infos
		}
		var refs []PathRef
		if v, ok := vals[pathRefsKey(rid)]; ok {
			_ = json.Unmarshal([]byte(v), &refs)
			k.Refs[rid] = refs
		}
	}
	return k, nil
}

// notNamed is the images of sent that text does not name.
func notNamed(sent []Info, text string) []Info {
	named := map[string]bool{}
	for _, r := range Refs(text) {
		named[r.ID] = true
	}
	var out []Info
	for _, in := range sent {
		if !named[in.ID] {
			out = append(out, in)
		}
	}
	return out
}

// PartsWith is MessageParts of a message sent with sent.
func (s *Store) PartsWith(sent []Info, text string, withPath bool) []any {
	extra := notNamed(sent, text)
	parts := s.Parts(text, withPath)
	if len(extra) == 0 {
		return parts
	}
	if parts == nil && text != "" {
		parts = []any{map[string]any{"text": text}}
	}
	for _, in := range extra {
		parts = append(parts, s.imagePart("", in.ID, withPath))
	}
	return parts
}

// MapsWith is MessageMaps of a message sent with sent.
func (s *Store) MapsWith(sent []Info, text string) []any {
	var out []any
	seen := map[string]bool{}
	for _, r := range Refs(text) {
		if !seen[r.ID] {
			seen[r.ID] = true
			if in, err := s.Lookup(r.ID); err == nil {
				out = append(out, in.Map())
			}
		}
	}
	for _, in := range notNamed(sent, text) {
		out = append(out, in.Map())
	}
	return out
}
