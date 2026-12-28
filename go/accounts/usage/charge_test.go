package usage

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// chargeBoard is ownerEnv (a1 owns task 1, a2 task 3, task 2 closed) with a1's session sess-a known from its hooks.
type chargeBoard struct {
	t   *testing.T
	e   *Env
	q   db.Q
	t0  int64
	req int64
	now *int64
}

func newChargeBoard(t *testing.T) *chargeBoard {
	e, q, now := ownerEnv(t)
	b := &chargeBoard{t: t, e: e, q: q, t0: *now - 10_000, req: 100, now: now}
	b.hook("a1", "SessionStart", "sess-a", b.t0-1)
	return b
}

func (b *chargeBoard) exec(query sqltext.SQL, args ...any) {
	b.t.Helper()
	if _, err := b.q.Exec(string(query), args...); err != nil {
		b.t.Fatalf("%s: %v", query, err)
	}
}

func (b *chargeBoard) hook(agent, kind, session string, ts int64) {
	b.exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, ?)", ts, agent, kind, fmt.Sprintf(`{"session_id": %q}`, session))
}

// deliver types a request into agent at ts: a task given (kind task, linked), or a comment on task told (comment > 0).
func (b *chargeBoard) deliver(agent string, ts int64, kind string, task, comment int64) {
	b.t.Helper()
	b.req++
	b.exec("INSERT INTO board_requests(id, ts, requester, target, body, kind, state, typed_at) VALUES(?, ?, 'sys', ?, 'x', ?, 'landed', ?)",
		b.req, ts, agent, kind, ts)
	if comment > 0 {
		b.exec("INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(?, ?, 'h', 'c', ?)", comment, task, ts)
		b.exec("INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(?, ?, ?)", comment, agent, b.req)
		return
	}
	b.exec("INSERT INTO task_requests(task_id, request_id) VALUES(?, ?)", task, b.req)
}

func (b *chargeBoard) at(session string, ts int64) Charge {
	b.t.Helper()
	c, err := b.e.NewCharger(b.q)
	if err != nil {
		b.t.Fatal(err)
	}
	got, err := c.At(session, ts)
	if err != nil {
		b.t.Fatal(err)
	}
	return got
}

func TestACommentOnAnotherTaskChargesItsTurnThereAndTheNextTurnGoesBack(t *testing.T) {
	b := newChargeBoard(t)
	t0 := b.t0
	b.deliver("a1", t0, "task", 1, 0)
	b.hook("a1", "Stop", "sess-a", t0+50)
	b.deliver("a1", t0+100, "say", 3, 9) // a comment on a2's task 3
	b.hook("a1", "Stop", "sess-a", t0+150)
	b.deliver("a1", t0+200, "task", 3, 0) // a turn on task 3, which a1 does not own
	b.hook("a1", "Stop", "sess-a", t0+250)
	for _, c := range []struct {
		ts   int64
		want int64
	}{{t0 + 10, 1}, {t0 + 110, 3}, {t0 + 150, 3}, {t0 + 160, 1}, {t0 + 210, 3}, {t0 + 260, 1}} {
		if got := b.at("sess-a", c.ts); got != (Charge{"a1", c.want}) {
			t.Errorf("at +%d: %+v, want task %d", c.ts-t0, got, c.want)
		}
	}
}

func TestACallReadLateGetsTheTaskItWouldHaveGotAtOnce(t *testing.T) {
	b := newChargeBoard(t)
	b.deliver("a1", b.t0, "task", 1, 0)
	*b.now = b.t0 + 3600
	if got := b.at("sess-a", b.t0+10); got != (Charge{"a1", 1}) {
		t.Fatalf("%+v", got)
	}
}

func TestACallAfterTheAgentsDoneAndBeforeItsNextDeliveryGetsNoTask(t *testing.T) {
	b := newChargeBoard(t)
	t0 := b.t0
	b.deliver("a1", t0, "task", 1, 0)
	b.exec("UPDATE tasks SET done_at = ? WHERE id = 1", t0+300)
	b.exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'a2', 'task_handoff', '{"task_id": 3, "from": "a2", "to": "a1"}')`, t0+400)
	b.deliver("a1", t0+400, "task", 3, 0)
	for _, c := range []struct {
		ts   int64
		want int64
	}{{t0 + 299, 1}, {t0 + 310, 0}, {t0 + 410, 3}} {
		if got := b.at("sess-a", c.ts); got != (Charge{"a1", c.want}) {
			t.Errorf("at +%d: %+v, want task %d", c.ts-t0, got, c.want)
		}
	}
	b.exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'a1', 'block_task', '{"task_id": 3, "blocks_on": 1}')`, t0+500)
	if got := b.at("sess-a", t0+510); got != (Charge{"a1", 0}) {
		t.Fatalf("a blocked task is held by nobody: %+v", got)
	}
}

func TestASessionFromBeforeARestartKeepsItsAgent(t *testing.T) {
	b := newChargeBoard(t)
	b.hook("a1", "UserPromptSubmit", "sess-old", b.t0-5000) // a1's status file now names sess-a
	b.deliver("a1", b.t0, "task", 1, 0)
	if got := b.at("sess-old", b.t0+10); got != (Charge{"a1", 1}) {
		t.Fatalf("%+v", got)
	}
	if got := b.at("sess-b", b.t0+10); got.Agent != "a2" {
		t.Fatalf("a resume id with no hook yet is its agent's: %+v", got)
	}
	if got := b.at("nobody", b.t0+10); got != (Charge{}) {
		t.Fatalf("%+v", got)
	}
}

func TestHandingOnOrAnOwnerEditEndsTheHoldAndANewSessionStartsItsOwnTurn(t *testing.T) {
	b := newChargeBoard(t)
	t0 := b.t0
	b.deliver("a1", t0, "task", 1, 0)
	b.exec("UPDATE board_requests SET typed_at = NULL, landed_at = ? WHERE id = ?", t0, b.req) // reached a1 without being typed
	if got := b.at("sess-a", t0+10); got != (Charge{"a1", 1}) {
		t.Fatalf("landed: %+v", got)
	}
	b.exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'a1', 'task_handoff', '{"task_id": 1, "from": "a1", "to": "a2"}')`, t0+100)
	if got := b.at("sess-a", t0+110); got != (Charge{"a1", 0}) {
		t.Fatalf("handed on: %+v", got)
	}
	// Task 3, a2's until an owner edit at +200 gave it to a1: a delivery at +150 was a turn, not a hold; one at +250 is a1's.
	b.deliver("a1", t0+150, "task", 3, 0)
	b.hook("a1", "Stop", "sess-a", t0+160)
	if got := b.at("sess-a", t0+170); got != (Charge{"a1", 0}) {
		t.Fatalf("a turn on a2's task ended with its Stop: %+v", got)
	}
	b.exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'h', 'edit_task', '{"task_id": 3, "owner": {"old": "a2", "new": "a1"}}')`, t0+200)
	b.exec("UPDATE tasks SET owner = 'a1' WHERE id = 3")
	if got := b.at("sess-a", t0+210); got != (Charge{"a1", 0}) {
		t.Fatalf("an owner edit alone delivers nothing: %+v", got)
	}
	b.deliver("a1", t0+250, "task", 3, 0)
	b.deliver("a1", t0+300, "say", 1, 9) // a comment on task 1, then a restart
	b.hook("a1", "SessionStart", "sess-new", t0+310)
	if got := b.at("sess-new", t0+320); got != (Charge{"a1", 3}) {
		t.Fatalf("a new session's first turn holds task 3: %+v", got)
	}
}
