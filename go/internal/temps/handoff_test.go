package temps_test

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/taskboard/supervisor"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type noProposals struct{}

func (noProposals) OpenProposalOf(int64) string { return "" }
func (noProposals) Answered(db.Q, string, *db.Request, string) (string, string, error) {
	return "", "", nil
}

type noEval struct{}

func (noEval) QueuedOrIdle(db.Q, string, string) error { return nil }

// noStart starts nothing: the seat stays without a session, as one waiting for room does.
type noStart struct{}

func (noStart) StartForWork(db.Q, string) string         { return "" }
func (noStart) WakeAgent(db.Q, string) (bool, string)    { return false, "" }
func (noStart) AccountWait(db.Q, string) (string, error) { return "", nil }

// With the daemon's own hand-off: a seat it has not reached yet holds the next hire back; once the seat's session took the task and ended
// (it waits on the founder), the next task for the busy agent goes to a new seat instead of waiting for good.
func TestASeatThatTookItsTaskAndEndedHoldsNoHireBack(t *testing.T) {
	r := newRig(t)
	tell := &supervisor.Env{DB: r.db, Home: r.home, Log: func(string, ...any) {},
		Ports: supervisor.Ports{Proposals: noProposals{}, Evaluate: noEval{}, Lifecycle: noStart{}}}
	r.env.HandOff = func(tid int64, agent, note string) error {
		return taskwrites.HandOffAsDaemon(r.db, r.home, tell, tid, agent, note)
	}
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	if !r.env.Waiting(ui) {
		t.Fatal("a seat the hand-off has not reached reads as started")
	}
	var rid int64
	r.must(r.db.QueryRow("SELECT r.id FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = ?",
		tid, seat).Scan(&rid))
	r.must(db.MarkLanded(r.db, rid))
	if r.env.Waiting(ui) {
		t.Fatal("a seat whose session took its task reads as starting")
	}
	if next := r.env.Hire(ui, r.task(ui), "note"); next == "" || next == seat {
		t.Fatalf("the next task went to seat %q, want a new one", next)
	}
}
