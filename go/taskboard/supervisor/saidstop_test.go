package supervisor

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// turn records one turn of agent: a prompt, a say to the founder when said, and the Stop.
func (r *rig) turn(agent string, said bool) {
	r.t.Helper()
	agent = r.k(agent)
	r.clock++
	_, err := db.AddEvent(r.DB, agent, "UserPromptSubmit")
	r.must(err)
	if said {
		r.clock++
		_, err = db.AddRequest(r.DB, db.NewRequest{Requester: agent, Target: actor.OwnerKey, Body: "may I open the PR?", Kind: "say"})
		r.must(err)
	}
	r.clock++
	_, err = db.AddEvent(r.DB, agent, "Stop")
	r.must(err)
}

func (r *rig) saidStopNotices(agent string, tid int64) int {
	n := 0
	for _, b := range r.saysTo(agent) {
		if b == SaidStopText(tid) {
			n++
		}
	}
	return n
}

func TestAnAgentThatWroteToTheFounderAndStoppedWithADoingTaskIsToldOncePerTurn(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the PR")
	r.turn(r.k("bob"), true)
	r.must(r.SweepSaidAndStopped())
	r.must(r.SweepSaidAndStopped())
	if n := r.saidStopNotices(r.k("bob"), tid); n != 1 {
		t.Fatalf("told %d times, want once: %v", n, r.saysTo(r.k("bob")))
	}
	r.turn(r.k("bob"), false) // a turn with no say: nothing new
	r.must(r.SweepSaidAndStopped())
	r.turn(r.k("bob"), true) // it asks again in a later turn: told again
	r.must(r.SweepSaidAndStopped())
	if n := r.saidStopNotices(r.k("bob"), tid); n != 2 {
		t.Fatalf("told %d times over three turns, want 2", n)
	}
}

func TestNoNoticeWithNoDoingTask(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("alice"))
	r.turn(r.k("alice"), true) // a say with no task held
	r.must(r.SweepSaidAndStopped())
	if says := r.saysTo(r.k("alice")); len(says) != 0 {
		t.Fatalf("told with no doing task: %v", says)
	}
}

// The notice names the one route to the founder the board has: their turn on the task, not a handoff or an @human comment.
func TestTheSaidStopNoticeDoesNotTellAnAgentToHandTheTaskToTheFounder(t *testing.T) {
	text := SaidStopText(7)
	if strings.Contains(text, "handoff") || strings.Contains(text, "@human") || !strings.Contains(text, "hl task comment T7 add") || !strings.Contains(text, "--turn human") {
		t.Fatalf("the notice must point at the founder's turn: %s", text)
	}
}

// This is read for each agent at rest every tick: by the turn's time, not through every message the agent ever wrote to a person.
func TestWhatATurnSaidIsReadByItsTime(t *testing.T) {
	r := newRig(t)
	rows, err := r.DB.Query(string("EXPLAIN QUERY PLAN "+saidToAPersonSQL), "a1", 1, 2)
	r.must(err)
	defer rows.Close()
	var plan string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		r.must(rows.Scan(&id, &parent, &unused, &detail))
		plan += detail + "\n"
	}
	r.must(rows.Err())
	if !strings.Contains(plan, "requests_requester (requester=? AND ts>? AND ts<?)") {
		t.Fatalf("not by the time:\n%s", plan)
	}
}
