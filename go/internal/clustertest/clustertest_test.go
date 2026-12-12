package clustertest

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"

	_ "modernc.org/sqlite"
)

func TestMain(m *testing.M) {
	code := m.Run()
	Remove()
	os.Exit(code)
}

// A master and a runner start joined: the master lists the runner On under the master's founder; a runner killed and started
// again on its home is listed again, its board set aside once; and nothing is left running when the test ends.
func TestAMasterAndARunnerStartJoined(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	r := c.Runners[0]
	node := joined.NodeIDOf(r.Home)
	got, err := c.Master.Call("node.status", nil)
	if err != nil {
		t.Fatal(err)
	}
	nodes := got["nodes"].([]any)
	var row map[string]any
	for _, v := range nodes {
		if r := v.(map[string]any); r["id"] == node {
			row = r
		}
	}
	if len(nodes) != 2 || row["on"] != true || row["person"] == nil {
		t.Fatalf("listed: %v", nodes)
	}
	if _, err := os.Stat(protected.RootUnder(filepath.Join(filepath.Dir(r.Home), "user"), r.Home)); err != nil {
		t.Fatalf("the runner's protected store is not under the cluster's root: %v", err)
	}
	if err := r.Kill(); err != nil || r.Running() {
		t.Fatalf("kill: %v", err)
	}
	if err := r.Restart(); err != nil || !c.Master.Lists(node) {
		t.Fatalf("restart: %v", err)
	}
	if aside, _ := filepath.Glob(filepath.Join(r.Home, "db.set-aside-*.sqlite")); len(aside) != 1 {
		t.Fatalf("set aside: %v", aside)
	}
}

// Two runners both join (slice 18 needs two).
func TestTwoRunnersBothJoin(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{Runners: 2})
	for _, r := range c.Runners {
		if !c.Master.Lists(joined.NodeIDOf(r.Home)) {
			t.Fatalf("%s is not listed", r.Name)
		}
	}
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	for _, n := range c.Nodes() {
		if n.Running() {
			t.Fatalf("%s still runs after Stop", n.Name)
		}
	}
}

// A joined runner runs in runner mode: no board, linked to the master; its own socket answers hello but forwards only its agents' calls.
func TestARunnerRunsLinkedToTheMasterAndForwardsOnlyItsAgents(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	r := c.Runners[0]
	for end := time.Now().Add(cluster.JoinWait); ; time.Sleep(100 * time.Millisecond) {
		b, _ := os.ReadFile(r.Log())
		if strings.Contains(string(b), "runner mode") && strings.Contains(string(b), "linked to the master") {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the runner did not link: %s", b)
		}
	}
	if _, err := os.Stat(filepath.Join(r.Home, "db.sqlite")); err == nil {
		t.Fatal("the runner opened a board")
	}
	if _, err := r.Call("node.status", nil); err == nil || !strings.Contains(err.Error(), "runner") {
		t.Fatalf("the runner's founder call: %v", err)
	}
}

// A cluster's master streams the board's changes though it runs no agent side: a runner's heartbeat is a nodes.changed.
func TestAClusterMasterStreamsARunnersHeartbeat(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	var since int64
	if err := q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM stream_log").Scan(&since); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(MoveWait); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		var n int
		if err := q.QueryRow("SELECT COUNT(*) FROM stream_log WHERE id > ? AND type = 'nodes.changed'", since).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
	}
	t.Fatal("no nodes.changed after a heartbeat")
}

// A runner whose device the master revokes stops: it says so once, marks its home removed, and dials the master no more.
func TestARevokedRunnerStopsDialling(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	r := c.Runners[0]
	waitFor(t, "link", func() bool { return logSays(r, "runner: linked to the master") })
	m, ok := r.Joined()
	if !ok {
		t.Fatal("the runner joined no master")
	}
	if _, err := c.Master.Call("device.revoke", map[string]any{"device": m.Device, "request_id": "revoke-runner"}); err != nil {
		t.Fatal(err)
	}
	store := &protected.Store{Root: protected.RootUnder(r.UserHome(), r.Home)}
	waitFor(t, "removed mark", func() bool { _, ok := store.Get("master", "removed"); return ok })
	from := logSize(r)
	time.Sleep(4 * time.Second) // past its first two waits to dial again, 1 s and 2 s
	b, _ := os.ReadFile(r.Log())
	if after := string(b[from:]); strings.Contains(after, "link to the master") {
		t.Fatalf("it dials on: %s", after)
	}
	if n := strings.Count(string(b), "no longer knows this machine's device"); n != 1 {
		t.Fatalf("said %d times that its device is gone", n)
	}
}
