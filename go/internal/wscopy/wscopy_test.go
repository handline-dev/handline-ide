package wscopy

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// remote is a machine that records what it is asked and makes its folders under /copies.
type remote struct {
	mu      sync.Mutex
	ops     []string
	cloneRC error
}

func (r *remote) Name() string { return "Mac mini" }
func (r *remote) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch op {
	case "make":
		name, _ := p["name"].(string)
		r.ops = append(r.ops, "make "+name)
		return map[string]any{"top": "/copies/" + name, "made": true}, nil
	case "clone":
		r.ops = append(r.ops, "clone "+p["url"].(string)+" "+p["path"].(string))
		return map[string]any{}, r.cloneRC
	}
	r.ops = append(r.ops, op)
	return map[string]any{}, nil
}
func (r *remote) log() string { r.mu.Lock(); defer r.mu.Unlock(); return strings.Join(r.ops, "; ") }

func rig(t *testing.T, origins string) (*Copier, *remote, func(time.Duration)) {
	t.Helper()
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	storetest.Exec(t, d, "INSERT INTO workspaces(id, name, folder, added_folders, created_at, machine, origins) VALUES(1, 'shop', '/w/shop', '[\"/w/lib\"]', 1, 'm0', ?)", origins)
	for _, q := range []sqltext.SQL{
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'r1')",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)",
	} {
		storetest.Exec(t, d, q)
	}
	rem := &remote{}
	now := time.Unix(1000, 0)
	c := &Copier{DB: d, Self: "m0", Name: func(n string) string { return map[string]string{"m0": "Mac", "r1": "Mac mini"}[n] }, Now: func() time.Time { return now },
		Machine: func(string) (projectdir.Remote, error) { return rem, nil }}
	return c, rem, func(by time.Duration) { now = now.Add(by) }
}

// settle waits for the copy goroutines to end.
func settle(t *testing.T, c *Copier) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		busy := false
		for _, tr := range c.tries {
			busy = busy || tr.running
		}
		c.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("a copy never ended")
}

const both = `{"/w/shop":"https://example.com/o/shop.git","/w/lib":"https://example.com/o/lib.git"}`

func TestCopyNotifiesAfterSuccessOnly(t *testing.T) {
	c, rem, _ := rig(t, both)
	called := make(chan bool, 2)
	c.Copied = func(workspace int64, node string) {
		c.mu.Lock()
		running := c.tries[want{Workspace: workspace, Node: node}].running
		c.mu.Unlock()
		called <- !running && workspace == 1 && node == "r1" && c.Holds(workspace, node)
	}
	rem.cloneRC = errors.New("failed")
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, c)
	select {
	case <-called:
		t.Fatal("notified on failure")
	default:
	}
	rem.cloneRC = nil
	c.Link = func(string) any { return "new link" }
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	select {
	case held := <-called:
		if !held {
			t.Fatal("notification before copy was held")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no notification")
	}
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-called:
		t.Fatal("notified twice")
	default:
	}
}

// An open task placed on a machine without the workspace has each folder cloned there, one folder of its own name per machine, and the
// machine then holds it; the workspace's own machine always does.
func TestAnOpenTasksMachineGetsACopyOfEachFolder(t *testing.T) {
	c, rem, _ := rig(t, both)
	if !c.Holds(1, "m0") || c.Holds(1, "r1") {
		t.Fatal("only the workspace's own machine holds it before the copy")
	}
	if got := c.Wait(1, "r1"); got != "copying shop to Mac mini" {
		t.Fatalf("wait: %q", got)
	}
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, c)
	if !c.Holds(1, "r1") || c.Wait(1, "r1") != "" {
		t.Fatalf("not copied: %s", rem.log())
	}
	folders, ok, err := team.CopyFolders(c.DB, 1, "r1")
	if err != nil || !ok || folders["/w/shop"] != "/copies/shop-r1" || folders["/w/lib"] != "/copies/lib-r1" {
		t.Fatalf("%v %v %v", folders, ok, err)
	}
	if got := rem.log(); !strings.Contains(got, "clone https://example.com/o/shop.git /copies/shop-r1") {
		t.Fatalf("ops: %s", got)
	}
	before := rem.log()
	if err := c.Sweep(); err != nil || rem.log() != before {
		t.Fatalf("a held machine is cloned to again: %s", rem.log())
	}
}

// A folder with no remote cannot be copied, so nothing is cloned and the wait says so; a failed clone is kept as the wait and tried again
// after a growing wait or when its machine reconnects, then keeps what it had cloned.
func TestACopyWithNoRemoteWaitsAndAFailedCloneIsRetriedLater(t *testing.T) {
	c, rem, _ := rig(t, `{"/w/shop":"https://example.com/o/shop.git"}`)
	if err := c.Sweep(); err != nil || rem.log() != "" {
		t.Fatalf("cloned a workspace with a folder that has no remote: %s", rem.log())
	}
	if got := c.Wait(1, "r1"); got != "shop has no remote to copy to Mac mini" {
		t.Fatalf("wait: %q", got)
	}

	var later func(time.Duration)
	c, rem, later = rig(t, both)
	rem.cloneRC = errors.New("repository not found")
	_ = c.Sweep()
	settle(t, c)
	if got := c.Wait(1, "r1"); got != "shop could not be copied to Mac mini: repository not found" {
		t.Fatalf("wait: %q", got)
	}
	failed := rem.log()
	_ = c.Sweep()
	settle(t, c)
	if rem.log() != failed {
		t.Fatalf("tried again at once: %s", rem.log())
	}
	later(time.Minute)
	_ = c.Sweep()
	settle(t, c)
	if rem.log() == failed {
		t.Fatal("did not retry after a minute")
	}
	failed = rem.log()
	later(time.Minute)
	_ = c.Sweep()
	settle(t, c)
	if rem.log() != failed {
		t.Fatal("retried before the growing wait elapsed")
	}
	later(time.Minute)
	_ = c.Sweep()
	settle(t, c)
	if rem.log() == failed {
		t.Fatal("did not retry after the growing wait")
	}
	failed = rem.log()
	rem.cloneRC = nil
	link := new(int)
	c.Link = func(string) any { return link }
	_ = c.Sweep() // a link seen for the first time since the failure
	settle(t, c)
	if rem.log() == failed {
		t.Fatal("a new link did not retry")
	}
	settle(t, c)
	if !c.Holds(1, "r1") {
		t.Fatalf("not copied after the retry: %s", rem.log())
	}
}

// An agent's project is the workspace's own folder on the workspace's machine or on none, the waiting copy before the copy is made, and
// the copy's folder after it.
func TestAnAgentsFolderFollowsTheMachineItRunsOn(t *testing.T) {
	c, _, _ := rig(t, both)
	of := func(node string) (string, bool) {
		t.Helper()
		folder, wait, err := team.CopyRepoOf(c.DB, "a1", node, "m0", "/w/shop")
		if err != nil {
			t.Fatal(err)
		}
		return folder, wait
	}
	if folder, wait := of("r1"); folder != "/w/shop" || !wait {
		t.Fatalf("before the copy: %q %v", folder, wait)
	}
	_ = c.Sweep()
	settle(t, c)
	if folder, wait := of("r1"); folder != "/copies/shop-r1" || wait {
		t.Fatalf("on the copy: %q %v", folder, wait)
	}
	if folder, wait := of("m0"); folder != "/w/shop" || wait {
		t.Fatalf("on the workspace's own machine: %q %v", folder, wait)
	}
	if folder, wait := of(""); folder != "/w/shop" || wait {
		t.Fatalf("no machine: %q %v", folder, wait)
	}
}

// A machine no task is placed on and no person picked is copied to when an agent asks for it (its handed-off branch waits there), and the
// agent is the one told when the copy is made, once.
func TestAnAskedCopyIsMadeAndItsAgentIsToldOnce(t *testing.T) {
	c, _, _ := rig(t, both)
	c.Ask(1, "r2", "a1")
	c.Ask(1, "r2", "a1")
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, c)
	if !c.Holds(1, "r2") {
		t.Fatal("the machine an agent asked a copy for does not hold it")
	}
	if got := c.Askers(1, "r2"); len(got) != 1 || got[0] != "a1" {
		t.Fatalf("askers %v", got)
	}
	if got := c.Askers(1, "r2"); len(got) != 0 {
		t.Fatalf("the agent is told twice: %v", got)
	}
}
