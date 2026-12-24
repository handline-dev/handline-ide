package team

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// Look is what an agent is drawn as: the head of one of rpc.LookPeople, the colours of their tops (or of rpc.LookTops) and bottoms it
// wears, the kind of top, one of rpc.LookKinds or empty for the sweater, and the skin, one of rpc.LookSkins or empty for the head's own.
// The daemon gives each agent one once, a person's whole on the sweater, and never moves it; the founder or the agent changes it as a
// setting.
type Look struct{ Head, Top, Bottom, Kind, Skin string }

// Text is l as the look setting holds it, head/top/bottom, then /kind when it is not the sweater and /skin when it is not the head's
// own, which ParseLook reads.
func (l Look) Text() string {
	text := l.Head + "/" + l.Top + "/" + l.Bottom
	if l.Kind != "" {
		text += "/" + l.Kind
	}
	if l.Skin != "" {
		text += "/" + l.Skin
	}
	return text
}

var lookHeads, lookTops, lookBottoms = func() (heads, tops, bottoms []string) {
	add := func(list []string, s string) []string {
		if slices.Contains(list, s) {
			return list
		}
		return append(list, s)
	}
	for _, p := range rpc.LookPeople {
		heads, tops, bottoms = add(heads, p.Head), add(tops, p.Top), add(bottoms, p.Bottom)
	}
	return heads, append(tops, rpc.LookTops...), bottoms
}()

// ParseLook is text as a look; false when it is none.
func ParseLook(text string) (Look, bool) {
	parts := strings.Split(text, "/")
	if len(parts) < 3 {
		return Look{}, false
	}
	l, rest := Look{Head: parts[0], Top: parts[1], Bottom: parts[2]}, parts[3:]
	if len(rest) > 0 && slices.Contains(rpc.LookKinds, rest[0]) {
		l.Kind, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 && slices.Contains(rpc.LookSkins, rest[0]) {
		l.Skin, rest = rest[0], rest[1:]
	}
	return l, len(rest) == 0 && slices.Contains(lookHeads, l.Head) && slices.Contains(lookTops, l.Top) && slices.Contains(lookBottoms, l.Bottom)
}

// OwnHead is the head of a person's own figure: the person's look only, with a top and a bottom and no kind or skin.
const OwnHead = "own"

// ParsePersonLook is text as a person's look: ParseLook's, or OwnHead with a known top and bottom and nothing more.
func ParsePersonLook(text string) (Look, bool) {
	if parts := strings.Split(text, "/"); len(parts) == 3 && parts[0] == OwnHead {
		l := Look{Head: OwnHead, Top: parts[1], Bottom: parts[2]}
		return l, slices.Contains(lookTops, l.Top) && slices.Contains(lookBottoms, l.Bottom)
	}
	return ParseLook(text)
}

// PersonLookRule says what a person's look is, to one who gave a value that is none.
const PersonLookRule = "This look can't be kept: this version doesn't have that head or colour."

// LookRule says what a look is, to one who gave a value that is none.
func LookRule() string {
	return fmt.Sprintf("look must be <head>/<top>/<bottom>, then /<kind> for a top other than the sweater, then /<skin> for a skin other than the head's own: head one of %s; top one of %s; bottom one of %s; kind one of %s; skin one of %s",
		strings.Join(lookHeads, ", "), strings.Join(lookTops, ", "), strings.Join(lookBottoms, ", "), strings.Join(rpc.LookKinds, ", "), strings.Join(rpc.LookSkins, ", "))
}

// lookOrder is the people an agent of key takes its look from, best first: all of them, from the one its key's hash picks.
func lookOrder(key string) []Look {
	h := uint32(7)
	for _, r := range key {
		h = h*31 + uint32(r)
	}
	n := len(rpc.LookPeople)
	out := make([]Look, n)
	for i := range out {
		p := rpc.LookPeople[(uint64(h)+uint64(i))%uint64(n)]
		out[i] = Look{Head: p.Head, Top: p.Top, Bottom: p.Bottom}
	}
	return out
}

type lookRow struct {
	id, ws     int64
	name, from string
	look       *Look // nil for none yet
}

// looks is the heads agents have while a pass gives more.
type looks struct {
	held  map[int64]map[string]bool // by workspace
	named map[string][]lookRow      // by agent name
}

func (h *looks) hold(r lookRow, l Look) {
	if h.held[r.ws] == nil {
		h.held[r.ws] = map[string]bool{}
	}
	h.held[r.ws][l.Head] = true
	r.look = &l
	h.named[r.name] = append(h.named[r.name], r)
}

// pick is the first person in r's order whose head no teammate has, among those first one whose head no agent of r's name in another
// workspace has; its first when its teammates have every head.
func (h *looks) pick(r lookRow) Look {
	order := lookOrder(actor.Key(actor.Agent, r.id))
	var free []Look
	for _, l := range order {
		if !h.held[r.ws][l.Head] {
			free = append(free, l)
		}
	}
	for _, l := range free {
		if !h.elsewhere(r, l) {
			return l
		}
	}
	if len(free) > 0 {
		return free[0]
	}
	return order[0]
}

// elsewhere is whether an agent of r's name outside its workspace has l's head.
func (h *looks) elsewhere(r lookRow, l Look) bool {
	for _, o := range h.named[r.name] {
		if o.ws != r.ws && o.look.Head == l.Head {
			return true
		}
	}
	return false
}

// AssignLooks gives every agent with no look one, when an agent is made and as a level trigger, in one transaction: a seat its
// agent's (and follows it when it changes); any other agent, in agents.list order, pick's.
func AssignLooks(q db.Q) error {
	return inTx(q, func(q db.Q) error {
		rows, err := lookRows(q)
		if err != nil {
			return err
		}
		h := &looks{held: map[int64]map[string]bool{}, named: map[string][]lookRow{}}
		byKey := map[string]*lookRow{}
		for i := range rows {
			r := &rows[i]
			byKey[actor.Key(actor.Agent, r.id)] = r
			if r.look != nil {
				h.hold(*r, *r.look)
			}
		}
		give := func(r *lookRow) error {
			l := h.pick(*r)
			h.hold(*r, l)
			return setLook(q, r, l)
		}
		for i := range rows {
			if r := &rows[i]; r.look == nil && r.from == "" {
				if err := give(r); err != nil {
					return err
				}
			}
		}
		for i := range rows {
			r := &rows[i]
			if r.from == "" {
				continue
			}
			if of, ok := byKey[r.from]; ok && of.look != nil {
				if r.look == nil || *r.look != *of.look {
					err = setLook(q, r, *of.look)
				}
			} else if r.look == nil {
				err = give(r)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func setLook(q db.Q, r *lookRow, l Look) error {
	if _, err := q.Exec("UPDATE agents SET look = ? WHERE id = ?", l.Text(), r.id); err != nil {
		return err
	}
	r.look = &l
	return nil
}

// lookRows is every agent in agents.list order; a kept look whose head or colours are gone is none.
func lookRows(q db.Q) ([]lookRow, error) {
	rs, err := q.Query(`SELECT a.id, a.workspace, a.name, COALESCE(a.hired_from, ''), a.look FROM agents a
		JOIN workspaces w ON w.id = a.workspace ` + paths.ListOrder)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []lookRow
	for rs.Next() {
		var r lookRow
		var look sql.NullString
		if err := rs.Scan(&r.id, &r.ws, &r.name, &r.from, &look); err != nil {
			return nil, err
		}
		if l, ok := ParseLook(look.String); ok {
			r.look = &l
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
