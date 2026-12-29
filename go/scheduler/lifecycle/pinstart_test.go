package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/hold"
)

// movedTask gives agent "a" an open task whose first claim left off at "pinned", and a second claim that has started nothing.
func movedTask(t *testing.T, m *Manager) int64 {
	t.Helper()
	task, err := db.NewTask(m.Q, "work", "a", "x", 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	const start = true
	if err := db.SetCurrentTask(m.Q, "a", task, start); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(m.Q, task); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(m.Q, task, 0, "pinned", "/repo", 10); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(m.Q, task, 0, "pinned", 11); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	return task
}

func TestAMovedTaskStartsAtItsPinOnTheMainComputerAndRecordsItOnce(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	task := movedTask(t, m)
	if _, why := m.takeDesk("a"); why != "" {
		t.Fatal(why)
	}
	if len(desks.pinned) != 1 || desks.pinned[0].SHA != "pinned" || !strings.HasSuffix(desks.pinned[0].Ref, "-0") || !strings.HasSuffix(desks.pinned[0].Keep, "-1") || len(desks.asked) != 1 {
		t.Fatalf("pinned %+v, asked %v", desks.pinned, desks.asked)
	}
	if _, owed, err := workrefs.PinOwed(m.Q, task); err != nil || owed {
		t.Fatalf("still owed: %v %v", owed, err)
	}
	var held, folder string
	if err := m.Q.QueryRow("SELECT sha, folder FROM task_refs WHERE task = ? AND claim = 1", task).Scan(&held, &folder); err != nil {
		t.Fatal(err)
	}
	if held != "pinned" || folder != "/repo" {
		t.Fatalf("the main computer's record: %q %q", held, folder)
	}
	// a second start (a restart before the first commit) goes on from where the work is, not back to the pin
	if _, why := m.takeDesk("a"); why != "" || len(desks.pinned) != 1 || len(desks.asked) != 2 {
		t.Fatalf("a second start: %q, pinned %d, asked %v", why, len(desks.pinned), desks.asked)
	}
}

func TestAMovedTaskOnARunnerReportsItsPinFromThatMachine(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	desks.node = "node-1"
	task := movedTask(t, m)
	if _, why := m.takeDesk("a"); why != "" {
		t.Fatal(why)
	}
	var sha, node, agent, dir string
	if err := m.Q.QueryRow("SELECT reported_sha, reported_node, reported_agent, reported_folder FROM task_refs WHERE task = ? AND claim = 1", task).Scan(&sha, &node, &agent, &dir); err != nil {
		t.Fatal(err)
	}
	if sha != "pinned" || node != "node-1" || agent != "a" || dir != "/repo" {
		t.Fatalf("reported %q %q %q %q", sha, node, agent, dir)
	}
	if _, owed, _ := workrefs.PinOwed(m.Q, task); owed {
		t.Fatal("still owed")
	}
}

func TestAMovedTaskWaitsWhenItsCommitsCannotBeBroughtAndNeverStartsFromTheDefaultBranch(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	task := movedTask(t, m)
	desks.why = hold.Reason{Kind: hold.DeviceUnfit, Cause: "waiting for a direct link to the main computer to bring T7's commits"}.Text()
	if desk, why := m.takeDesk("a"); desk != "" || !hold.WaitingOnDevice(why) {
		t.Fatalf("desk %q why %q: want a wait", desk, why)
	}
	if len(desks.asked) != 1 || len(desks.pinned) != 1 {
		t.Fatalf("asked %v: a start at the pin is the only one tried", desks.asked)
	}
	if _, owed, _ := workrefs.PinOwed(m.Q, task); !owed {
		t.Fatal("the pin is still owed after a wait")
	}
	// the link is back: the next wake brings it and starts
	desks.why = ""
	if desk, why := m.takeDesk("a"); desk != "/wt" || why != "" {
		t.Fatalf("desk %q why %q", desk, why)
	}
}

func TestAMovedTaskWhoseCommitIsMissingOnTheMainComputerIsAFailedStart(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	movedTask(t, m)
	desks.why = "the commit pinned its work was copied at is not in /repo"
	desk, why := m.takeDesk("a")
	if desk != "" || hold.WaitingOnDevice(why) || !strings.Contains(why, "no worktree to start in - the commit") {
		t.Fatalf("desk %q why %q", desk, why)
	}
	var n int
	if err := m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a' AND kind = ?", db.NoWorktree).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(desks.asked) != 1 {
		t.Fatalf("NoWorktree events %d, asked %v", n, desks.asked)
	}
}

func TestATaskWithNoPinStartsFromTheDefaultBranch(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	task, _ := db.NewTask(m.Q, "work", "a", "x", 0, db.DefaultPriority, "", 0, "")
	const start = true
	if err := db.SetCurrentTask(m.Q, "a", task, start); err != nil {
		t.Fatal(err)
	}
	if _, why := m.takeDesk("a"); why != "" || len(desks.pinned) != 0 || len(desks.asked) != 1 {
		t.Fatalf("why %q pinned %v asked %v", why, desks.pinned, desks.asked)
	}
}
