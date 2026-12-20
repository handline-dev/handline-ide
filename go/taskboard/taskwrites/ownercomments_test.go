package taskwrites

import (
	"fmt"
	"path/filepath"
	"testing"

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
	for _, q := range []string{"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'worker', 'manager', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'u', 'worker', 'manager', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(3, 'v', 'worker', 'manager', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(4, 'w', 'worker', 'manager', 1)"} {
		if _, err := db.Exec(keyed(db, q)); err != nil {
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
