package proposalwrites

import (
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
)

// peoplesSeatsLeaving is the person's seats of agent that go with it, by key; refused while one of them is doing a task, which it can
// finish first.
func peoplesSeatsLeaving(q db.Q, agent string) (seats []string, refused string, err error) {
	people, err := team.PersonSeats(q, agent)
	if err != nil {
		return nil, "", err
	}
	var busy []string
	for s := range people {
		seats = append(seats, s)
		at, err := db.DoingTask(q, s)
		if err != nil {
			return nil, "", err
		}
		if at != 0 {
			busy = append(busy, fmt.Sprintf("%s on T%d", s, at))
		}
	}
	slices.Sort(seats)
	slices.Sort(busy)
	if len(busy) > 0 {
		return nil, fmt.Sprintf("%s has people's seats at work (%s): it can go once their tasks are over.", addr.Ref(agent), strings.Join(busy, ", ")), nil
	}
	return seats, "", nil
}
