package daemon

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/devices"
)

// A shared runner mirrors the board's copy and restores it to a board a second or two behind, which node.status shows; an unshared
// runner is refused and keeps no copy.
func TestTheOwnersRunnerKeepsACopyOfTheBoardAndAnotherPersonsNone(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth, cfg.BoardCopy = fakeAuth{key: "k", agent: "a"}, true
	master, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(master.Close)
	start := func(home string, m joined.Master) *runner.Runner { return startRunner(t, master, home, m) }
	home, node, m := joinRunner(t, master)
	shareDevice(t, master, node)
	owners := start(home, m)
	linkedRunner(t, master, node)

	// Several MB, so the snapshot is more than one frame of the link (rpc.MaxLineBytes): it has to go in pieces.
	for i := 0; i < 2000; i++ {
		if _, err := master.db.Exec("INSERT INTO meta(name, value, updated) VALUES(?, randomblob(3000), 0)", fmt.Sprintf("copied-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	var want int
	master.db.QueryRow("SELECT COUNT(*) FROM meta").Scan(&want)
	restored := func() int {
		if err := owners.Pull(); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(t.TempDir(), "board.sqlite")
		if boardcopy.Restore(boardcopy.Dir(home), dest) != nil {
			return -1
		}
		b, err := sql.Open("sqlite", dest)
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		n := -1
		b.QueryRow("SELECT COUNT(*) FROM meta").Scan(&n)
		return n
	}
	began := time.Now()
	for n := restored(); n != want; n = restored() {
		if time.Since(began) > hangWait {
			t.Fatalf("the runner's copy restores %d meta rows, the master has %d", n, want)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Logf("the copy caught up in %s", time.Since(began).Round(100*time.Millisecond))
	var got map[string]any
	var ok bool
	if err := owners.Pull(); err != nil { // the pull that finds it holds everything is what says it is current
		t.Fatal(err)
	}
	got, ok = master.nodes.CopyOf(node).(map[string]any)
	if !ok || got["behind_s"].(int64) > 2 {
		t.Fatalf("node.status copy: %v", master.nodes.CopyOf(node))
	}
	// A build that cannot open the board is refused before the master steps down.
	master.nodes.Hear(node, runner.Beat{Version: "old"}, time.Now())
	if _, _, _, _, err := master.canHandOver(node); err == nil || !strings.Contains(err.Error(), "update it first") {
		t.Fatalf("make main on an older build: %v", err)
	}

	if _, err := master.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kimHome, kimNode, km := joinPerson(t, master, "p2")
	os.MkdirAll(boardcopy.Dir(kimHome), 0o700) // as if it had held one
	kims := start(kimHome, km)
	waitLinked(t, master, kimNode) // on Off it takes no work: only its link counts
	// The master sees the runner's hello before the runner holds its end of the link, and a pull with no link takes nothing: pull
	// until one is refused.
	for end := time.Now().Add(hangWait); ; time.Sleep(50 * time.Millisecond) {
		if err := kims.Pull(); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(boardcopy.Dir(kimHome))
		if os.IsNotExist(err) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("Kim's runner keeps a copy: %v", err)
		}
	}
	if c := master.nodes.CopyOf(kimNode); c != nil {
		t.Fatalf("node.status shows a copy on Kim's runner: %v", c)
	}
}

// A machine that stops being shared drops its copy at its next pull and keeps none; shared again, it pulls one again.
func TestARunnerDropsItsCopyWhenItStopsBeingSharedAndPullsAgainWhenShared(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth, cfg.BoardCopy = fakeAuth{key: "k", agent: "a"}, true
	master, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(master.Close)
	home, node, m := joinRunner(t, master)
	shareDevice(t, master, node)
	tm := agenthost.Tmux(home).(runner.Terminals)
	run, err := runner.Start(runner.Config{Home: home, Socket: paths.SocketFile(home), Sha: master.nodes.Version, Master: m, Term: tm, Log: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(run.Close)
	linkedRunner(t, master, node)
	holds := func() bool {
		if err := run.Pull(); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(boardcopy.Dir(home))
		return err == nil
	}
	for end := time.Now().Add(hangWait); !holds(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the runner never held a copy")
		}
	}
	if _, err := master.db.Exec("UPDATE nodes SET share = 'off' WHERE id = ?", node); err != nil {
		t.Fatal(err)
	}
	if holds() {
		t.Fatal("unshared, the runner still holds its copy")
	}
	if holds() {
		t.Fatal("unshared, the runner pulled one again")
	}
	shareDevice(t, master, node)
	for end := time.Now().Add(hangWait); !holds(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("shared again, the runner never pulled a copy")
		}
	}
}

// A runner on cellular data pulls nothing until its limit is turned off, which the next heartbeat's answer tells it.
func TestARunnerOnCellularDataPullsOnlyWithItsLimitOff(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth, cfg.BoardCopy = fakeAuth{key: "k", agent: "a"}, true
	master, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(master.Close)
	home, node, m := joinRunner(t, master)
	tm := agenthost.Tmux(home).(runner.Terminals)
	run, err := runner.Start(runner.Config{Home: home, Socket: paths.SocketFile(home), Sha: master.nodes.Version, Master: m, Term: tm, Log: t.Logf,
		Metered: func() string { return runner.MarkCellular }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(run.Close)
	linkedRunner(t, master, node)
	shareDevice(t, master, node)
	holds := func() bool {
		if err := run.SendBeat(); err != nil {
			t.Fatal(err)
		}
		if err := run.Pull(); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(boardcopy.Dir(home))
		return err == nil
	}
	if holds() {
		t.Fatal("on cellular data with the limit on, the runner holds a copy")
	}
	if _, err := master.db.Exec("UPDATE nodes SET cellular_limit = 0 WHERE id = ?", node); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(hangWait); !holds(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("with the limit off, the runner never pulled a copy")
		}
	}
}

// startRunner starts a runner on home that joined master as m.
func startRunner(t *testing.T, master *Daemon, home string, m joined.Master) *runner.Runner {
	t.Helper()
	tm := agenthost.Tmux(home).(runner.Terminals)
	r, err := runner.Start(runner.Config{Home: home, Socket: paths.SocketFile(home), Sha: master.nodes.Version, Master: m, Term: tm, Log: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

// joinPerson makes a home of a machine that joins master as person's own (a code paired for person).
func joinPerson(t *testing.T, master *Daemon, person string) (home, node string, m joined.Master) {
	t.Helper()
	home, err := os.MkdirTemp("", "hlr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	node, _ = joined.NodeID(home, nil)
	code, _, door, _, _ := master.dev.PairOn(time.Minute, "", person)
	m, err = hlclient.Join(home, devices.WebLink(door, code), "kim-box", "server", node, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = joined.Forget(home) })
	return home, node, m
}

// waitLinked waits until node's runner is linked to master.
func waitLinked(t *testing.T, master *Daemon, node string) {
	t.Helper()
	for end := time.Now().Add(hangWait); ; time.Sleep(50 * time.Millisecond) {
		if rn, _ := master.nodes.Runner(node); rn != nil {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the runner of %s never linked", node)
		}
	}
}

// shareDevice shares node with the team, approved, as its own person's press does for an owner.
func shareDevice(t *testing.T, master *Daemon, node string) {
	t.Helper()
	if _, err := master.db.Exec("UPDATE nodes SET share = 'team' WHERE id = ?", node); err != nil {
		t.Fatal(err)
	}
	person, err := master.nodes.PersonOfNode(node)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owners.KeepShare(protected.New(master.cfg.Home), node, owners.ShareRecord{Person: person, State: owners.ShareApproved, By: "p1", At: 1}); err != nil {
		t.Fatal(err)
	}
}
