package daemon

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// The master puts back a machine's set-aside board with nobody asking: a task, a comment on it, a done and a person's message go in,
// and the next look puts nothing in twice. A machine that keeps no board is settled by its refusal.
func TestTheMasterPutsASetAsideBoardBackByItself(t *testing.T) {
	t.Parallel()
	d := startStream(t)
	file := filepath.Join(t.TempDir(), "db.set-aside-1.sqlite")
	if _, err := d.db.Exec("VACUUM INTO ?", file); err != nil {
		t.Fatal(err)
	}
	aside, err := storetest.OpenAt(t, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { aside.Close() })
	task, err := db.NewTask(aside, "made on the old master", "a3", "a2", 0, 1, "report", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddComment(aside, task, "a3", "on it"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MarkTaskDone(aside, task, "abc123"); err != nil {
		t.Fatal(err)
	}
	// a board set aside by an older daemon kept a person's say in its own table (it is in the person's store now, apart from a board's file)
	if _, err := aside.Exec("INSERT INTO board_requests(id, ts, requester, target, body, kind, chain_id, state, edge_ok, landed_at, state_at) " +
		"VALUES(1, 1, 'p1', 'a2', 'said there', 'say', '1', 'landed', 1, 1, 1)"); err != nil {
		t.Fatal(err)
	}
	call := func(_ string, sent map[string]any) (map[string]any, error) {
		var p map[string]any // as the link carries it
		b, _ := json.Marshal(sent)
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		table, _ := p["table"].(string)
		limit, _ := rpc.AsInt(p["limit"])
		var rows []asideboard.Row
		var err error
		if table == asideboard.Dones {
			since, _ := rpc.AsInt(p["since"])
			after, _ := rpc.AsInt(p["after"])
			rows, err = asideboard.DonesSince(aside, since, after, int(limit))
		} else {
			before, _ := rpc.AsInt(p["before"])
			rows, err = asideboard.Read(aside, nil, table, before, int(limit))
		}
		return map[string]any{"board": filepath.Base(file), "rows": rows}, err
	}
	count := func(q sqltext.SQL) (n int) {
		if err := d.db.QueryRow(string(q)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if !d.putBackFrom("n-box", call) {
		t.Fatal("the board is not settled after its put-back")
	}
	if n := count("SELECT COUNT(*) FROM put_back WHERE board = 'n-box:db.set-aside-1.sqlite' AND new_id > 0"); n != 4 {
		t.Fatalf("%d items went back, want the task, its comment, the done and the message", n)
	}
	rows := count("SELECT (SELECT COUNT(*) FROM tasks) + (SELECT COUNT(*) FROM task_comments) + (SELECT COUNT(*) FROM requests)")
	if !d.putBackFrom("n-box", call) || count("SELECT (SELECT COUNT(*) FROM tasks) + (SELECT COUNT(*) FROM task_comments) + (SELECT COUNT(*) FROM requests)") != rows {
		t.Fatal("a second look put something back twice")
	}
	none := func(string, map[string]any) (map[string]any, error) {
		return nil, rpc.Refused("no board is set aside here", "board", "")
	}
	if !d.putBackFrom("n-other", none) {
		t.Fatal("a machine that keeps no board is not settled by its refusal")
	}
}
