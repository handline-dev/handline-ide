package watcher

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// noticesTold is each for_you event after the first n as "<type> <notice id or withdraw>".
func noticesTold(t *testing.T, l *stream.Log, n int) []string {
	t.Helper()
	got, err := l.Since(0, []string{"for_you"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range got[n:] {
		var data map[string]any
		if err := json.Unmarshal(e.Data, &data); err != nil {
			t.Fatal(err)
		}
		switch {
		case data["notice"] != nil:
			nt := data["notice"].(map[string]any)
			out = append(out, fmt.Sprintf("%s %s %s / %s", e.Type, nt["id"], nt["title"], nt["body"]))
		case data["withdraw"] != nil:
			out = append(out, fmt.Sprintf("%s withdraw %s", e.Type, data["withdraw"]))
		default:
			out = append(out, e.Type)
		}
	}
	return out
}

// An item that opens carries its notice; a newer ask on the same task carries the same id (it takes the old one's place); an item that
// closes withdraws its id only once no open item holds it.
func TestForYouNoticeOpensReplacesAndWithdrawsByID(t *testing.T) {
	d, l := rig(t)
	w := &ForYou{Reads: &reads.Env{DB: d, Home: t.TempDir()}}
	exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'harbor', '', 0)")
	exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(67, 1, 'build-2', 'p1', 0)")
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(5, 'Feedback endpoint', 'a67', 'a67', 1, 'a67')")
	scan := func() {
		t.Helper()
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(5, 1, 'p1', 'A or B?', 'a67', 1)")
	scan()
	exec(t, d, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 5, 'a67', '@human and C?', 1)")
	exec(t, d, "INSERT INTO requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', 1, 'a67', 'p1', '@human and C?', 'queued', 7, 1)")
	scan()
	exec(t, d, "UPDATE requests SET state = 'landed' WHERE id = 70")
	scan()
	exec(t, d, "DELETE FROM task_turns WHERE task_id = 5")
	scan()
	want := []string{
		"for_you.opened task:5 Decide · harbor / build-2: Feedback endpoint",
		"for_you.opened task:5 Decide · harbor / build-2: Feedback endpoint",
		"for_you.closed",
		"for_you.closed withdraw task:5",
	}
	if got := noticesTold(t, l, 0); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("told:\n%q\nwant\n%q", got, want)
	}
}

// A done task the founder asked for, or a story, is a silent for_you.notice for them; a sub-task's done and an agent's own task are not.
func TestADoneTaskTheFounderAskedForIsASilentNotice(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	n := &Notifications{Reads: &reads.Env{DB: d, Home: home}}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	if err := n.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'handline', '', 0)")
	exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(8, 1, 'ui', 'p1', 0)")
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'asked', 'a8', 'p1', 1), (2, 'story', 'a8', 'a8', 1), "+
		"(3, 'part', 'a8', 'p1', 1), (4, 'own', 'a8', 'a8', 1)")
	exec(t, d, "UPDATE tasks SET parent_task = 2 WHERE id = 3")
	for i := 1; i <= 4; i++ {
		exec(t, d, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'a8', 'mark_task_done', ?)", i, fmt.Sprintf(`{"task_id": %d}`, i))
	}
	if err := n.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	want := []string{"for_you.notice task:1 Done · handline / ui: asked", "for_you.notice task:2 Done · handline / ui: story"}
	if got := noticesTold(t, l, 0); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("told %q", got)
	}
	got, _ := l.Since(0, []string{"for_you"}, "", 100)
	var data map[string]any
	if err := json.Unmarshal(got[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["notice"].(map[string]any)["silent"] != true || *got[0].Agent != "p1" {
		t.Errorf("silent and the founder's: %s", got[0].Data)
	}
}

// A Ready the founder OKs closes as its task is done: the Done notice took its id, and the close withdraws nothing.
func TestTheCloseOfADoneTasksItemLeavesItsDoneNotice(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	env := &reads.Env{DB: d, Home: home}
	w, n := &ForYou{Reads: env}, &Notifications{Reads: env}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	scan := func() {
		t.Helper()
		if err := n.Scan(d, emit); err != nil {
			t.Fatal(err)
		}
		if err := w.Scan(d, emit); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'handline', '', 0)")
	exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(8, 1, 'ui', 'p1', 0)")
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'One board', 'a8', 'p1', 1, 'p1')")
	exec(t, d, "INSERT INTO task_tags(task_id, tag) VALUES(1, 'review')")
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', '', 'a8', 1)")
	scan()
	exec(t, d, "UPDATE tasks SET done_evidence = 'ok', done_at = 2 WHERE id = 1")
	exec(t, d, "INSERT INTO events(ts, agent, kind, payload) VALUES(2, 'a8', 'mark_task_done', '{\"task_id\": 1}')")
	scan()
	want := []string{"for_you.opened task:1 Review · handline / ui: One board", "for_you.notice task:1 Done · handline / ui: One board", "for_you.closed"}
	if got := noticesTold(t, l, 0); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("told %q", got)
	}
}
