package taskwrites

import (
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
)

// taskSeat is who task tid given to `to` goes to: the agent a temp was hired from (paths.TakesTask), and of an agent, the seat of it that
// serves the task's person (team.SeatFor), so the work keeps its person through the chain; the agent itself when no person is in the
// task's chain (addr.ChainPerson).
func taskSeat(q db.Q, to string, tid int64) (string, error) {
	return chainSeat(q, to, addr.NewTask{}, tid)
}

// newTaskSeat is taskSeat of a task as t, not opened yet.
func newTaskSeat(q db.Q, to string, t addr.NewTask) (string, error) {
	return chainSeat(q, to, t, 0)
}

func chainSeat(q db.Q, to string, t addr.NewTask, tid int64) (string, error) {
	to, err := paths.TakesTask(q, to, tid)
	if err != nil {
		return "", err
	}
	person, err := addr.ChainPerson(q, t, tid)
	if err != nil || person == "" {
		return to, err
	}
	return team.SeatFor(q, to, person, time.Now().Unix())
}

// handoffSeat is taskSeat of a handoff of task tid to `to`, and agents, the agents a handoff may go to, with that seat when `to` is one.
func handoffSeat(q db.Q, to string, tid int64, agents []string) (string, []string, error) {
	seat, err := taskSeat(q, to, tid)
	if err != nil || seat == to || !slices.Contains(agents, to) || slices.Contains(agents, seat) {
		return seat, agents, err
	}
	return seat, append(slices.Clone(agents), seat), nil
}
