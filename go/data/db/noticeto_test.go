package db

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

func TestANoticeGoesToTheAgentThatOpenedTheTaskElseNoOne(t *testing.T) {
	for _, c := range []struct {
		name, opener, about, want string
	}{
		{"an agent opened it", "amy", "bob", "amy"},
		{"the agent it is about opened it", "bob", "bob", ""},
		{"a person opened it", "p2", "bob", ""},
		{"nobody is on record", "", "bob", ""},
	} {
		if got := NoticeTo(&Task{OpenedBy: c.opener}, c.about); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := NoticeTo(nil, "bob"); got != "" {
		t.Errorf("no task: %q", got)
	}
}

func TestANoticeAboutAnAgentGoesToTheOpenerOfTheOldestTaskWaitingForIt(t *testing.T) {
	q := open(t)
	if to, tid, err := AgentNoticeTo(q, "bob"); err != nil || to != "" || tid != 0 {
		t.Fatalf("nothing waits for bob: no one, %q %d %v", to, tid, err)
	}
	for _, s := range []sqltext.SQL{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'done', 'bob', 'cat', 1), (2, 'old', 'bob', 'amy', 2), (3, 'new', 'bob', 'cat', 3)",
		"UPDATE tasks SET done_evidence = 'x' WHERE id = 1",
	} {
		if _, err := q.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
	if to, tid, err := AgentNoticeTo(q, "bob"); err != nil || to != "amy" || tid != 2 {
		t.Fatalf("T2 is the oldest still open: %q %d %v", to, tid, err)
	}
}

func TestATaskMovesByAnEventOrACommentFromTheSecondAfterButNotByTheBoardTelling(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 1)"); err != nil {
		t.Fatal(err)
	}
	moved := func() bool {
		m, err := TaskMovedSince(q, 1, 1000)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	for _, s := range []sqltext.SQL{
		`INSERT INTO events(ts, agent, kind, payload) VALUES(1000, 'bob', 'task_begin', '{"task_id": 1}')`,
		`INSERT INTO events(ts, agent, kind, payload) VALUES(2000, 'bob', 'task_timeout_exceeded', '{"task_id": 1}')`,
		`INSERT INTO events(ts, agent, kind, payload) VALUES(2000, 'bob', 'task_begin', '{"task_id": 2}')`,
	} {
		if _, err := q.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
	if moved() {
		t.Fatal("an event in the notice's own second, the board telling, or another task's event is no move")
	}
	if _, err := q.Exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(1001, 'bob', 'task_handoff', '{"task_id": 1}')`); err != nil {
		t.Fatal(err)
	}
	if !moved() {
		t.Fatal("a handoff the second after is a move")
	}
}

func TestAnAgentNoticeIsOverWhenTheAgentActsNotWhenTheBoardWritesAboutIt(t *testing.T) {
	q := open(t)
	n := FounderNotice{Agent: "bob", Reason: "background_prompted", Text: "prompted", At: 1000}
	if err := NoteFounderNotice(q, n); err != nil {
		t.Fatal(err)
	}
	over := func() bool {
		o, err := FounderNoticeOver(q, n)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	if _, err := q.Exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(1005, 'bob', 'stale_background', '{}')`); err != nil {
		t.Fatal(err)
	}
	if over() {
		t.Fatal("the board's own event about bob is not bob acting")
	}
	if _, err := q.Exec("INSERT INTO board_requests(ts, requester, target, body, state) VALUES(1000, 'bob', 'amy', 'same second', 'landed')"); err != nil {
		t.Fatal(err)
	}
	if over() {
		t.Fatal("a message in the notice's own second is not after it")
	}
	if err := ClearOverFounderNotices(q); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := Meta(q, FounderNoticePrefix+"bob:background_prompted"); !ok {
		t.Fatal("a notice not over is kept")
	}
	if _, err := q.Exec("INSERT INTO board_requests(ts, requester, target, body, state) VALUES(1001, 'bob', 'amy', 'back', 'landed')"); err != nil {
		t.Fatal(err)
	}
	if !over() {
		t.Fatal("a message of bob's after it ends it")
	}
	if err := ClearOverFounderNotices(q); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := Meta(q, FounderNoticePrefix+"bob:background_prompted"); ok {
		t.Fatal("a notice that is over is dropped, so it cannot come back")
	}
}

// Whether a task moved is asked on every read that builds the warnings, so it reads that task's events and not every event.
func TestTaskMovedSinceReadsOneTasksEventsByIndex(t *testing.T) {
	rows, err := open(t).Query("EXPLAIN QUERY PLAN "+taskMovedSQL, 1, 1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(plan, "\n"); !strings.Contains(all, "events_task") || strings.Contains(all, "SCAN events") {
		t.Fatal(all)
	}
}
