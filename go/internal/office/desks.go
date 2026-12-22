package office

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"slices"

	"github.com/handline/handline/go/data/team"
)

// FillDesks puts desks in each arranged office that has fewer than its team has agents, at now. It goes by what is there, not by a hire,
// so an arrangement brought back from before one is short too.
func FillDesks(q *sql.DB, now int64) error {
	short, err := team.ShortOffices(q)
	if err != nil {
		return err
	}
	for _, ws := range short {
		if err := fill(q, ws, now); err != nil {
			return err
		}
	}
	return nil
}

// fill puts in ws's office a desk for each agent that has none, oldest first, each a change of its own, as far as there is room.
func fill(q *sql.DB, ws, now int64) error {
	tx, err := q.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	r, err := load(tx, ws)
	if err != nil || r.layout == nil {
		return err
	}
	agents, err := team.DeskAgents(tx, ws)
	if err != nil || len(agents) <= r.layout.desks() {
		return err
	}
	newest := agents[len(agents)-1].ID
	if declined, err := team.DeskDeclined(tx, ws, r.reset, newest); err != nil || declined {
		return err
	}
	for _, a := range agents[r.layout.desks():] {
		op, touched, ok := addDesk(r.layout, Who{Key: a.Owner, Arrange: true, Team: len(agents), Now: now})
		if !ok {
			break
		}
		rec := record{by: a.Owner, said: "A desk for " + a.Name, at: now, ops: []Op{op}, touched: touched, deskUpto: &newest}
		if _, _, err := commit(tx, ws, r.layout, rec, aChange); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// addDesk puts one desk in l as who: beside a desk that faces the same way and in line with it, the one with the highest seat first,
// else at the free place nearest the highest seat. The op that did it and what it touched; ok is false when no place is left, and l is
// as it was.
func addDesk(l *Layout, who Who) (op Op, touched []Touch, ok bool) {
	var desks []int
	for i, p := range l.Pieces {
		if p.Kind == "desk" {
			desks = append(desks, i)
		}
	}
	slices.SortFunc(desks, func(a, b int) int { return cmp.Compare(seatOf(l.Pieces[b]), seatOf(l.Pieces[a])) })
	wide, _ := Kinds["desk"].Size()
	var places [][2]int
	for _, i := range desks {
		if down(l.Pieces[i]) {
			continue
		}
		at, _ := l.Shown(i)
		for _, side := range []int{wide, -wide} {
			places = append(places, [2]int{at[0] + l.mirror(side), at[1]})
		}
	}
	near := [2]int{l.Cols() / 2, l.Rows() / 2}
	if len(desks) > 0 {
		near, _ = l.Shown(desks[0])
	}
	sat := l.satAt()
	k := Kinds["desk"]
	for _, at := range append(places, l.squaresFrom(near)...) {
		if l.blocked(Piece{Solid: k.Solid, Bounds: k.Bounds, Shift: l.shiftTo(k.Bounds, at[0], at[1])}, -1) != "" {
			continue // most squares, told without walking the floor
		}
		op := Op{Op: "place", Kind: "desk", At: &at}
		try := *l
		placed, touched, refused := Apply(&try, []Op{op}, who)
		if refused != nil {
			continue
		}
		sat[placed[0]] = true
		shut := try.shutsDesk(sat)
		delete(sat, placed[0])
		if shut {
			continue
		}
		*l = try
		return op, touched, true
	}
	return Op{}, nil, false
}

// squaresFrom is every square of the office as shown, the nearest to near first.
func (l *Layout) squaresFrom(near [2]int) [][2]int {
	var out [][2]int
	for r := range l.Rows() {
		for c := range l.Cols() {
			out = append(out, [2]int{c, r})
		}
	}
	far := func(at [2]int) float64 { return math.Hypot(float64(at[0]-near[0]), float64(at[1]-near[1])) }
	slices.SortStableFunc(out, func(a, b [2]int) int { return cmp.Compare(far(a), far(b)) })
	return out
}

// shutsDesk is whether a desk one could sit down at (sat, a satAt from before) no longer lets one.
func (l *Layout) shutsDesk(sat map[string]bool) bool {
	now := l.satAt()
	for id, could := range sat {
		if could && !now[id] {
			return true
		}
	}
	return false
}

// satAt is the desks, the owner's too, by id, with a square behind the chair that one walks to from the door.
func (l *Layout) satAt() map[string]bool {
	f := l.floorOf()
	reached := f.reached(l.Entry[0], l.Entry[1])
	out := map[string]bool{}
	for _, p := range l.Pieces {
		solid := p.solidNow()
		if p.Kind != "desk" && p.Kind != "founderDesk" || len(solid) == 0 {
			continue
		}
		chair := solid[len(solid)-1] // drawn after the desk
		behind := chair.moved(0, Square)
		if down(p) {
			behind = chair.moved(0, -Square)
		}
		out[p.ID] = slices.ContainsFunc(f.under(behind), func(sq int) bool { return reached[sq] })
	}
	return out
}

// down is whether desk p faces the camera, its chair on the far side: drawn so, or turned half round from facing away.
func down(p Piece) bool {
	var a struct {
		Down bool `json:"down"`
	}
	_ = json.Unmarshal(p.Args, &a)
	return a.Down != (p.Turn%4 == 2)
}
