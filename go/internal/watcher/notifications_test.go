package watcher

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// doneWorld is a board where every task the founder opens for the agent ui is one they hear is done, and its Notifications watch.
func doneWorld(t *testing.T) (*sql.DB, *stream.Log, func() *Notifications) {
	t.Helper()
	d, l := rig(t)
	home := t.TempDir()
	exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'handline', '', 0)")
	exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(8, 1, 'ui', 'p1', 0)")
	return d, l, func() *Notifications { return &Notifications{Reads: &reads.Env{DB: d, Home: home}} }
}

func doneTask(t *testing.T, d *sql.DB, id int, payload string) {
	t.Helper()
	exec(t, d, "INSERT OR IGNORE INTO tasks(id, title, owner, opened_by, created_at) VALUES(?, ?, 'a8', 'p1', 1)", id, fmt.Sprintf("t%d", id))
	exec(t, d, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'a8', 'mark_task_done', ?)", id, payload)
}

func TestADoneIsToldOnceFromTheCursorAndHistoryIsNotNews(t *testing.T) {
	d, l, watch := doneWorld(t)
	doneTask(t, d, 1, `{"task_id": 1}`)
	n := watch()
	if err := n.Scan(d, l.Append); err != nil || len(noticesTold(t, l, 0)) != 0 {
		t.Fatalf("history was news: %v %v", err, noticesTold(t, l, 0))
	}
	doneTask(t, d, 2, `{"task_id": 2, "done": true}`)
	doneTask(t, d, 3, `{"task_id": 3, "done": false}`) // a reopening says nothing
	exec(t, d, "INSERT INTO events(ts, agent, kind, payload) VALUES(4, 'a8', 'mark_task_done', '{\"done\": true}')")
	exec(t, d, "INSERT INTO events(ts, agent, kind) VALUES(5, 'a8', 'login_expired')")
	if err := n.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	want := []string{"for_you.notice task:2 Done · handline / ui: t2"}
	if got := noticesTold(t, l, 0); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("told %q", got)
	}
	if err := n.Scan(d, l.Append); err != nil || len(noticesTold(t, l, 0)) != 1 {
		t.Fatalf("a second look repeated: %v", noticesTold(t, l, 0))
	}
}

func TestARestartResumesFromTheCursorNothingRepeatedNothingLostWhileDown(t *testing.T) {
	d, l, watch := doneWorld(t)
	first := watch()
	if err := first.Scan(d, l.Append); err != nil { // primes the cursor
		t.Fatal(err)
	}
	doneTask(t, d, 1, `{"task_id": 1}`)
	if err := first.Scan(d, l.Append); err != nil || len(noticesTold(t, l, 0)) != 1 {
		t.Fatalf("%v %q", err, noticesTold(t, l, 0))
	}
	doneTask(t, d, 2, `{"task_id": 2}`) // while the daemon is down
	second := watch()
	if err := second.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	if err := second.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	want := []string{"for_you.notice task:1 Done · handline / ui: t1", "for_you.notice task:2 Done · handline / ui: t2"}
	if got := noticesTold(t, l, 0); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("told %q", got)
	}
}

func TestAFailedEmitDoesNotRepeatTheRowsBeforeIt(t *testing.T) {
	d, l, watch := doneWorld(t)
	n := watch()
	if err := n.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		doneTask(t, d, i, fmt.Sprintf(`{"task_id": %d}`, i))
	}
	calls := 0
	failing := func(e stream.Entry) (*stream.Event, error) {
		calls++
		if calls == 2 {
			return nil, sql.ErrConnDone
		}
		return l.Append(e)
	}
	if err := n.Scan(d, failing); err == nil {
		t.Fatal("the failure was swallowed")
	}
	if err := n.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	want := []string{"for_you.notice task:1 Done · handline / ui: t1", "for_you.notice task:2 Done · handline / ui: t2",
		"for_you.notice task:3 Done · handline / ui: t3"}
	if got := noticesTold(t, l, 0); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("told %q", got)
	}
}
