package session

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// A founder's message typed into the agent's terminal and left unanswered holds its Stop once: never again for that message, again for
// a new one, not for one answered with a say or a Stop the hook already held, and an error lets the Stop through.
// founderStops is a rig for the Stop hook's founder nudge: the founder's message typed into a.one's terminal and landed at landed, a Stop
// recorded as the daemon records it, the nudge asked for a Stop input (more holds its fields after stop_hook_active), and its text.
type founderStops struct {
	t *testing.T
	d *sql.DB
	e *Env
}

func newFounderStops(t *testing.T) *founderStops {
	d := storetest.Open(t)
	return &founderStops{t: t, d: d, e: &Env{DB: d, Home: t.TempDir()}}
}

func (f *founderStops) exec(q sqltext.SQL, args ...any) {
	f.t.Helper()
	storetest.Exec(f.t, f.d, q, args...)
}

func (f *founderStops) typed(landed int64) int64 {
	f.t.Helper()
	rid, err := db.AddRequest(f.d, db.NewRequest{Requester: actor.OwnerKey, Target: "a.one", Kind: "say", Body: "how is it going?"})
	if err != nil {
		f.t.Fatal(err)
	}
	f.exec("UPDATE board_requests SET founder_auth = 1, landed_at = ?, state = 'landed' WHERE id = ?", landed, rid)
	return rid
}

func (f *founderStops) stopped(at int64) {
	f.exec("INSERT INTO events(ts, agent, kind) VALUES(?, 'a.one', 'Stop')", at)
}

func (f *founderStops) stop(active bool, more string) string {
	f.t.Helper()
	var raw map[string]any
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"hook_event_name": "Stop", "session_id": "s1", "stop_hook_active": %v%s}`, active, more)), &raw); err != nil {
		f.t.Fatal(err)
	}
	return f.e.FounderNudge("a.one", raw)
}

func (f *founderStops) held(rid int64) string { return FounderNudgeText(db.MsgName(f.d, rid)) }

func TestAFoundersUnansweredMessageHoldsTheStopOncePerMessage(t *testing.T) {
	f := newFounderStops(t)
	d, exec, typed, stopped, held := f.d, f.exec, f.typed, f.stopped, f.held
	stop := func(active bool) string { t.Helper(); return f.stop(active, "") }

	first := typed(100)
	if out := stop(false); out != held(first) {
		t.Fatalf("an unanswered message holds the stop: %s", out)
	}
	stopped(101)
	if out := stop(false); out != "" {
		t.Fatalf("the same message is never nudged again: %s", out)
	}
	typed(90)
	if out := stop(false); out != "" {
		t.Fatalf("a message that landed before the last stop is not this turn's: %s", out)
	}
	second := typed(102)
	if out := stop(false); out != held(second) {
		t.Fatalf("a new message is nudged again: %s", out)
	}
	stopped(103)
	typed(104)
	answer, err := db.AddRequest(d, db.NewRequest{Requester: "a.one", Target: actor.OwnerKey, Kind: "say", Body: "going well"})
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE board_requests SET ts = 105 WHERE id = ?", answer)
	if out := stop(false); out != "" {
		t.Fatalf("an answered message is not nudged: %s", out)
	}
	stopped(106)
	request := typed(108)
	exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(8, 'asked', 'a.one', 'human', 1, ?)", request)
	exec("INSERT INTO task_requests(task_id, request_id) VALUES(8, ?)", request)
	exec("INSERT INTO task_requests(task_id, request_id) VALUES(8, ?)", typed(109))
	exec("UPDATE board_requests SET founder_auth = 0 WHERE id = ?", typed(109))
	if out := stop(false); out != "" {
		t.Fatalf("a task made from it or linked to it, or a message not typed by the founder is no nudge: %s", out)
	}
	third := typed(110)
	if out := stop(true); out != "" {
		t.Fatalf("a stop the hook already held passes: %s", out)
	}
	if out := stop(false); out != held(third) {
		t.Fatalf("the held stop left the message unanswered: %s", out)
	}
	stopped(111)
	woke := typed(0)
	exec("UPDATE board_requests SET landed_at = NULL, state = 'queued', typed_at = 112 WHERE id = ?", woke)
	if out := stop(false); out != held(woke) {
		t.Fatalf("a wake's message the sweep has yet to see land is this turn's by its typing: %s", out)
	}
	stopped(113)
	late := typed(0)
	exec("UPDATE board_requests SET typed_at = 114, landed_at = 130, state = 'landed' WHERE id = ?", late)
	exec("INSERT INTO board_requests(requester, target, kind, body, ts, state) VALUES('a.one', ?, 'say', 'answer', 120, 'landed')", actor.OwnerKey)
	stopped(125)
	if out := stop(false); out != "" {
		t.Fatalf("an answer made after the typing and before the landing counts: %s", out)
	}
	typed(135)
	exec("DROP TABLE task_requests")
	if out := stop(false); out != "" {
		t.Fatalf("an error lets the stop through: %s", out)
	}
}

func TestAnAgentOpenedTaskAloneDoesNotAnswerTheMessage(t *testing.T) {
	f := newFounderStops(t)
	message := f.typed(100)
	f.exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(8, 'work', 'a.one', 'a.one', 1, ?)", message)
	const active = false
	if out := f.stop(active, ""); out != f.held(message) {
		t.Fatalf("an agent-opened task alone should leave the message unanswered: %s", out)
	}
}

// A Stop that only pauses for the session's own background task or scheduled wakeup puts the nudge off once per message, though the
// daemon records that Stop: the next Stop nudges, even one listing a recurring cron again. Empty lists are a plain Stop.
func TestAStopPausedForItsOwnBackgroundWorkPutsTheNudgeOffOnce(t *testing.T) {
	f := newFounderStops(t)
	typed, stopped, held := f.typed, f.stopped, f.held
	stop := func(lists string) string { t.Helper(); return f.stop(false, lists) }
	shell := `, "background_tasks": [{"id": "b1", "type": "shell", "status": "running", "command": "go test ./..."}], "session_crons": []`
	loop := `, "background_tasks": [], "session_crons": [{"id": "c1", "schedule": "*/10 * * * *", "recurring": true, "prompt": "check"}]`

	first := typed(100)
	if out := stop(shell); out != "" {
		t.Fatalf("a stop paused on its own task is not nudged: %s", out)
	}
	stopped(101)
	if out := stop(`, "background_tasks": [], "session_crons": []`); out != held(first) {
		t.Fatalf("the stop after the wakeup is nudged: %s", out)
	}
	stopped(102)
	second := typed(103)
	if out := stop(loop); out != "" {
		t.Fatalf("a stop paused on its own wakeup is not nudged: %s", out)
	}
	stopped(104)
	if out := stop(loop); out != held(second) {
		t.Fatalf("a recurring cron puts the nudge off only once: %s", out)
	}
}
