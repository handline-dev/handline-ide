package cliupdates

import (
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/kit/storetest"
)

func rig(t *testing.T) *Env {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return &Env{DB: d, Self: "m0", Poll: time.Millisecond, Name: func(n string) string { return "Air " + n },
		Hold: func(string, string, string) func() { return func() {} }, Busy: func(string, string) ([]string, error) { return nil, nil }}
}

func last(t *testing.T, e *Env, node, vendor string) actions.Row {
	t.Helper()
	row, found, err := actions.Last(e.DB, actions.KindCLIUpdate, Subject(node, vendor))
	if err != nil || !found {
		t.Fatalf("no action: %v %v", found, err)
	}
	return row
}

// A success holds new sessions while it runs, waits for the turns under way, and leaves nothing to show.
func TestASuccessfulUpdateWaitsForTheTurnsHoldsStartsAndLeavesNothing(t *testing.T) {
	e := rig(t)
	var held, released atomic.Bool
	e.Hold = func(node, vendor, cause string) func() {
		held.Store(true)
		return func() { released.Store(true) }
	}
	var busy atomic.Int64
	busy.Store(2)
	e.Busy = func(string, string) ([]string, error) {
		if busy.Add(-1) >= 0 {
			return []string{"a1"}, nil
		}
		return nil, nil
	}
	e.Remote = func(node, vendor string) (cliupdate.Result, string) {
		if !held.Load() || released.Load() {
			t.Error("the update did not run while starts were held")
		}
		return cliupdate.Result{Before: "1.0.0", After: "2.0.0"}, ""
	}
	var updated atomic.Int64
	e.Updated = func(node, vendor string) {
		if node == "r1" && vendor == "codex" && !released.Load() {
			updated.Add(1)
		}
	}
	row, err := e.Start("r1", "codex", "p1", "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := e.Start("r1", "codex", "p1", "req-1"); err != nil || again.ID != row.ID {
		t.Fatalf("a resend: %+v %v", again, err)
	}
	e.Wait()
	got, _ := actions.Get(e.DB, row.ID)
	if got.State != actions.Done || got.DismissedAt == 0 || !released.Load() {
		t.Fatalf("%+v released %v", got, released.Load())
	}
	if updated.Load() != 1 {
		t.Fatalf("told of the success %d times while starts were held", updated.Load())
	}
	if _, found, _ := actions.Last(e.DB, actions.KindCLIUpdate, Subject("r1", "codex")); found {
		t.Fatal("a success is still shown")
	}
}

func TestUpdateChangesAreReportedAndOldFailuresDoNotReturn(t *testing.T) {
	e := rig(t)
	old, _, err := actions.Begin(e.DB, actions.KindCLIUpdate, Subject("r1", "codex"), "old", "updating", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.End(e.DB, old.ID, actions.Failed, "old failure", 2); err != nil {
		t.Fatal(err)
	}
	var changes atomic.Int64
	e.Changed = func(node, vendor string) {
		if node == "r1" && vendor == "codex" {
			changes.Add(1)
		}
	}
	e.Remote = func(string, string) (cliupdate.Result, string) {
		return cliupdate.Result{Before: "1.0", After: "2.0"}, ""
	}
	if _, err := e.Start("r1", "codex", "p1", "new"); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if _, found, err := actions.Last(e.DB, actions.KindCLIUpdate, Subject("r1", "codex")); err != nil || found {
		t.Fatalf("old failure returned: found=%v err=%v", found, err)
	}
	if changes.Load() < 3 {
		t.Fatalf("only %d changes", changes.Load())
	}
}

// A failure keeps its reason as what the action says, and its command and cleaned output as facts; the device reporting a newer version
// ends it.
func TestAFailedUpdateKeepsItsReasonAndEndsWhenTheDeviceOutgrowsIt(t *testing.T) {
	e := rig(t)
	e.Local = func(vendor string) cliupdate.Result {
		return cliupdate.Result{Before: "1.0.0", Failed: true, Reason: "Needs a password", Command: "/opt/homebrew/bin/brew upgrade --cask codex", Output: "mail a.person@example.com"}
	}
	if _, err := e.Start("m0", "codex", "p1", "req-1"); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	row := last(t, e, "m0", "codex")
	if row.State != actions.Failed || row.Said != "Needs a password" || row.Facts["command"] != "/opt/homebrew/bin/brew upgrade --cask codex" || row.Facts["output"] != "mail [email]" {
		t.Fatalf("%+v", row)
	}
	e.Reported("m0", "codex", "1.0.0")
	if _, found, _ := actions.Last(e.DB, actions.KindCLIUpdate, Subject("m0", "codex")); !found {
		t.Fatal("the failure went on the same version")
	}
	e.Reported("m0", "codex", "1.2.0")
	if _, found, _ := actions.Last(e.DB, actions.KindCLIUpdate, Subject("m0", "codex")); found {
		t.Fatal("the failure stayed after the device reported a newer version")
	}
}

// Turns that do not end, and a runner that cannot be asked, each end the action failed with a reason a person can read.
func TestAnUpdateThatCannotRunSaysWhy(t *testing.T) {
	e := rig(t)
	e.TurnWait = time.Millisecond
	e.Busy = func(string, string) ([]string, error) { return []string{"a1"}, nil }
	if _, err := e.Start("r1", "claude", "p1", "req-1"); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if row := last(t, e, "r1", "claude"); row.State != actions.Failed || row.Said != "Agents on Air r1 are still working" {
		t.Fatalf("%+v", row)
	}
	e2 := rig(t)
	e2.Remote = func(string, string) (cliupdate.Result, string) {
		return cliupdate.Result{}, "Air runs an older Handline that cannot update a CLI"
	}
	if _, err := e2.Start("r1", "claude", "p1", "req-1"); err != nil {
		t.Fatal(err)
	}
	e2.Wait()
	if row := last(t, e2, "r1", "claude"); row.State != actions.Failed || row.Said != "Air runs an older Handline that cannot update a CLI" {
		t.Fatalf("%+v", row)
	}
}

// A second update of one device and vendor while one runs is refused.
func TestOneUpdateRunsAtATimeForADeviceAndVendor(t *testing.T) {
	e := rig(t)
	gate := make(chan struct{})
	e.Remote = func(string, string) (cliupdate.Result, string) { <-gate; return cliupdate.Result{}, "" }
	if _, err := e.Start("r1", "codex", "p1", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Start("r1", "codex", "p1", "two"); err == nil {
		t.Fatal("two updates of one device and vendor ran at once")
	}
	close(gate)
	e.Wait()
}

func TestInstallUsesTheSameActionAndReportsFailureUntilCLIAppears(t *testing.T) {
	e := rig(t)
	started, release := make(chan struct{}), make(chan struct{})
	e.InstallRemote = func(node, vendor string) (cliupdate.Result, string) {
		close(started)
		<-release
		return cliupdate.Result{Failed: true, Reason: "The installed tool could not be found", Command: "install", Output: "mail a.person@example.com"}, ""
	}
	row, err := e.StartInstall("r1", "claude", "p1", "install")
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if got := last(t, e, "r1", "claude"); got.ID != row.ID || got.Stage != "installing" {
		t.Fatalf("action %+v", got)
	}
	if _, err := e.Start("r1", "claude", "p1", "update"); err == nil {
		t.Fatal("update ran during install")
	}
	close(release)
	e.Wait()
	got := last(t, e, "r1", "claude")
	if got.State != actions.Failed || got.Facts["output"] != "mail [email]" {
		t.Fatalf("failure %+v", got)
	}
	e.Reported("r1", "claude", "1.2.3")
	if _, found, err := actions.Last(e.DB, actions.KindCLIUpdate, Subject("r1", "claude")); err != nil || found {
		t.Fatalf("failure remained: %v %v", found, err)
	}
}

func TestCLIRequestIDCannotNameAnotherOperationOrDevice(t *testing.T) {
	for _, installFirst := range []bool{false, true} {
		e := rig(t)
		e.Remote = func(string, string) (cliupdate.Result, string) { return cliupdate.Result{}, "" }
		e.InstallRemote = e.Remote
		start := e.Start
		other := e.StartInstall
		if installFirst {
			start, other = other, start
		}
		row, err := start("r1", "claude", "p1", "same")
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if again, err := start("r1", "claude", "p1", "same"); err != nil || again.ID != row.ID {
			t.Fatalf("replay: %+v %v", again, err)
		}
		if _, err := other("r1", "claude", "p1", "same"); err == nil {
			t.Fatal("another operation reused the request")
		}
		if _, err := start("r2", "claude", "p1", "same"); err == nil {
			t.Fatal("another device reused the request")
		}
		if _, err := start("r1", "claude", "p2", "same"); err == nil {
			t.Fatal("another person reused the request")
		}
	}
}

// Who is working that cannot be read is not nobody: the update does not run under live turns, and ends failed when it never can be read.
func TestAnUpdateDoesNotRunWhenWhoIsWorkingCannotBeRead(t *testing.T) {
	e := rig(t)
	e.TurnWait = time.Millisecond
	e.Busy = func(string, string) ([]string, error) { return nil, errors.New("the board could not be read") }
	e.Remote = func(string, string) (cliupdate.Result, string) {
		t.Error("the update ran under turns that could not be seen")
		return cliupdate.Result{}, ""
	}
	if _, err := e.Start("r1", "codex", "p1", "req-1"); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if row := last(t, e, "r1", "codex"); row.State != actions.Failed {
		t.Fatalf("%+v", row)
	}
}
