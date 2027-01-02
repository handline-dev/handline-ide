package lifecycle

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/scheduler/tick"
)

func noteMove(t *testing.T, m *Manager, task int64) {
	t.Helper()
	if err := workrefs.NoteEdits(m.Q, task, 0, "snapshot"); err != nil {
		t.Fatal(err)
	}
	row, _, err := actions.Begin(m.Q, actions.KindTaskMove, fmt.Sprintf("t%d", task), "move-note", "wait", map[string]any{"from": "source", "to": "target", "claim": 0}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.End(m.Q, row.ID, actions.Done, "Moved. Uncommitted edits came along from source.", 2); err != nil {
		t.Fatal(err)
	}
}

func TestWithdrawnStartsReplaceTheQueuedMoveOutcome(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	task := movedTask(t, m)
	noteMove(t, m, task)
	desks.editsFailed = true
	_, why, first := m.takeDesk("a")
	if why != "" || first == nil || first.moveSay == 0 {
		t.Fatalf("first start %+v %q", first, why)
	}
	pending, err := db.SendNowPending(m.Q, "a")
	if err != nil || len(pending) != 1 || !strings.Contains(pending[0].Body, "stayed on source") {
		t.Fatalf("failure notice %+v: %v", pending, err)
	}
	m.undoStart(first)
	desks.editsFailed = false
	_, why, second := m.takeDesk("a")
	if why != "" || second == nil || second.moveSay == 0 {
		t.Fatalf("second start %+v %q", second, why)
	}
	m.undoStart(second)
	_, why, third := m.takeDesk("a")
	if why != "" || third == nil || third.moveSay == 0 {
		t.Fatalf("third start %+v %q", third, why)
	}
	pending, err = db.SendNowPending(m.Q, "a")
	if err != nil || len(pending) != 1 || !strings.Contains(pending[0].Body, "came along from source") {
		t.Fatalf("restored notice %+v: %v", pending, err)
	}
	if _, err := db.MarkSent(m.Q, db.RequestOp(third.moveSay), "", nil); err != nil {
		t.Fatal(err)
	}
	m.undoStart(third)
	got, err := db.GetRequest(m.Q, third.moveSay)
	if err != nil || got == nil || got.State != "queued" || !got.DeliveredAt.Valid {
		t.Fatalf("delivered notice %+v: %v", got, err)
	}
	needed, err := workrefs.NeedsStart(m.Q, task)
	if err != nil || needed {
		t.Fatalf("delivered claim was withdrawn: %v %v", needed, err)
	}
	if _, _, again := m.takeDesk("a"); again != nil && again.moveSay != 0 {
		t.Fatalf("delivered outcome was queued again: %+v", again)
	}
}

func TestAStartFailureKeepsTheMoveOutcomeQueued(t *testing.T) {
	m, _, _ := newManager(t)
	desks := &fakeDesks{give: "/wt", q: m.Q}
	m.Desks, m.Agents = desks, fakeAgents{repo: "/repo"}
	task := movedTask(t, m)
	noteMove(t, m, task)
	spawn := m.Spawn.(*fakeSpawn)
	spawn.ok, spawn.said = false, "the launch failed"
	if _, err := m.StartForWork("a"); err != nil {
		t.Fatal(err)
	}
	pending, err := db.SendNowPending(m.Q, "a")
	if err != nil || len(pending) != 1 {
		t.Fatalf("failed start notice %+v: %v", pending, err)
	}
	original := pending[0].ID
	spawn.ok, spawn.said = true, "started"
	if _, err := m.StartForWork("a"); err != nil {
		t.Fatal(err)
	}
	pending, err = db.SendNowPending(m.Q, "a")
	if err != nil || len(pending) != 1 || pending[0].ID != original {
		t.Fatalf("retry notice %+v: %v", pending, err)
	}
}

type failHeadWrite struct{ db.Q }

func (q failHeadWrite) Exec(query string, args ...any) (sql.Result, error) {
	if strings.HasPrefix(query, "UPDATE agent_state SET current_task") {
		return nil, errors.New("head write failed")
	}
	return q.Q.Exec(query, args...) //nolint:gocritic // passes the caller's statement through
}

func TestWakeReturnsHeadWriteErrorWithoutCountingAFailedStart(t *testing.T) {
	const clearCurrent = false
	m, _, _ := closedWithDesk(t, "/wt")
	task := movedTask(t, m)
	ok(t, db.SetCurrentTask(m.Q, "a", 0, clearCurrent))
	rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "x", Target: "a", Body: "work", Kind: "task"})
	ok(t, err)
	ok(t, db.LinkRequest(m.Q, task, rid))
	m.Q = failHeadWrite{m.Q}
	if woke, _, err := m.WakeAgent("a", WakeOpts{Force: true}); woke || err == nil || !strings.Contains(err.Error(), "head write failed") {
		t.Fatalf("wake: %v %v", woke, err)
	}
	row, err := db.GetAgentState(m.Q, "a")
	ok(t, err)
	if row.StopTries != 0 {
		t.Fatalf("counted as a failed start: %d", row.StopTries)
	}
}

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

func TestWakeClaimsMovedHeadBeforeStartingAtItsPin(t *testing.T) {
	const clearCurrent, setCurrent, cacheGone = false, true, false
	for _, previous := range []string{"none", "ended", "waiting"} {
		t.Run(previous, func(t *testing.T) {
			m, tm, desks := closedWithDesk(t, "/wt")
			m.FreshOwed = tick.FreshOwed
			task := movedTask(t, m)
			_, err := m.Q.Exec("UPDATE tasks SET device = 'runner' WHERE id = ?", task)
			ok(t, err)
			place := &placeAtWake{}
			m.Launch = place
			ok(t, db.SetCurrentTask(m.Q, "a", 0, clearCurrent))
			if previous != "none" {
				old, err := db.NewTask(m.Q, "old", "a", "x", 0, db.DefaultPriority, "", 0, "")
				ok(t, err)
				ok(t, db.SetCurrentTask(m.Q, "a", old, setCurrent))
				if previous == "ended" {
					_, err = m.Q.Exec("UPDATE tasks SET done_evidence = 'done' WHERE id = ?", old)
				} else {
					blocker, e := db.NewTask(m.Q, "blocker", "x", "x", 0, db.DefaultPriority, "", 0, "")
					ok(t, e)
					_, err = m.Q.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1)", old, blocker)
				}
				ok(t, err)
			}
			rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "x", Target: "a", Body: "work", Kind: "task"})
			ok(t, err)
			ok(t, db.LinkRequest(m.Q, task, rid))
			if woke, why, err := m.WakeAgent("a", WakeOpts{Force: true}); err != nil || !woke {
				t.Fatalf("wake: %v %q %v", woke, why, err)
			}
			if current, _, err := db.CurrentTask(m.Q, "a"); err != nil || current != task {
				t.Fatalf("current %d: %v", current, err)
			}
			if place.seen.Task != task || place.seen.Device != "runner" {
				t.Fatalf("placement saw %+v", place.seen)
			}
			if len(desks.pinned) != 1 || desks.pinned[0].SHA != "pinned" || strings.Contains(tm.relaunched[0], "--resume") {
				t.Fatalf("pins %+v launches %v", desks.pinned, tm.relaunched)
			}
			if owed, err := tick.FreshOwed(m.Q, "a", cacheGone, nil); err != nil || owed {
				t.Fatalf("fresh still owed: %v %v", owed, err)
			}
			if needed, err := workrefs.NeedsStart(m.Q, task); err != nil || needed {
				t.Fatalf("start still needed: %v %v", needed, err)
			}
			var started int64
			if err := m.Q.QueryRow("SELECT started_at FROM task_refs WHERE task = ? AND claim = 1", task).Scan(&started); err != nil || started == 0 {
				t.Fatalf("started_at %d: %v", started, err)
			}
			if held, err := tick.FreshHeld(m.Q, "a", rid, func(*db.AgentState) bool { return true }, nil); err != nil || held {
				t.Fatalf("delivery still held: %v %v", held, err)
			}
			ok(t, sessiontest.Close(m.Q, "a", "new-session"))
			if woke, why, err := m.WakeAgent("a", WakeOpts{Force: true}); err != nil || !woke {
				t.Fatalf("second wake: %v %q %v", woke, why, err)
			}
			if len(desks.pinned) != 1 || !strings.Contains(tm.relaunched[len(tm.relaunched)-1], "--resume new-session") {
				t.Fatalf("second wake pinned again or did not resume: %+v %v", desks.pinned, tm.relaunched)
			}
		})
	}
}

type placeAtWake struct {
	fakeLaunch
	seen team.TaskPlace
}

func (l *placeAtWake) WorkspaceWait(q db.Q, agent string) *WakeWait {
	l.seen, _ = team.TaskPlaceOf(q, agent)
	return nil
}

func TestStartForWorkClaimsMovedHeadBeforeTakingItsDesk(t *testing.T) {
	const clearCurrent = false
	m, _, _ := newManager(t)
	desks := &fakeDesks{give: "/wt", q: m.Q}
	m.Desks, m.Agents = desks, fakeAgents{repo: "/repo"}
	m.Spawn.(*fakeSpawn).ok = true
	task := movedTask(t, m)
	ok(t, db.SetCurrentTask(m.Q, "a", 0, clearCurrent))
	rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "x", Target: "a", Body: "work", Kind: "task"})
	ok(t, err)
	ok(t, db.LinkRequest(m.Q, task, rid))
	if said, err := m.StartForWork("a"); err != nil || !strings.Contains(said, "started for work waiting") {
		t.Fatalf("start: %q %v", said, err)
	}
	if len(desks.pinned) != 1 || desks.pinned[0].SHA != "pinned" {
		t.Fatalf("pin %+v", desks.pinned)
	}
	if needed, err := workrefs.NeedsStart(m.Q, task); err != nil || needed {
		t.Fatalf("start still needed: %v %v", needed, err)
	}
}

func TestAMovedTaskStartsAtItsPinOnTheMainComputerAndRecordsItOnce(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	task := movedTask(t, m)
	if _, why, _ := m.takeDesk("a"); why != "" {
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
	if _, why, _ := m.takeDesk("a"); why != "" || len(desks.pinned) != 1 || len(desks.asked) != 2 {
		t.Fatalf("a second start: %q, pinned %d, asked %v", why, len(desks.pinned), desks.asked)
	}
}

func TestAMovedTaskOnARunnerDoesNotReportUntilTheSessionOpens(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	desks.node = "node-1"
	task := movedTask(t, m)
	if _, why, _ := m.takeDesk("a"); why != "" {
		t.Fatal(why)
	}
	var sha, node, agent, dir string
	if err := m.Q.QueryRow("SELECT COALESCE(reported_sha, ''), COALESCE(reported_node, ''), COALESCE(reported_agent, ''), COALESCE(reported_folder, '') FROM task_refs WHERE task = ? AND claim = 1", task).Scan(&sha, &node, &agent, &dir); err != nil {
		t.Fatal(err)
	}
	if sha != "" || node != "" || agent != "" || dir != "" {
		t.Fatalf("reported %q %q %q %q", sha, node, agent, dir)
	}
	pending, err := workrefs.Pending(m.Q)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending before session: %+v %v", pending, err)
	}
	_, _, found, err := nodesessions.Claim(m.Q, "missing", "node-1", "a")
	if err != nil || found {
		t.Fatalf("reported claim before session: %v %v", found, err)
	}
	if _, owed, _ := workrefs.PinOwed(m.Q, task); owed {
		t.Fatal("still owed")
	}
}

func TestPlacementWaitLeavesOnlyANewClaimUnstarted(t *testing.T) {
	for _, mode := range []string{"wake", "work"} {
		for _, prior := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/prior=%v", mode, prior), func(t *testing.T) {
				m, _, _ := closedWithDesk(t, "/wt")
				task := movedTask(t, m)
				if prior {
					ok(t, workrefs.Start(m.Q, task, 1, "a", 3))
				}
				wait := hold.Reason{Kind: hold.DeviceUnfit, Cause: "waiting for a device"}.Text()
				if mode == "wake" {
					ok(t, sessionstate.Terminal(m.Q, "a", "", "/wt"))
					spawn := m.Spawn.(*fakeSpawn)
					spawn.ok, spawn.said = false, wait
					_, _, err := m.WakeAgent("a", WakeOpts{Force: true})
					ok(t, err)
					if len(spawn.startedIn) != 1 {
						t.Fatal("the wake was not attempted")
					}
				} else {
					_, err := m.Q.Exec("UPDATE agent_state SET terminal = NULL, closed_at = NULL, resume_session = NULL WHERE agent = 'a'")
					ok(t, err)
					spawn := m.Spawn.(*fakeSpawn)
					spawn.ok, spawn.said = false, wait
					_, err = m.StartForWork("a")
					ok(t, err)
					if len(spawn.startedIn) != 1 {
						t.Fatal("the start was not attempted")
					}
				}
				needed, err := workrefs.NeedsStart(m.Q, task)
				if err != nil || needed == prior {
					t.Fatalf("needed %v prior %v: %v", needed, prior, err)
				}
			})
		}
	}
}

func TestFailedLaunchAfterTerminalOpenedKeepsClaimStart(t *testing.T) {
	m, _, _ := closedWithDesk(t, "/wt")
	task := movedTask(t, m)
	ok(t, sessionstate.Terminal(m.Q, "a", "", "/wt"))
	spawn := m.Spawn.(*fakeSpawn)
	spawn.ok, spawn.said = false, "started in terminal, but no session was confirmed"
	_, _, err := m.WakeAgent("a", WakeOpts{Force: true})
	ok(t, err)
	if len(spawn.startedIn) == 0 {
		t.Fatal("launch was not attempted")
	}
	needed, err := workrefs.NeedsStart(m.Q, task)
	if err != nil || needed {
		t.Fatalf("needed %v: %v", needed, err)
	}
}

type switchTaskOnRepo struct {
	fakeAgents
	q    db.Q
	task int64
}

func (a switchTaskOnRepo) RepoOf(agent string) string {
	const setCurrent = true
	_ = db.SetCurrentTask(a.q, agent, a.task, setCurrent)
	return a.fakeAgents.RepoOf(agent)
}

func TestPlacementWaitUndoesTheClaimActuallyStarted(t *testing.T) {
	const setCurrent = true
	m, _, _ := closedWithDesk(t, "/wt")
	first := movedTask(t, m)
	second := movedTask(t, m)
	ok(t, db.SetCurrentTask(m.Q, "a", first, setCurrent))
	m.Agents = switchTaskOnRepo{fakeAgents: fakeAgents{repo: "/repo"}, q: m.Q, task: second}
	_, why, started := m.takeDesk("a")
	if why != "" {
		t.Fatal(why)
	}
	m.undoStart(started)
	needed, err := workrefs.NeedsStart(m.Q, second)
	if err != nil || !needed {
		t.Fatalf("second claim remains started: %v %v", needed, err)
	}
}

func TestAMovedTaskWaitsWhenItsCommitsCannotBeBroughtAndNeverStartsFromTheDefaultBranch(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	task := movedTask(t, m)
	desks.why = hold.Reason{Kind: hold.DeviceUnfit, Cause: "waiting for a direct link to the main computer to bring T7's commits"}.Text()
	if desk, why, _ := m.takeDesk("a"); desk != "" || !hold.WaitingOnDevice(why) {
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
	if desk, why, _ := m.takeDesk("a"); desk != "/wt" || why != "" {
		t.Fatalf("desk %q why %q", desk, why)
	}
}

func TestAMovedTaskWhoseCommitIsMissingOnTheMainComputerIsAFailedStart(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/wt")
	movedTask(t, m)
	desks.why = "the commit pinned its work was copied at is not in /repo"
	desk, why, _ := m.takeDesk("a")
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
	if _, why, _ := m.takeDesk("a"); why != "" || len(desks.pinned) != 0 || len(desks.asked) != 1 {
		t.Fatalf("why %q pinned %v asked %v", why, desks.pinned, desks.asked)
	}
}

func TestAMovedTaskWithNoRepositoryOrAPlainFolderStartsOnlyOnce(t *testing.T) {
	for _, repo := range []string{"", "/plain"} {
		t.Run(repo, func(t *testing.T) {
			m, _, _ := closedWithDesk(t, "/folder")
			m.Agents = fakeAgents{repo: repo}
			task, err := db.NewTask(m.Q, "work", "a", "x", 0, db.DefaultPriority, "", 0, "")
			if err != nil {
				t.Fatal(err)
			}
			const current = true
			if err := db.SetCurrentTask(m.Q, "a", task, current); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task); err != nil {
				t.Fatal(err)
			}
			if _, why, _ := m.takeDesk("a"); why != "" {
				t.Fatal(why)
			}
			if needed, err := workrefs.NeedsStart(m.Q, task); err != nil || needed {
				t.Fatalf("start still needed: %v %v", needed, err)
			}
		})
	}
}
