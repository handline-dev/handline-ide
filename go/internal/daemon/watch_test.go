package daemon

import (
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/watcher"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/procload"
)

// watchedTypes are the event types the test counts and how many of each its changes make: a task, an agent view, a task-done event (the
// founder's done notice and a line of the chat), a request (a line too) and a proposal file.
var watchedTypes = map[string]int{"task.changed": 1, "agent.changed": 1, "for_you.notice": 1, "chat.line": 2, "proposal.raised": 1}

// watchedRows is how many rows of each type the daemon's stream holds once the watch has had its first look and the changes are made.
func watchedRows(t *testing.T, watch bool) map[string]int {
	t.Helper()
	dir, err := os.MkdirTemp("", "hl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	// bob is hired before the daemon starts: a newly listed agent is an agent.changed of its own, which the watch's first look absorbs.
	teamtest.Seed(t, dir, "bob")
	bob := teamtest.Key(t, dir, "bob")
	d, err := Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"), Auth: fakeAuth{}, Watch: watch})
	if err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skipf("this environment will not bind a socket: %v", err)
		}
		t.Fatal(err)
	}
	defer d.Close()
	if watch { // the last detector's first look sets its cursors
		waitTrue(t, "the watch never had its first look", 20*time.Second, func() bool {
			var n int
			err := d.db.QueryRow("SELECT COUNT(*) FROM cursors WHERE name = 'stream:line_rows'").Scan(&n)
			return err == nil && n > 0
		})
	} else {
		time.Sleep(3 * watcher.Every)
	}
	// One change, so one commit: the agents topic reads the board too, and a scan between separate writes would see half of it.
	tx, err := d.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []storetest.Stmt{
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', ?, ?, 1)", bob, actor.OwnerKey),
		storetest.Q(`INSERT INTO agent_view(agent, view, updated) VALUES(?, '{"name":"bob","state":"idle"}', 0)`, bob),
		storetest.Q(`INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'mark_task_done', '{"task_id": 1}')`, bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 5, ?, ?, 'hi', 'queued', 'say')", actor.OwnerKey, bob),
	} {
		if _, err := tx.Exec(string(q.Text), q.Args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// a proposal file: the store is files, so no database commit tells of it
	os.MkdirAll(filepath.Join(dir, "proposals"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "proposals", "0000000a.yaml"),
		[]byte("id: \"0000000a\"\nkind: retire\nagent: old\nrequested_by: boss\nwhy: idle\ncreated: 5\nstate: proposed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	count := func() map[string]int {
		out := map[string]int{}
		for typ := range watchedTypes {
			var n int
			if err := d.db.QueryRow("SELECT COUNT(*) FROM stream_log WHERE type = ?", typ).Scan(&n); err != nil && err != sql.ErrNoRows {
				t.Fatal(err)
			}
			out[typ] = n
		}
		return out
	}
	if watch { // a loaded machine takes longer than a few ticks to write them; a second row would come in the ticks after
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			n := count()
			if !slices.Contains(slices.Collect(maps.Values(n)), 0) {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("the watch did not tell every change: %v", n)
			}
		}
	}
	time.Sleep(4 * watcher.Every)
	return count()
}

func TestTheWatcherIsOffUnlessAskedForAndThenOneChangeIsOneRow(t *testing.T) {
	t.Parallel()
	for typ, n := range watchedRows(t, false) {
		if n != 0 {
			t.Errorf("the watcher was off and wrote %d %s rows", n, typ)
		}
	}
	for typ, n := range watchedRows(t, true) {
		if n != watchedTypes[typ] {
			t.Errorf("one change wrote %d %s rows, want %d", n, typ, watchedTypes[typ])
		}
	}
}

// A tracker the caller made is the one the daemon samples and serves, with the database and the panes set on it.
func TestTheDaemonRunsTheLoadTrackerItIsGiven(t *testing.T) {
	t.Parallel()
	dir, err := os.MkdirTemp("", "hl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	tr := &procload.Tracker{Home: dir}
	d, err := Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"), Auth: fakeAuth{}, Watch: true, Load: tr})
	if err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skipf("this environment will not bind a socket: %v", err)
		}
		t.Fatal(err)
	}
	defer d.Close()
	if d.load != tr || tr.DB == nil || tr.Panes == nil {
		t.Fatalf("daemon's tracker %p, given %p, db %v", d.load, tr, tr.DB != nil)
	}
}
