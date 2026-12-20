package wsmove

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// offline is the rig with shop on the MacBook Air, offline, whose remote it last said; reclaimed is what the move took back from it.
func offline(t *testing.T) (r *rigged, reclaimed *[]string) {
	r = rig(t)
	storetest.Exec(t, r.m.DB, `UPDATE workspaces SET machine = 'r1', added_folders = '["/w/notes"]',
		origins = '{"/w/shop":"git@example.com:o/shop.git"}'`)
	r.m.State = func(string) nodes.State {
		return nodes.State{Since: time.Now().Add(-2 * nodes.OfflineAfter), Why: nodes.DownOffline}
	}
	r.m.Pushed = func(_ string, task int64) (string, string, error) {
		if task == 7 {
			return "air-work", "0123456789abcdef", nil
		}
		return "", "", nil
	}
	r.sessions["a1"].busy = 1 << 30 // a turn that never ends: there, none can
	var got []string
	r.m.Reclaim = func(node, why string, agents []string, pushed func(task int64) string) error {
		got = append(got, node+": "+why+": "+strings.Join(agents, ","), pushed(7), pushed(8))
		return nil
	}
	return r, &got
}

func TestAMoveOffAnOfflineMachineWaitsOnNoTurnClonesTheRemoteTakesTheSessionsBackAndSetsTheMachine(t *testing.T) {
	r, reclaimed := offline(t)
	said, err := r.m.Move("shop", "m0")
	if err != nil {
		t.Fatal(err)
	}
	if r.machineOf(t) != "m0" || strings.Join(r.mini.clones, ";") != "git@example.com:o/shop.git /w/shop" {
		t.Fatalf("machine %s clones %v", r.machineOf(t), r.mini.clones)
	}
	if strings.Join(*reclaimed, ";") != "r1: shop moved to Mac mini while it was offline: a1,a2;"+
		"The last commit pushed is 012345678 on air-work; the work goes on from it.;None of its work was pushed from MacBook Air." {
		t.Fatalf("reclaimed %v", *reclaimed)
	}
	if strings.Join(r.events, ",") != "hold,forget a1,forget a2,unhold" {
		t.Fatalf("a session there was waited on or closed: %v", r.events)
	}
	if !strings.Contains(said, "Work not pushed from MacBook Air stays there.") || !strings.Contains(said, "/w/notes has no remote, so it stays on MacBook Air.") {
		t.Fatalf("said %q", said)
	}
	if names, _ := db.MetaNames(r.m.DB, movedPrefix); len(names) != 0 || r.air.did("remove") {
		t.Fatalf("the folder on the offline machine is to be removed: %v", names)
	}
}

func TestAMoveOffAnOfflineMachineWithNoRemoteIsRefused(t *testing.T) {
	r, reclaimed := offline(t)
	storetest.Exec(t, r.m.DB, "UPDATE workspaces SET origins = '{}'")
	_, err := r.m.Move("shop", "m0")
	if err == nil || !strings.Contains(err.Error(), "shop has no remote: its only copy is on MacBook Air.") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "r1" || len(*reclaimed) != 0 || len(r.events) != 0 || len(r.mini.ops) != 0 {
		t.Fatalf("a refused move did something: %v %v %v", *reclaimed, r.events, r.mini.ops)
	}
}

func TestAFailedCloneLeavesTheProjectOnTheOfflineMachine(t *testing.T) {
	r, reclaimed := offline(t)
	r.mini.fail = "clone"
	_, err := r.m.Move("shop", "m0")
	if err == nil || !strings.Contains(err.Error(), "The clone on Mac mini failed, so shop stays on MacBook Air: no room left on the disk") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "r1" || len(*reclaimed) != 0 || len(r.held) != 0 {
		t.Fatalf("machine %s reclaimed %v", r.machineOf(t), *reclaimed)
	}
}

func TestAMachineOfflineUnderAMinuteIsNotMovedOffYet(t *testing.T) {
	r, reclaimed := offline(t)
	r.m.State = func(string) nodes.State { return nodes.State{Since: time.Now(), Why: nodes.DownNotHeard} }
	_, err := r.m.Move("shop", "m0")
	if err == nil || !strings.Contains(err.Error(), "MacBook Air went offline under a minute ago") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "r1" || len(*reclaimed) != 0 || len(r.mini.ops) != 0 {
		t.Fatal("a move went on")
	}
}

// The pushed sentence reads a blobless clone of each folder's remote, served here by git daemon, and the clones are gone once done: the
// task's commit on a pushed branch is named; a remote that cannot be read says so, and another folder's remote still answers.
func TestThePushedSentenceReadsAClonedRemoteAndRemovesTheClone(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		r := gitrun.Run(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if r.RC != 0 {
			t.Fatalf("git %v: %s", args, r.Stderr)
		}
		return strings.TrimSpace(r.Stdout)
	}
	served := filepath.Join(root, "served")
	git(root, "init", "-q", "--bare", "-b", "main", filepath.Join(served, "shop.git"))
	src := filepath.Join(root, "src")
	git(root, "clone", "-q", filepath.Join(served, "shop.git"), src)
	git(src, "commit", "-q", "--allow-empty", "-m", "first")
	git(src, "push", "-q", "origin", "HEAD:main")
	git(src, "checkout", "-q", "-b", "air-work")
	git(src, "commit", "-q", "--allow-empty", "-m", "part")
	git(src, "push", "-q", "origin", "air-work")
	head := git(src, "rev-parse", "HEAD")
	board, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { board.Close() })
	at, _ := strconv.ParseInt(git(src, "log", "-1", "--format=%at"), 10, 64)
	part := []gitrun.AuthoredCommit{{SHA: head, Key: gitrun.AuthorKey{Date: at, Email: "t@example.com"}}}
	if err := db.RecordTaskChange(board, db.RecordedChange{Task: 7, Repo: src, Commits: part}, 1); err != nil {
		t.Fatal(err)
	}
	other := []gitrun.AuthoredCommit{{SHA: "never", Key: gitrun.AuthorKey{Date: at - 3600, Email: "t@example.com"}}}
	if err := db.RecordTaskChange(board, db.RecordedChange{Task: 8, Repo: src, Commits: other}, 1); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	d := exec.Command("git", "daemon", "--export-all", "--reuseaddr", "--listen=127.0.0.1", fmt.Sprintf("--port=%d", port), "--base-path="+served, served)
	d.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-d.Process.Pid, syscall.SIGKILL); _ = d.Wait() })
	url := fmt.Sprintf("git://127.0.0.1:%d/shop.git", port)
	for end := time.Now().Add(10 * time.Second); exec.Command("git", "ls-remote", url).Run() != nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("git daemon did not answer")
		}
	}

	m := &Mover{DB: board}
	pushed, done := m.pushedOn([]string{fmt.Sprintf("git://127.0.0.1:%d/none.git", port), url}, "MacBook Air")
	if got := pushed(7); got != "The last commit pushed is "+head[:9]+" on air-work; the work goes on from it." {
		t.Fatalf("pushed: %q", got)
	}
	if got := pushed(8); !strings.HasPrefix(got, "What the remote holds of its work could not be read") {
		t.Fatalf("one remote unread, the other without the task: %q", got)
	}
	left, _ := filepath.Glob(filepath.Join(os.TempDir(), "wsmove-pushed-*"))
	done()
	after, _ := filepath.Glob(filepath.Join(os.TempDir(), "wsmove-pushed-*"))
	if len(left) == 0 || len(after) >= len(left) {
		t.Fatalf("clones before done %v, after %v", left, after)
	}
}
