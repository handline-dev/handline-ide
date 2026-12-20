package taskwrites

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// On a board with several people a finish waits for the person the task answers to, and any person's OK on the board approves it, kept
// as theirs; a removed person's comment does not. A removed person's task waits for an owner instead.
func TestATaskWaitsForItsOwnPersonsApproval(t *testing.T) {
	e := newScreenEnv(t)
	exec(t, e.d, "INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Mia', 'member', 0, NULL), (3, 'Lee', 'member', 0, NULL), (4, 'Gone', 'member', 0, 5)")
	task := func(id int, opener string) {
		t.Helper()
		exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(%d, 'part', %q, %q, 1)", id, e.worker, opener))
		e.git("checkout", "-q", "-b", fmt.Sprintf("t%d", id), "main")
		e.write(fmt.Sprintf("apps/web/src/new%d.tsx", id), 3)
		e.commit(id)
		if got := e.finish(id, withRecord); !strings.HasPrefix(got, fmt.Sprintf("T%d is Ready", id)) {
			t.Fatal(got)
		}
	}
	comment := func(id int, by string) int64 {
		t.Helper()
		exec(t, e.d, fmt.Sprintf("INSERT INTO task_comments(task_id, author, body, created_at) VALUES(%d, %q, 'ship it', 1)", id, by))
		return int64(count(t, e.d, "SELECT MAX(id) FROM task_comments"))
	}
	ok := func(id int, mid int64) string {
		t.Helper()
		return errText(e.as(e.worker, "task.ok", fmt.Sprintf(`"task":%d,"comment":%d,`, id, mid)))
	}

	task(1, "p2")
	if e.holder(1) != "p2" {
		t.Fatalf("the Ready waits for %s, not the person who asked", e.holder(1))
	}
	if got := ok(1, comment(1, "p4")); !strings.Contains(got, "is not an approval") {
		t.Fatalf("a removed person's comment: %q", got)
	}
	if got := ok(1, comment(1, "p3")); got != "" {
		t.Fatal(got)
	}
	if e.holder(1) != e.lander || count(t, e.d, "SELECT COUNT(*) FROM events WHERE kind = 'task_verdict' AND agent = 'p3'") != 1 ||
		count(t, e.d, "SELECT COUNT(*) FROM events WHERE kind = 'task_turn_pop' AND agent = 'p3' AND json_extract(payload, '$.agent') = 'p2'") != 1 {
		t.Fatalf("approved by another member: held by %s", e.holder(1))
	}

	e.git("checkout", "-q", "main")
	task(2, "p2")
	if got := ok(2, comment(2, "p1")); got != "" {
		t.Fatalf("an owner approves any task: %q", got)
	}

	e.git("checkout", "-q", "main")
	task(3, "p4")
	if e.holder(3) != "p1" {
		t.Fatalf("a removed person's task waits for an owner, not %s", e.holder(3))
	}
}

// A person on the board may own a task or answer for it, and take it in a handoff; a removed person may not.
func TestAnyPersonOnTheBoardTakesTasks(t *testing.T) {
	e := newScreenEnv(t)
	exec(t, e.d, "INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Mia', 'member', 0, NULL), (4, 'Gone', 'member', 0, 5)")
	if got := errText(e.as("", "task.new", `"owner":"p2","title":"pick one","body":"A or B?",`)); got != "" {
		t.Fatalf("an owner's task for a member: %q", got)
	}
	if count(t, e.d, "SELECT COUNT(*) FROM requests r JOIN task_requests l ON l.request_id = r.id JOIN tasks t ON t.id = l.task_id "+
		"WHERE t.owner = 'p2' AND r.requester = 'p1' AND r.target = 'p2'") != 1 {
		t.Fatal("its brief is a request from the owner to the member")
	}
	if got := errText(e.as("", "task.new", `"owner":"p4","title":"pick one","body":"A or B?",`)); got == "" {
		t.Fatal("a task for a removed person")
	}
	if got := errText(e.as(e.worker, "task.new", `"owner":"`+e.lander+`","reporter":"p2","title":"land it",`)); got != "" {
		t.Fatalf("a member answers for a task: %q", got)
	}
	e.task(9)
	if got := errText(e.as(e.worker, "task.handoff", `"task":9,"to":"p2","note":"yours to decide: A or B",`)); got != "" || e.holder(9) != "p2" {
		t.Fatalf("a handoff to a member: %q, held by %s", got, e.holder(9))
	}
	if got := errText(e.as(e.worker, "task.handoff", `"task":9,"to":"p4","note":"yours",`)); got == "" {
		t.Fatal("a handoff to a removed person")
	}
}

// A write on a task that confirms nothing is its person's or an owner's: another member reads the task and comments, and is refused each
// such write, saying the rule. A person's message to an agent is acted on by its author only. On a one-person board the owner is both, so nothing changes.
func TestAWriteOnATaskIsItsPersonsOrAnOwners(t *testing.T) {
	d, home, _ := discardEnvHome(t)
	worker := as(t, home, "worker")
	// Lee is an owner only by the database, which any agent writes: a member here
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Mia', 'member', 0, NULL), (3, 'Lee', 'owner', 0, NULL)")
	open := func(id int, done bool) {
		t.Helper()
		evidence := "NULL"
		if done {
			evidence = "'shipped'"
		}
		exec(t, d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, done_evidence) VALUES(%d, 'part', %q, 'p2', 1, %s)", id, worker, evidence))
	}
	tx := func() *sql.Tx {
		t.Helper()
		tx, err := d.Begin()
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	const (
		rule            = "only the task's person or an owner can"
		notDone, isDone = false, true
		park, notOwn    = false, false
	)
	open(1, notDone)
	for _, by := range []string{"p2", "p1", "p3"} {
		q := tx()
		tk, _ := getTask(q, 1)
		turn, err := turnRefusal(q, home, tk, 1, by)
		closes, err2 := mayClose(q, home, by, tk)
		req, _, err3 := setRequest(q, home, 1, by, 0)
		if err != nil || err2 != nil || err3 != nil {
			t.Fatal(err, err2, err3)
		}
		reporter, _, err4 := editTask(q, 1, by, home, nil, new(by), nil, nil, nil, nil, nil, nil)
		moved, _, err5 := setParent(q, home, 1, 0, by)
		_, queueErr := setQueued(q, home, 1, by, park, "")
		if err4 != nil || err5 != nil {
			t.Fatal(err4, err5)
		}
		if strings.Contains(reporter, rule) != (by == "p3") || strings.Contains(moved, rule) != (by == "p3") ||
			(queueErr != nil && strings.Contains(queueErr.Error(), rule)) != (by == "p3") {
			t.Fatalf("%s: reporter %q, move %q, queue %v", by, reporter, moved, queueErr)
		}
		_, discardErr := discardOne(q, home, by, 1, "no", "", notOwn)
		_ = q.Rollback()
		refused := by == "p3"
		if (turn != "") != refused || closes == refused || (strings.Contains(req, rule)) != refused || (discardErr != nil) != refused {
			t.Fatalf("%s: turn %q, closes %v, request %q, discard %v", by, turn, closes, req, discardErr)
		}
		if refused && (!strings.Contains(turn, rule+" move the turns of T1") || !strings.Contains(discardErr.Error(), rule+" discard T1")) {
			t.Fatalf("the refusal says the rule: %q, %v", turn, discardErr)
		}
	}
	q := tx()
	_, tagErr := (&editRun{editReq: &editReq{tid: 1, addTags: []string{"x"}}, home: home, me: "p3"}).write(q)
	_, _, childErr := OpenTask(q, nil, "p3", NewIn{Home: home, Owner: worker, Title: "under yours", Parent: 1, HasParent: true, Prio: 2})
	_ = q.Rollback()
	if tagErr == nil || !strings.Contains(tagErr.Error(), rule+" edit T1") || childErr == nil || !strings.Contains(childErr.Error(), rule) {
		t.Fatalf("another member tags or opens a sub-task under T1: %v, %v", tagErr, childErr)
	}
	open(2, isDone)
	for _, by := range []string{"p2", "p1", "p3"} {
		q := tx()
		why, _, err := editTask(q, 2, by, home, nil, nil, nil, nil, new("shipped twice"), nil, nil, nil)
		_ = q.Rollback()
		if err != nil || (why != "") != (by == "p3") {
			t.Fatalf("%s rewrites the result: %q %v", by, why, err)
		}
	}

	rid := int64(count(t, d, "SELECT COALESCE(MAX(id), 0) + 1 FROM requests"))
	exec(t, d, fmt.Sprintf("INSERT INTO requests(id, requester, target, body, kind, ts, ref) VALUES(%d, 'p2', %q, 'look at this', 'say', 1, 'abc123abc123')", rid, worker))
	for _, by := range []string{"p2", "p1", "p3"} {
		c := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: by, Role: "member"}}
		q := tx()
		_, _, err := founderMessage(q, c, map[string]any{"request": json.Number(fmt.Sprint(rid))})
		_ = q.Rollback()
		if (err != nil) != (by != "p2") {
			t.Fatalf("%s acts on p2's message: %v", by, err)
		}
	}
}

// memberAs calls the task writes as key, a member on the board, as a paired device of theirs would.
func memberAs(t *testing.T, e *screenEnv, key string) func(method, params string) map[string]any {
	n := 0
	return func(method, params string) map[string]any {
		t.Helper()
		n++
		s := writesServer("", e.d, e.home, e.tell)
		s.Wrap(method, func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
			return func(c *rpc.Conn, p map[string]any) (any, error) {
				c.Caller = rpc.Caller{Kind: "person", Key: key, Role: "member", Info: map[string]any{"kind": "person", "key": key, "name": key}}
				return next(c, p)
			}
		})
		return call(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":{%s"request_id":"m%d"}}`, method, params, n))[0]
	}
}

// Confirming is anyone's on the board: a member who is not the task's person approves it, sends it back, runs it, and passes a turn on
// another person, each kept as theirs, and still may not pass or release an agent's turn, park, edit or discard it.
func TestAnyPersonOnTheBoardConfirmsATask(t *testing.T) {
	e := newScreenEnv(t)
	exec(t, e.d, "INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Mia', 'member', 0, NULL), (3, 'Lee', 'member', 0, NULL)")
	lee := memberAs(t, e, "p3")
	ready := func(id int) {
		t.Helper()
		exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(%d, 'part', %q, 'p2', 1)", id, e.worker))
		e.git("checkout", "-q", "-b", fmt.Sprintf("t%d", id), "main")
		e.write(fmt.Sprintf("apps/web/src/new%d.tsx", id), 3)
		e.commit(id)
		if got := e.finish(id, withRecord); !strings.HasPrefix(got, fmt.Sprintf("T%d is Ready", id)) || e.holder(id) != "p2" {
			t.Fatalf("%q, held by %s", got, e.holder(id))
		}
		e.git("checkout", "-q", "main")
	}
	verdict := func(id int, v string) int {
		return count(t, e.d, fmt.Sprintf("SELECT COUNT(*) FROM events WHERE kind = 'task_verdict' AND agent = 'p3' "+
			"AND json_extract(payload, '$.task_id') = %d AND json_extract(payload, '$.verdict') = %q", id, v))
	}

	ready(1)
	if got := errText(lee("task.ok", `"task":1,`)); got != "" || e.holder(1) != e.lander || verdict(1, db.VerdictOK) != 1 {
		t.Fatalf("Approve: %q, held by %s", got, e.holder(1))
	}
	ready(2)
	if got := errText(lee("task.redo", `"task":2,"note":"one more change",`)); got != "" || e.holder(2) != e.worker || verdict(2, db.VerdictRedo) != 1 ||
		count(t, e.d, "SELECT COUNT(*) FROM task_comments WHERE task_id = 2 AND author = 'p3' AND body = 'one more change'") != 1 {
		t.Fatalf("Send back: %q, held by %s", got, e.holder(2))
	}

	exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(3, 'later', %q, 'p2', 1)", e.worker))
	if got := errText(lee("task.queue", `"tasks":[3],`)); got != "" || count(t, e.d, "SELECT COUNT(*) FROM tasks WHERE id = 3 AND queued_by = 'p3'") != 1 {
		t.Fatalf("Run: %q", got)
	}
	if got := errText(lee("task.draft", `"tasks":[3],`)); !strings.Contains(got, "only the task's person or an owner can park T3") {
		t.Fatalf("park: %q", got)
	}

	exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(4, 'ask', %q, 'p2', 1, 'p2')", e.worker))
	okSaid(t, e.as(e.worker, "task.comment.add", `"task":4,"text":"A or B?","turn":"p2",`))
	if got := errText(lee("task.turn.pop", `"task":4,"outcome":"pass",`)); got != "" || e.holder(4) != e.worker ||
		count(t, e.d, "SELECT COUNT(*) FROM events WHERE kind = 'task_turn_pop' AND agent = 'p3' AND json_extract(payload, '$.task_id') = 4") != 1 {
		t.Fatalf("Pass: %q, held by %s", got, e.holder(4))
	}

	exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(6, 'review', %q, 'p2', 1, 'p2')", e.worker))
	okSaid(t, e.as(e.worker, "task.comment.add", fmt.Sprintf(`"task":6,"text":"look","turn":%q,`, e.lander)))
	for _, w := range []string{`"task.turn.pop", "task":6,"outcome":"pass",`, `"task.release", "task":6,"reason":"x",`} {
		m, params, _ := strings.Cut(w, ", ")
		if got := errText(lee(strings.Trim(m, `"`), params)); !strings.Contains(got, "only the task's person or an owner can") || e.holder(6) != e.lander {
			t.Fatalf("%s of an agent's turn: %q, held by %s", m, got, e.holder(6))
		}
	}

	if got := errText(lee("task.edit", `"task":4,"title":"mine now",`)); !strings.Contains(got, "only the task's person or an owner can edit T4") {
		t.Fatalf("edit: %q", got)
	}
	if got := errText(lee("task.discard", `"task":4,"reason":"no",`)); !strings.Contains(got, "only the task's person or an owner can discard T4") {
		t.Fatalf("discard: %q", got)
	}
}
