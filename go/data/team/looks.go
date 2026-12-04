package team

import (
	"database/sql"
	"unicode/utf16"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// An agent's look is the row of the people sheet it is drawn as (rpc.Looks rows, the first rpc.LooksOwnClothes people in their own
// clothes). The daemon gives each agent one once and never moves it; the founder or the agent changes it as a setting.

// LookOrder is the rows an agent of key prefers, best first: the people in their own clothes from a row its key's hash picks, then the
// others from the same hash. The app drew agents by this order before looks were kept, so the faces it showed stay.
func LookOrder(key string, count, own int) []int64 {
	h := uint32(7)
	for _, r := range key {
		h = h*31 + uint32(utf16.Encode([]rune{r})[0]) // the app's charCodeAt(0) of each code point
	}
	out := make([]int64, 0, count)
	for _, part := range [][2]int{{0, own}, {own, count - own}} {
		for i := range part[1] {
			out = append(out, int64(part[0])+int64((uint64(h)+uint64(i))%uint64(part[1])))
		}
	}
	return out
}

type lookRow struct {
	id, ws     int64
	name, from string
	look       sql.NullInt64
}

// looks is the looks agents hold while a pass gives more.
type looks struct {
	held  map[int64]map[int64]bool // by workspace
	named map[string][]lookRow     // by agent name
}

func (h *looks) hold(r lookRow, l int64) {
	if h.held[r.ws] == nil {
		h.held[r.ws] = map[int64]bool{}
	}
	h.held[r.ws][l] = true
	r.look = sql.NullInt64{Int64: l, Valid: true}
	h.named[r.name] = append(h.named[r.name], r)
}

// pick is r's first row no teammate holds, with sameName among those one no agent of its name in another workspace holds; its first
// row when its teammates hold them all.
func (h *looks) pick(r lookRow, sameName bool) int64 {
	order := LookOrder(actor.Key(actor.Agent, r.id), rpc.Looks, rpc.LooksOwnClothes)
	var free []int64
	for _, l := range order {
		if !h.held[r.ws][l] {
			free = append(free, l)
		}
	}
	if len(free) == 0 {
		return order[0]
	}
	if sameName {
		for _, l := range free {
			if !h.elsewhere(r, l) {
				return l
			}
		}
	}
	return free[0]
}

// elsewhere is whether an agent of r's name outside its workspace holds look l.
func (h *looks) elsewhere(r lookRow, l int64) bool {
	for _, o := range h.named[r.name] {
		if o.ws != r.ws && o.look.Int64 == l {
			return true
		}
	}
	return false
}

// AssignLooks gives every agent with no look one, as a level trigger, in one transaction: a seat its agent's (and follows it when it
// changes); any other agent, in agents.list order, pick's row. The first run, when no agent holds one yet, picks as the app did
// (teammates only, seats taking a row too), so no face on screen moves.
func AssignLooks(q db.Q) error {
	return inTx(q, func(q db.Q) error {
		rows, err := lookRows(q)
		if err != nil {
			return err
		}
		first := true
		h := &looks{held: map[int64]map[int64]bool{}, named: map[string][]lookRow{}}
		for _, r := range rows {
			if r.look.Valid {
				first = false
				h.hold(r, r.look.Int64)
			}
		}
		byKey := map[string]*lookRow{}
		for i := range rows {
			byKey[actor.Key(actor.Agent, rows[i].id)] = &rows[i]
		}
		var seats []*lookRow
		for i := range rows {
			r := &rows[i]
			if r.from != "" {
				seats = append(seats, r)
			}
			if r.look.Valid || r.from != "" && !first {
				continue
			}
			l := h.pick(*r, !first)
			h.hold(*r, l)
			if r.from == "" {
				if err := setLook(q, r, l); err != nil {
					return err
				}
			}
		}
		for _, r := range seats {
			if of, ok := byKey[r.from]; ok && of.look.Valid {
				if !r.look.Valid || r.look.Int64 != of.look.Int64 {
					if err := setLook(q, r, of.look.Int64); err != nil {
						return err
					}
				}
			} else if !r.look.Valid {
				l := h.pick(*r, true)
				h.hold(*r, l)
				if err := setLook(q, r, l); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func setLook(q db.Q, r *lookRow, l int64) error {
	if _, err := q.Exec("UPDATE agents SET look = ? WHERE id = ?", l, r.id); err != nil {
		return err
	}
	r.look = sql.NullInt64{Int64: l, Valid: true}
	return nil
}

// lookRows is every agent in agents.list order.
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
		if err := rs.Scan(&r.id, &r.ws, &r.name, &r.from, &r.look); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
