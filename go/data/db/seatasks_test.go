package db

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// A Stop hook asks this each time an agent's turn ends: it must go from the agent's temps to their tasks' comments, not through every
// comment a person ever wrote.
func TestTheUnansweredSeatAskStartsFromTheAgentsTemps(t *testing.T) {
	plan := planOf(t, unansweredSeatAskSQL, "a1", "nudge:")
	temps, comments := strings.Index(plan, " s"), strings.Index(plan, "SEARCH m USING INDEX task_comments_task (task_id=?)")
	if temps < 0 || comments < temps {
		t.Fatalf("not from the temps to their tasks' comments:\n%s", plan)
	}
}

// Each task is one case of a person's comment told to a1; only an unanswered one, said since the hire on a task a temp is at work on, waits.
func TestWhichSeatAsksWaitForTheAgent(t *testing.T) {
	q := open(t)
	exec := func(query sqltext.SQL, args ...any) int64 {
		t.Helper()
		res, err := q.Exec(string(query), args...)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	task := func() int64 {
		t.Helper()
		id, err := NewTask(q, "a task", "a1", "p1", 0, DefaultPriority, "", 0, "")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	hire := func(tid int64, name string, ts int) {
		t.Helper()
		exec("INSERT INTO agents(workspace, name, owner, created_at, hired_from, hired_for) VALUES(1, ?, 'p1', 0, 'a1', ?)", name, tid)
		exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'a1', ?, json_object('task_id', ?))", ts, HiredEventKind, tid)
	}
	say := func(tid int64, author string, ts int, readers ...string) int64 {
		t.Helper()
		id := exec("INSERT INTO task_comments(task_id, author, body, created_at) VALUES(?, ?, 'x', ?)", tid, author, ts)
		for _, r := range readers {
			rid := exec("INSERT INTO board_requests(ts, requester, target, body, kind, state) VALUES(?, ?, ?, 'x', 'say', 'landed')", ts, author, r)
			exec("INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(?, ?, ?)", id, r, rid)
		}
		return id
	}

	exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)")
	waits := task()
	hire(waits, "s1", 100)
	hire(waits, "s2", 100) // two temps on one task are one ask
	say(waits, "p1", 110, "a1")
	newest := say(waits, "p1", 120, "a1")
	answered := task()
	hire(answered, "s3", 100)
	say(answered, "p1", 110, "a1")
	say(answered, "a1", 120)
	before := task()
	say(before, "p1", 90, "a1")
	hire(before, "s4", 100)
	noTemp := task()
	say(noTemp, "p1", 110, "a1")
	notTold := task()
	hire(notTold, "s5", 100)
	say(notTold, "p1", 110, "a2")
	byAgent := task()
	hire(byAgent, "s6", 100)
	say(byAgent, "a2", 110, "a1")
	later := task()
	hire(later, "s7", 100)
	say(later, "a1", 105)
	last := say(later, "p2", 130, "a1")

	for name, c := range map[string]struct {
		tid  int64
		open bool
	}{
		"unanswered": {waits, true}, "answered": {answered, false}, "said before the hire": {before, false}, "no temp": {noTemp, false},
		"told another agent": {notTold, false}, "an agent's comment": {byAgent, false}, "answered only before it": {later, true},
	} {
		if open, err := SeatAskOpen(q, "a1", c.tid); err != nil || open != c.open {
			t.Errorf("%s: open %v %v, want %v", name, open, err, c.open)
		}
	}
	next := func(want, wantComment int64) {
		t.Helper()
		if tid, mid, err := UnansweredSeatAsk(q, "a1", "nudge:"); err != nil || tid != want || mid != wantComment {
			t.Fatalf("task %d comment %d %v, want %d %d", tid, mid, err, want, wantComment)
		}
	}
	nudged := func(mid int64) {
		t.Helper()
		exec("INSERT INTO events(ts, agent, kind, dedup_key) VALUES(200, 'a1', 'nudged', 'nudge:' || ?)", mid)
	}
	next(later, last)
	nudged(last)
	next(waits, newest)
	nudged(newest)
	next(0, 0)
}
