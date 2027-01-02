package proposalwrites

import (
	"cmp"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// seatsFirst moves the retire of each seat (a temp or a person's seat) ahead of the retire of the agent it is a seat of, among the
// places the retires of items hold: an agent's retire takes its seats with it (removeAgent), so a seat's own step after it would find
// no agent. A temp of a person's seat goes before that seat.
func seatsFirst(q db.Q, items []*Prop) ([]*Prop, error) {
	type retire struct {
		item  *Prop
		depth int // 0 for an agent of its own, 1 for a seat of one, 2 for a seat of a seat
	}
	var at []int
	var retires []retire
	for i, it := range items {
		if it.kind() != "retire" {
			continue
		}
		depth := 0
		key, err := paths.AgentKeyIn(q, it.str("agent"))
		if err != nil {
			return nil, err
		}
		for key != "" { // "" too for one retired already, which its own step refuses
			if key, err = paths.SeatOf(q, key); err != nil {
				return nil, err
			}
			if key != "" {
				depth++
			}
		}
		at, retires = append(at, i), append(retires, retire{it, depth})
	}
	slices.SortStableFunc(retires, func(a, b retire) int { return cmp.Compare(b.depth, a.depth) })
	out := slices.Clone(items)
	for i, r := range retires {
		out[at[i]] = r.item
	}
	return out, nil
}
