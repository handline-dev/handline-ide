package wsmove

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/storetest"
)

// Start answers with the move's action while the move still waits for a turn, and a resend of the request answers that action and
// begins nothing.
func TestAMoveStartedAnswersItsActionAtOnceAndAResendAnswersTheSameOne(t *testing.T) {
	r := rig(t)
	r.sessions["a1"].busy = 1 << 30
	row, ended, err := r.m.Start("shop", "r1", "req-1")
	if err != nil || ended == nil || row.State != actions.Running || row.Stage != movestate.Wait || row.RequestID != "req-1" || row.StageAt == 0 {
		t.Fatalf("%+v %v %v", row, ended, err)
	}
	again, none, err := r.m.Start("shop", "r1", "req-1")
	if err != nil || none != nil || again.ID != row.ID {
		t.Fatalf("a resend: %+v %v %v", again, none, err)
	}
	if err := r.m.Cancel("shop"); err != nil {
		t.Fatal(err)
	}
	if end := <-ended; end.Err == nil || !strings.Contains(end.Err.Error(), "was cancelled") {
		t.Fatalf("ended %+v", end)
	}
	if got, _ := actions.Get(r.m.DB, row.ID); got.State != actions.Cancelled || got.Said != "The move of shop was cancelled, so it stays where it was." {
		t.Fatalf("%+v", got)
	}
	if again, _, err := r.m.Start("shop", "r1", "req-1"); err != nil || again.ID != row.ID || again.State != actions.Cancelled {
		t.Fatalf("a resend after it ended: %+v %v", again, err)
	}
}

func TestAMoveStartedThatMovesEndsDoneWithTheSentenceItAnswersOnEnd(t *testing.T) {
	r := rig(t)
	row, ended, err := r.m.Start("shop", "r1", "")
	if err != nil {
		t.Fatal(err)
	}
	end := <-ended
	if end.Err != nil || !strings.Contains(end.Said, "shop moved to MacBook Air") {
		t.Fatalf("%+v", end)
	}
	got, _ := actions.Get(r.m.DB, row.ID)
	if got.State != actions.Done || got.Said != end.Said || r.machineOf(t) != "r1" {
		t.Fatalf("%+v", got)
	}
}

// A refusal before the first stage is kept on an action of its own, answered with the refusal, and a resend answers it again.
func TestARefusalBeforeTheFirstStageIsStoredOnAFailedAction(t *testing.T) {
	r := rig(t)
	row, ended, err := r.m.Start("shop", "m0", "req-2")
	if err == nil || ended != nil || row.State != actions.Failed || row.Said != "shop is on Mac mini already." || row.RequestID != "req-2" || row.EndedAt == 0 {
		t.Fatalf("%+v %v %v", row, ended, err)
	}
	if last, found, _ := actions.Last(r.m.DB, "move", "w1"); !found || last.ID != row.ID {
		t.Fatalf("the workspace's last action %+v", last)
	}
	again, _, err := r.m.Start("shop", "m0", "req-2")
	if err != nil || again.ID != row.ID {
		t.Fatalf("a resend: %+v %v", again, err)
	}
	// A move that begins after it clears the failed row: the next one is a row of its own.
	next, ended, err := r.m.Start("shop", "r1", "req-3")
	if err != nil || next.ID == row.ID {
		t.Fatalf("%+v %v", next, err)
	}
	<-ended
	// Neither an unknown workspace nor an unknown machine has an action to name.
	if row, _, err := r.m.Start("nowhere", "r1", ""); err == nil || row.ID != 0 {
		t.Fatalf("an unknown workspace: %+v %v", row, err)
	}
	if row, _, err := r.m.Start("shop", "zz", ""); err == nil || row.ID != 0 {
		t.Fatalf("an unknown machine: %+v %v", row, err)
	}
}

// A workspace that moves already is refused with no new action: the one running is the answer.
func TestASecondMoveOfAMovingWorkspaceStoresNoRow(t *testing.T) {
	r := rig(t)
	r.sessions["a1"].busy = 1 << 30
	first, ended, err := r.m.Start("shop", "r1", "")
	if err != nil {
		t.Fatal(err)
	}
	row, none, err := r.m.Start("shop", "r1", "other")
	if err == nil || none != nil || row.ID != 0 || !strings.Contains(err.Error(), "moving already") {
		t.Fatalf("%+v %v", row, err)
	}
	if n := len(oldCopies(t, r.m)); n != 0 {
		t.Fatalf("%d done rows", n)
	}
	if err := r.m.Cancel("shop"); err != nil {
		t.Fatal(err)
	}
	<-ended
	if got, _ := actions.Get(r.m.DB, first.ID); got.State != actions.Cancelled {
		t.Fatalf("%+v", got)
	}
}

// The stage and when it began are the action's: they read the same after the daemon that ran the move is gone.
func TestAMovesStageAndItsTimeAreKeptOnItsAction(t *testing.T) {
	r := rig(t)
	now := time.Unix(1_000_000, 0)
	r.m.Now = func() time.Time { return now }
	r.mini.onOp = map[string]func(){"pack": func() { now = now.Add(7 * time.Second) }}
	row, ended, err := r.m.Start("shop", "r1", "")
	if err != nil {
		t.Fatal(err)
	}
	<-ended
	got, _ := actions.Get(r.m.DB, row.ID)
	if got.StartedAt != 1_000_000 || got.StageAt < got.StartedAt {
		t.Fatalf("%+v", got)
	}
}

// Every machine is asked to remove the temporary folders a move left, none beside what a running move names, and not oftener than a
// stream may sit idle.
func TestTheSweepAsksEveryMachineToReapWhatMovesLeftNotOfteningThanTheIdleTime(t *testing.T) {
	r := rig(t)
	now := time.Unix(2_000_000, 0)
	r.m.Now = func() time.Time { return now }
	storetest.Exec(t, r.m.DB, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(2, 'blog', '/b/blog', 1, 'm0')")
	if err := r.m.Sweep(); err != nil {
		t.Fatal(err)
	}
	if !r.mini.did("reap") || !r.air.did("reap") {
		t.Fatalf("mini %v air %v", r.mini.ops, r.air.ops)
	}
	if dirs := r.air.reaped; len(dirs) != 2 || dirs[0] != "/b" || dirs[1] != "/w" {
		t.Fatalf("dirs %v", dirs)
	}
	r.mini.ops, r.air.ops = nil, nil
	now = now.Add(time.Minute)
	_ = r.m.Sweep()
	if r.mini.did("reap") {
		t.Fatal("reaped again within the idle time")
	}
	// What a running move names is left alone.
	// The clock moves before the move starts, not under it: the move's wait for its agents reads the same clock, and an hour passing
	// under it would end it as timed out, with nothing running to leave alone.
	r.sessions["a1"].busy = 1 << 30
	now = now.Add(time.Hour)
	_, ended, err := r.m.Start("shop", "r1", "")
	if err != nil {
		t.Fatal(err)
	}
	r.air.reaped = nil
	_ = r.m.Sweep()
	if dirs := r.air.reaped; len(dirs) != 1 || dirs[0] != "/b" {
		t.Fatalf("dirs while shop moves %v", dirs)
	}
	_ = r.m.Cancel("shop")
	<-ended
}

func TestAStagingFolderWhoseProcessIsGoneIsReapedOnceItIsOldEnough(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // the machine's bundles are looked for there too
	dir := t.TempDir()
	old := time.Now().Add(-time.Hour)
	mk := func(name string, age time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, age, age); err != nil {
			t.Fatal(err)
		}
		return p
	}
	dead := mk(".shop.moving-2147483646-1234", old)
	preFormat := mk(".shop.clone-98765", old)
	young := mk(".shop.moving-2147483646-5678", time.Now())
	mine := mk(".shop.moving-"+itoa(os.Getpid())+"-9", old)
	plain := mk("shop", old)
	got := projectdirReap(dir)
	if len(got) != 2 {
		t.Fatalf("removed %v", got)
	}
	for _, gone := range []string{dead, preFormat} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("%s stays", gone)
		}
	}
	for _, kept := range []string{young, mine, plain} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s was taken: %v", kept, err)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func projectdirReap(dir string) []string {
	return projectdir.Reap([]string{dir}, projectdir.StreamIdle, time.Now())
}
