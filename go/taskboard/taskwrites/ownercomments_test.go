package taskwrites

import (
	"fmt"
	"github.com/handline/handline/go/taskboard/attachments"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/ownercomments"
)

// A comment the founder adds is recorded where no agent writes, an agent's is not; a deleted comment's record goes, and so do a task's
// records once it is done, thrown away or merged into another, whose own stay.
func TestAnOwnersCommentIsKeptUntilItOrItsTaskGoes(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []sqltext.SQL{"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'worker', 'manager', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'u', 'worker', 'manager', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(3, 'v', 'worker', 'manager', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(4, 'w', 'worker', 'manager', 1)"} {
		if _, err := exq(db, q); err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	as := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = db
		Register(s, home, nil, nil, nil)
		return s
	}
	add := func(who string, task int, rid string) int64 {
		t.Helper()
		got := call(t, as(who), fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.comment.add","params":{"task":%d,"text":"x","request_id":%q}}`, task, rid))
		res, _ := got[0]["result"].(map[string]any)
		if res == nil {
			t.Fatalf("%v", got[0])
		}
		return int64(res["comment"].(float64))
	}
	kept := func(task, mid int64) bool { _, ok := ownercomments.Author(home, task, mid); return ok }
	owners, agents := add("", 1, "a1"), add("worker", 1, "a2")
	if !kept(1, owners) || kept(1, agents) {
		t.Fatalf("owner's kept %v, agent's kept %v", kept(1, owners), kept(1, agents))
	}
	call(t, as(""), fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.comment.delete","params":{"task":1,"comment":%d,"request_id":"d1"}}`, owners))
	if kept(1, owners) {
		t.Fatal("a deleted comment is still kept")
	}
	again := add("", 1, "a3")
	if got := call(t, as(""), `{"jsonrpc":"2.0","id":2,"method":"task.done","params":{"task":1,"evidence":"Done","request_id":"f1"}}`); got[0]["result"] == nil {
		t.Fatalf("%v", got[0])
	}
	thrown := add("", 2, "a4")
	if got := call(t, as(""), `{"jsonrpc":"2.0","id":2,"method":"task.discard","params":{"task":2,"reason":"no","request_id":"f2"}}`); got[0]["result"] == nil {
		t.Fatalf("%v", got[0])
	}
	folded, stays := add("", 4, "a5"), add("", 3, "a6")
	if got := call(t, as(""), `{"jsonrpc":"2.0","id":2,"method":"task.merge","params":{"into":3,"tasks":[4],"request_id":"f3"}}`); got[0]["result"] == nil {
		t.Fatalf("%v", got[0])
	}
	if kept(1, again) || kept(2, thrown) || kept(4, folded) || !kept(3, stays) {
		t.Fatalf("done %v, discarded %v, merged away %v, merged into %v", kept(1, again), kept(2, thrown), kept(4, folded), kept(3, stays))
	}
}

// The founder's note on a Send back, on a pass of his turn and on a release while a turn is on is kept as his comment, as one he adds
// is; an agent's comment, and a row in his name the call did not write, are not.
func TestAnOwnersSendBackPassAndReleaseNotesAreKept(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"also allow example.com","ready":%d,`, e.review(1).Comment))); got != "" {
		t.Fatal(got)
	}
	ask := func(text string) {
		t.Helper()
		if got := errText(e.as(e.worker, "task.comment.add", fmt.Sprintf(`"task":1,"text":%q,"turn":"p1",`, text))); got != "" {
			t.Fatal(got)
		}
	}
	ask("which port?")
	var me string
	if err := e.d.QueryRow("SELECT author FROM task_comments WHERE body = 'also allow example.com'").Scan(&me); err != nil {
		t.Fatal(err)
	}
	execArgs(t, e.d, "INSERT INTO task_comments(task_id, author, body, created_at) VALUES(1, ?, 'forged', 1)", me)
	if got := errText(e.as("", "task.turn.pop", `"task":1,"outcome":"pass","note":"443 only",`)); got != "" {
		t.Fatal(got)
	}
	ask("and the proxy?")
	if got := errText(e.as("", "task.release", `"task":1,"reason":"no proxy",`)); got != "" {
		t.Fatal(got)
	}
	rows, err := e.d.Query("SELECT id, body FROM task_comments WHERE task_id = 1 ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var mid int64
		var body string
		if err := rows.Scan(&mid, &body); err != nil {
			t.Fatal(err)
		}
		if _, ok := ownercomments.Author(e.home, 1, mid); ok {
			got = append(got, body)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"also allow example.com", "443 only", "no proxy"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("kept %q, want %q", got, want)
	}
}

func TestASendBackKeepsThePicturesSentWithItsNoteOnTheComment(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	ready := e.review(1).Comment
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"round it","images":["nope"],"ready":%d,`, ready))); got == "" {
		t.Fatal("an id that is no upload was taken")
	}
	id := putImage(t, e.d, attachments.New(e.home))
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"round it","images":[%q],"ready":%d,`, id, ready))); got != "" {
		t.Fatal(got)
	}
	var body string
	if err := e.d.QueryRow("SELECT body FROM task_comments WHERE body LIKE 'round it%'").Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "![](attachment:"+id+")") {
		t.Fatal(body)
	}
}
