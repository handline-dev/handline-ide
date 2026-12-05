package session

import (
	"testing"
)

// seatAsk is the founder's comment on task 1, which a temp of a.one is at work on, told to a.one; its comment id.
func (f *founderStops) seatAsk(body string) int64 {
	f.t.Helper()
	res, err := f.d.Exec("INSERT INTO task_comments(task_id, author, body, created_at) VALUES(1, 'p1', ?, 100)", body)
	if err != nil {
		f.t.Fatal(err)
	}
	mid, _ := res.LastInsertId()
	f.exec("INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(?, 'a.one', 0)", mid)
	return mid
}

// notHeld and heldBefore are a Stop's stop_hook_active: whether the hook already held this turn.
const notHeld, heldBefore = false, true

func newSeatStops(t *testing.T) *founderStops {
	f := newFounderStops(t)
	f.exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)")
	f.exec("INSERT INTO agents(workspace, name, owner, created_at, hired_from, hired_for) VALUES(1, 'one-2', 'p1', 0, 'a.one', 1)")
	f.exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'the typo', 'p1', 'p1', 0)")
	f.exec("INSERT INTO events(ts, agent, kind, payload) VALUES(50, 'a.one', 'agent.hired', '{\"seat\": \"a.two\", \"task_id\": 1}')")
	return f
}

// The founder's comment on a task the agent's temp holds holds the agent's Stop once while the agent has not commented there since; a
// Stop paused for its own work puts it off once.
func TestTheFoundersCommentOnATempsTaskHoldsTheAgentsStopOnce(t *testing.T) {
	f := newSeatStops(t)
	f.seatAsk("what did you do?")
	if out := f.stop(notHeld, ""); out != SeatAskNudgeText(1) {
		t.Fatalf("the founder's comment holds the stop: %q", out)
	}
	if out := f.stop(notHeld, ""); out != "" {
		t.Fatalf("the same comment holds it once: %q", out)
	}
	f.seatAsk("and why?")
	paused := `, "background_tasks": [{"id": "b1"}]`
	if out := f.stop(notHeld, paused); out != "" {
		t.Fatalf("a paused Stop puts it off: %q", out)
	}
	if out := f.stop(notHeld, paused); out != SeatAskNudgeText(1) {
		t.Fatalf("and nudges on the next: %q", out)
	}
	f.seatAsk("one more")
	f.exec("INSERT INTO task_comments(task_id, author, body, created_at) VALUES(1, 'a.one', 'I fixed the typo.', 101)")
	if out := f.stop(notHeld, ""); out != "" {
		t.Fatalf("answered by the agent's comment: %q", out)
	}
	f.seatAsk("thanks, and the footer?")
	f.exec("UPDATE agents SET hired_for = NULL")
	if out := f.stop(notHeld, ""); out != "" {
		t.Fatalf("no temp at work on the task: %q", out)
	}
	f.exec("UPDATE agents SET hired_for = 1")
	if out := f.stop(heldBefore, ""); out != "" {
		t.Fatalf("a Stop the hook already held passes: %q", out)
	}
	f.exec("INSERT INTO events(ts, agent, kind, payload) VALUES(200, 'a.one', 'agent.hired', '{\"seat\": \"a.two\", \"task_id\": 1}')")
	if out := f.stop(notHeld, ""); out != "" {
		t.Fatalf("a comment from before the temp's hire: %q", out)
	}
}
