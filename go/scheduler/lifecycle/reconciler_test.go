package lifecycle

import (
	"errors"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states/statestest"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/session"
)

func openDB(t *testing.T) db.Q {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func newRec(t *testing.T, seen map[string]session.Observed) (*Reconciler, *[]string) {
	var logs []string
	r := &Reconciler{Q: openDB(t), Log: func(s string) { logs = append(logs, s) }}
	r.Ports = ReconcilerPorts{
		Agents:           func() []string { return []string{"a"} },
		Registered:       func() ([]string, error) { return []string{"a"}, nil },
		Observe:          func([]string, map[string]string) map[string]session.Observed { return seen },
		ResumeHandoff:    func(db.Q, sessionstate.End) error { return nil },
		RefreshView:      func(db.Q, string) {},
		StillDrawn:       func(string) bool { return false },
		ResumableSession: func(db.Q, string) string { return "s1" },
		Now:              func() int64 { return 5000 },
	}
	return r, &logs
}

func ptr[T any](v T) *T { return &v }

func TestAHandoffPastItsDeadlineDegradesItsAgent(t *testing.T) {
	r, _ := newRec(t, nil)
	if err := sessiontest.Handoff(r.Q, "h", "a", "", "context", 4000); err != nil {
		t.Fatal(err)
	}
	acts, err := r.ExpireHandoffs()
	if err != nil || len(acts) != 1 || !strings.Contains(acts[0], "timed out at step 'saving_note'") {
		t.Fatalf("%v %v", acts, err)
	}
	row, _ := db.GetAgentState(r.Q, "a")
	if row.State != states.Degraded || row.WakeAt.Int64 != 5000+states.DegradedRetryS || row.StopTries != 1 {
		t.Fatalf("%+v", row)
	}
	if left, _ := sessionstate.CurrentEnd(r.Q, "a"); left == nil || left.Step != "ending" {
		t.Fatalf("timed-out end: %+v", left)
	}
}

// The handoff that times out at the end of a failure streak stalls the agent instead of degrading it once more.
func TestAHandoffTimingOutAtTheEndOfTheStreakStalls(t *testing.T) {
	r, _ := newRec(t, nil)
	countFailures(t, r.Q, verdict.MaxTries-1)
	if err := sessiontest.Handoff(r.Q, "h", "a", "", "context", 4000); err != nil {
		t.Fatal(err)
	}
	acts, err := r.ExpireHandoffs()
	row, _ := db.GetAgentState(r.Q, "a")
	if err != nil || len(acts) != 1 || !strings.Contains(acts[0], "STALLED after 3 failures") || row.State != states.Stalled ||
		row.Detail.String != "3 failures in a row: handoff timed out at step 'saving_note'" {
		t.Fatalf("%v %v %+v", acts, err, row)
	}
}

func TestADeadTerminalDropsTheHandleButKeepsTheWorktree(t *testing.T) {
	r, _ := newRec(t, map[string]session.Observed{"a": {TerminalAlive: ptr(false)}})
	_ = sessionstate.Terminal(r.Q, "a", "term1", "/wt")
	_ = sessiontest.Set(r.Q, "a", states.Running, 0, "")
	var acts []string
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	row, _ := db.GetAgentState(r.Q, "a")
	if row.Terminal.String != "" || row.Worktree.String != "/wt" || !row.ClosedAt.Valid || row.ResumeSession.String != "s1" || row.State != states.Idle {
		t.Fatalf("%+v", row)
	}
	if len(acts) != 1 || !strings.Contains(acts[0], "recorded as closed (resume s1)") {
		t.Fatalf("%v", acts)
	}
}

func TestASessionWithNoProcessIsRecordedClosedUnlessTheScreenDrawsOne(t *testing.T) {
	seen := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true}}
	r, _ := newRec(t, seen)
	_ = sessionstate.Terminal(r.Q, "a", "term1", "/wt")
	r.Ports.StillDrawn = func(string) bool { return true }
	var acts []string
	if err := r.Sweep(&acts); err != nil || len(acts) != 0 {
		t.Fatalf("%v %v", acts, err)
	}
	r.Ports.StillDrawn = func(string) bool { return false }
	if err := r.Sweep(&acts); err != nil || len(acts) != 1 {
		t.Fatalf("%v %v", acts, err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); !row.ClosedAt.Valid {
		t.Fatal("not closed")
	}
}

func TestAnUnreadTableChangesNothing(t *testing.T) {
	r, _ := newRec(t, map[string]session.Observed{"a": {TerminalAlive: ptr(true)}})
	_ = sessionstate.Terminal(r.Q, "a", "term1", "/wt")
	var acts []string
	if err := r.Sweep(&acts); err != nil || len(acts) != 0 {
		t.Fatalf("%v %v", acts, err)
	}
}

type reconTerm struct {
	promptGone, idle bool
	blocker          *term.Blocker
}

func (reconTerm) Available() bool                      { return true }
func (t reconTerm) TrustPromptGone(string) bool        { return t.promptGone }
func (t reconTerm) ScreenBlocker(string) *term.Blocker { return t.blocker }
func (t reconTerm) IdleNow(string) bool                { return t.idle }

func TestReconcileWakesDueClosedAgentsAndKeepsAFailedWakeDue(t *testing.T) {
	r, _ := newRec(t, nil)
	woke, wakeOK := 0, false
	r.Ports.Agents = func() []string { return []string{"a", "b", "new"} }
	r.Ports.WaitingFor = func(db.Q, string) (bool, error) { return true, nil }
	r.Ports.WakeAgent = func(db.Q, string) (bool, string, error) { woke++; return wakeOK, "no room", nil }
	r.Ports.QueuedOrIdle = func(q db.Q, a, why string, _ *db.AgentState) (string, error) {
		return states.Idle, sessiontest.Set(q, a, states.Idle, 0, why)
	}
	for _, a := range []string{"a", "b"} {
		_ = sessiontest.Set(r.Q, a, states.Parked, 4000, "")
		_ = sessionstate.Terminal(r.Q, a, "t-"+a, "/wt")
		sessiontest.Close(r.Q, a, "s1")
	}
	acts, err := r.Reconcile()
	if err != nil || woke != 2 {
		t.Fatalf("%v %v %d", acts, err, woke)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Parked || row.WakeAt.Int64 != 4000 {
		t.Fatalf("a failed wake stays due: %+v", row)
	}
	if !strings.Contains(strings.Join(acts, "|"), "a: could not wake at reconciliation, still due - no room") || !strings.Contains(strings.Join(acts, "|"), "new: IDLE (first seen)") {
		t.Fatalf("%v", acts)
	}
	wakeOK = true
	acts, _ = r.Reconcile()
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Idle {
		t.Fatalf("%+v %v", row, acts)
	}
	if !strings.Contains(strings.Join(acts, "|"), "a: woken at reconciliation") || !strings.Contains(strings.Join(acts, "|"), "a: PARKED -> IDLE (wake_at was 4000)") {
		t.Fatalf("%v", acts)
	}
}

func TestAHandoffThatCannotBeResumedCountsAgainstItsAgentUntilItStalls(t *testing.T) {
	r, _ := newRec(t, nil)
	r.Ports.ResumeHandoff = func(db.Q, sessionstate.End) error { return &ConfigError{errors.New("agent.yaml unreadable")} }
	if err := sessiontest.Handoff(r.Q, "h1", "a", "", "idle", 0); err != nil {
		t.Fatal(err)
	}
	var acts []string
	for i := 0; i < verdict.MaxTries; i++ {
		var err error
		if acts, err = r.Reconcile(); err != nil {
			t.Fatal(err)
		}
	}
	row, _ := db.GetAgentState(r.Q, "a")
	if row.State != states.Stalled || row.StopTries != verdict.MaxTries || !strings.Contains(row.Detail.String, "could not resume handoff from step 'saving_note'") {
		t.Fatalf("%+v %v", row, acts)
	}
}

func TestASweepLiftsAStallWhoseScreenIsAnswered(t *testing.T) {
	alive := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, SessionPID: ptr(7)}}
	r, _ := newRec(t, alive)
	r.Ports.Term = reconTerm{promptGone: true}
	r.Ports.LiftLogin = func(db.Q, string, *db.AgentState, *[]string) {}
	_ = sessionstate.Terminal(r.Q, "a", "t1", "/wt")
	_ = statestest.Stalled(r.Q, "a", "trust", "a's terminal is showing claude's "+TrustStall, nil)
	var acts []string
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Idle || len(acts) != 1 || !strings.Contains(acts[0], "STALLED -> IDLE") {
		t.Fatalf("%+v %v", row, acts)
	}
	// A dialog stall waits for the dialog to go.
	_ = statestest.Stalled(r.Q, "a", "dialog", "a's terminal is showing a "+DialogStall, nil)
	r.Ports.Term = reconTerm{blocker: &term.Blocker{Kind: term.Modal}}
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Stalled {
		t.Fatalf("lifted while the dialog stands: %+v", row)
	}
	r.Ports.Term = reconTerm{}
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Idle {
		t.Fatalf("%+v", row)
	}
}

func TestARunningAgentIsUnstuckOnlyWithTwoWitnesses(t *testing.T) {
	alive := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, SessionPID: ptr(7)}}
	r, _ := newRec(t, alive) // now is 5000
	_ = sessionstate.Terminal(r.Q, "a", "t1", "/wt")
	_ = sessiontest.Set(r.Q, "a", states.Running, 0, "")
	db.AddEventAt(r.Q, 1, "a", "Stop")
	r.Ports.Term = reconTerm{idle: false}
	var acts []string
	r.Sweep(&acts)
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Running {
		t.Fatal("IDE A says it is mid-turn")
	}
	r.Ports.Term = reconTerm{idle: true, blocker: &term.Blocker{Kind: term.Modal}}
	r.Sweep(&acts)
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Running {
		t.Fatal("an unanswered prompt is not idle")
	}
	r.Ports.Term = reconTerm{idle: true}
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Idle || len(acts) != 1 || !strings.Contains(acts[0], "back to IDLE") {
		t.Fatalf("%+v %v", row, acts)
	}
}

func TestAGoodWakeBetweenFailuresDoesNotEndTheStreak(t *testing.T) {
	m, d, tm := newManager(t)
	d.tookPrompt, tm.launchOK = true, true
	r, _ := newRec(t, nil)
	r.Q = m.Q
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	var acts []string
	for i := 0; i < verdict.MaxTries; i++ {
		if err := r.StallAgent("a", &acts, errors.New("resume failed"), "resume"); err != nil {
			t.Fatal(err)
		}
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.StopTries != verdict.MaxTries {
		t.Fatalf("%+v", row)
	}
	if ok, said, err := m.WakeAgent("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.StopTries != verdict.MaxTries {
		t.Fatalf("the wake ended the streak: %+v", row)
	}
}

func TestADescriptorShortageIsNotCountedAgainstTheAgent(t *testing.T) {
	r, logs := newRec(t, nil)
	r.Ports.ResumeHandoff = func(db.Q, sessionstate.End) error {
		return &fs.PathError{Op: "open", Path: "agent.yaml", Err: syscall.EMFILE}
	}
	if err := sessiontest.Handoff(r.Q, "h1", "a", "", "idle", 0); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < verdict.MaxTries+1; i++ {
		if _, err := r.Reconcile(); err != nil {
			t.Fatal(err)
		}
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row != nil && (row.State == states.Stalled || row.StopTries != 0) {
		t.Fatalf("%+v", row)
	}
	if n := strings.Count(strings.Join(*logs, "\n"), "out of file descriptors"); n != 1 {
		t.Fatalf("said %d times in one minute", n)
	}
}

func TestOnlyAnAgentsOwnFailureStallsItAndTheDaemonsPropagates(t *testing.T) {
	r, _ := newRec(t, nil)
	if err := sessiontest.Handoff(r.Q, "h1", "a", "", "idle", 0); err != nil {
		t.Fatal(err)
	}
	r.Ports.ResumeHandoff = func(db.Q, sessionstate.End) error { return errors.New("database is locked") }
	if _, err := r.Reconcile(); err == nil {
		t.Fatal("a failed statement was counted against the agent")
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row != nil && row.StopTries != 0 {
		t.Fatalf("%+v", row)
	}
	// A wake that fails on the agent's own config counts against it; any other error ends the pass.
	r.Ports.ResumeHandoff = func(db.Q, sessionstate.End) error { return nil }
	if _, err := r.Q.Exec("DELETE FROM session_ends WHERE agent = 'a'"); err != nil {
		t.Fatal(err)
	}
	_ = sessiontest.Set(r.Q, "w", states.Parked, 4000, "")
	_ = sessionstate.Terminal(r.Q, "w", "t", "/wt")
	sessiontest.Close(r.Q, "w", "s")
	r.Ports.WaitingFor = func(db.Q, string) (bool, error) { return true, nil }
	r.Ports.QueuedOrIdle = func(db.Q, string, string, *db.AgentState) (string, error) { return states.Idle, nil }
	r.Ports.WakeAgent = func(db.Q, string) (bool, string, error) { return false, "", &ConfigError{errors.New("bad yaml")} }
	acts, err := r.Reconcile()
	if err != nil || !strings.Contains(strings.Join(acts, "|"), "w: could not wake at reconciliation: bad yaml") {
		t.Fatalf("%v %v", acts, err)
	}
	if row, _ := db.GetAgentState(r.Q, "w"); row.StopTries != 1 {
		t.Fatalf("%+v", row)
	}
	r.Ports.WakeAgent = func(db.Q, string) (bool, string, error) { return false, "", errors.New("database is locked") }
	if _, err := r.Reconcile(); err == nil {
		t.Fatal("a database error at the wake disappeared")
	}
	r.Ports.WaitingFor = func(db.Q, string) (bool, error) { return false, errors.New("database is locked") }
	if _, err := r.Reconcile(); err == nil {
		t.Fatal("a database error reading what is waiting disappeared")
	}
}

func TestASweepDropsTheStateRowOfANameNoAgentHasButNotARegisteredAgentsOrOneWithATerminal(t *testing.T) {
	r, _ := newRec(t, nil)
	_ = sessiontest.Set(r.Q, "a", states.Idle, 0, "registered")
	_ = sessiontest.Set(r.Q, "ghost", states.Queued, 0, "written for a name that never was an agent")
	_ = sessiontest.Set(r.Q, "retired", states.Idle, 0, "")
	_ = sessionstate.Terminal(r.Q, "retired", "t1", "/wt")
	var acts []string
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "ghost"); row != nil {
		t.Fatalf("kept: %+v", row)
	}
	for _, keep := range []string{"a", "retired"} {
		if row, _ := db.GetAgentState(r.Q, keep); row == nil {
			t.Fatalf("%s was dropped", keep)
		}
	}
	if len(acts) != 1 || acts[0] != "ghost: no such agent; its state row is dropped" {
		t.Fatalf("%v", acts)
	}
}

func TestASweepDropsNothingWhenTheAgentsCannotBeListedOrNoneAre(t *testing.T) {
	for name, list := range map[string]func() ([]string, error){
		"unreadable": func() ([]string, error) { return nil, errors.New("too many open files") },
		"empty":      func() ([]string, error) { return []string{}, nil },
	} {
		r, logs := newRec(t, nil)
		r.Ports.Registered = list
		_ = sessiontest.Set(r.Q, "structured", states.Idle, 0, "no terminal by design")
		var acts []string
		if err := r.Sweep(&acts); err != nil {
			t.Fatal(err)
		}
		if row, _ := db.GetAgentState(r.Q, "structured"); row == nil || len(acts) != 0 {
			t.Fatalf("%s: row dropped: %v", name, acts)
		}
		if n := strings.Count(strings.Join(*logs, "\n"), "could not be listed"); (name == "unreadable") != (n == 1) {
			t.Fatalf("%s: logged %d times", name, n)
		}
	}
}

// The stall that stayed: three starts failed and stalled the agent, a start that lost the race then reset the streak, and the session that
// came up late never lifted the stall, since the lift asked for the streak.
func TestASessionRunningLiftsAWakeStallWhateverTheStreak(t *testing.T) {
	alive := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, SessionPID: ptr(7)}}
	r, _ := newRec(t, alive)
	r.Ports.LiftLogin = func(db.Q, string, *db.AgentState, *[]string) {}
	_ = sessionstate.Terminal(r.Q, "a", "t1", "/wt")
	for kind, detail := range map[string]string{"start": "3 " + StartStall + ": a: started in /wt", "wake": "3 " + WakeStall + ": no session"} {
		_ = statestest.Stalled(r.Q, "a", kind, detail, nil)
		var acts []string
		if err := r.Sweep(&acts); err != nil {
			t.Fatal(err)
		}
		if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Idle || !slices.ContainsFunc(acts, func(a string) bool { return strings.Contains(a, "the stop is over") }) {
			t.Fatalf("%q: %+v %v", detail, row, acts)
		}
	}
	// A session seen running ends the stop below its stall too, its tries with it.
	countFailures(t, r.Q, 2)
	var acts []string
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.StopTries != 0 || row.StopKind.Valid {
		t.Fatalf("%+v", row)
	}
}

// An agent closed while its handoff waited for the note, then started by hand: the wait was the old session's.
func TestASessionStartedByHandEndsTheNoteWaitOfTheClosedOne(t *testing.T) {
	alive := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, SessionPID: ptr(7)}}
	r, _ := newRec(t, alive)
	if err := sessionstate.Terminal(r.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkNoteWait(r.Q, "a", "context", db.Now()); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(r.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	var acts []string
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.ClosedAt.Int64 != 0 {
		t.Fatalf("still closed: %v", acts)
	}
	if kind, _, kept, _ := db.NoteWait(r.Q, "a"); kept {
		t.Fatalf("the new session is held to the closed one's %s handoff", kind)
	}
}

func TestARunningSessionDoesNotEndTheStreak(t *testing.T) {
	alive := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, SessionPID: ptr(7)}}
	r, _ := newRec(t, alive)
	_ = sessionstate.Terminal(r.Q, "a", "t1", "/wt")
	var acts []string
	for i := 0; i < verdict.MaxTries; i++ {
		if err := r.StallAgent("a", &acts, errors.New("resume failed"), "resume"); err != nil {
			t.Fatal(err)
		}
	}
	_ = sessiontest.Set(r.Q, "a", states.Idle, 0, "")
	if err := r.Sweep(&acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.StopTries != verdict.MaxTries {
		t.Fatalf("the running session ended the streak: %+v", row)
	}
}

func TestAClosedMarkIsClearedWhenASessionStartedAfterItAndIsDrawn(t *testing.T) {
	seen := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true}}
	r, _ := newRec(t, seen)
	if err := sessionstate.Terminal(r.Q, "a", "term1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(r.Q, "a", "s1"); err != nil {
		t.Fatal(err)
	}
	r.Ports.StillDrawn = func(string) bool { return true }
	var acts []string
	if err := r.Sweep(&acts); err != nil || len(acts) != 0 {
		t.Fatalf("no start hook yet: %v %v", acts, err)
	}
	if _, err := db.AddEventAt(r.Q, db.Now()+5, "a", "SessionStart"); err != nil {
		t.Fatal(err)
	}
	r.Ports.StillDrawn = func(string) bool { return false }
	if err := r.Sweep(&acts); err != nil || len(acts) != 0 {
		t.Fatalf("not drawn: %v %v", acts, err)
	}
	r.Ports.StillDrawn = func(string) bool { return true }
	if err := r.Sweep(&acts); err != nil || len(acts) != 1 {
		t.Fatalf("%v %v", acts, err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.ClosedAt.Valid && row.ClosedAt.Int64 != 0 {
		t.Fatal("still closed")
	}
}

// A runner's report that the session ended outweighs what its screen still draws.
func TestAnEndedRunnerSessionIsRecordedClosedThoughItsScreenStillDrawsIt(t *testing.T) {
	r, acts := runnerEndedRec(t)
	r.Ports.StillDrawn = func(string) bool { return true }
	if err := r.Sweep(acts); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); !row.Closed() {
		t.Fatalf("left open: %+v %v", row, *acts)
	}
}

func runnerEndedRec(t *testing.T) (*Reconciler, *[]string) {
	r, _ := newRec(t, map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, Ended: true}})
	if err := sessionstate.Terminal(r.Q, "a", "n1:%1", "/wt"); err != nil {
		t.Fatal(err)
	}
	var acts []string
	return r, &acts
}

// A session on a runner whose pane is bare, before it did anything since its launch, is recorded closed, counted as a start that failed, and
// its next start is fresh; each such end counts toward the stop, which says so after the usual number.
func TestARunnerSessionThatEndedBeforeDoingAnythingStartsFreshAndCounts(t *testing.T) {
	r, acts := runnerEndedRec(t)
	if _, err := db.AddEvent(r.Q, "a", "wake"); err != nil {
		t.Fatal(err)
	}
	if err := r.Sweep(acts); err != nil {
		t.Fatal(err)
	}
	row, _ := db.GetAgentState(r.Q, "a")
	if !row.ClosedAt.Valid || row.StopTries != 1 {
		t.Fatalf("%+v", row)
	}
	if v, _, _ := db.Meta(r.Q, bareEndKey("a")); v == "" {
		t.Fatal("the next start is not marked fresh")
	}
	for range verdict.MaxTries - 1 { // it is woken and ends again, as often as the usual number
		if err := sessionstate.Up(r.Q, "a"); err != nil {
			t.Fatal(err)
		}
		if err := r.Sweep(acts); err != nil {
			t.Fatal(err)
		}
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Stalled {
		t.Fatalf("a start that keeps dying does not stop: %+v", row)
	}
}

// An end after a turn's hook, or after the session lived past bareEndS, is an ordinary end: nothing is counted and the start is not fresh.
func TestARunnerSessionThatDidWorkIsNotCounted(t *testing.T) {
	r, acts := runnerEndedRec(t)
	if _, err := db.AddEvent(r.Q, "a", "wake"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(r.Q, "a", "Stop"); err != nil {
		t.Fatal(err)
	}
	if err := r.Sweep(acts); err != nil {
		t.Fatal(err)
	}
	row, _ := db.GetAgentState(r.Q, "a")
	if !row.ClosedAt.Valid || row.StopTries != 0 {
		t.Fatalf("%+v", row)
	}
	if v, _, _ := db.Meta(r.Q, bareEndKey("a")); v != "" {
		t.Fatal("marked fresh after a turn")
	}

	// no hook of any kind, but a write of its own to the board since its wake: it worked
	r3, acts3 := runnerEndedRec(t)
	for _, kind := range []string{"wake", "rpc_write"} {
		if _, err := db.AddEvent(r3.Q, "a", kind); err != nil {
			t.Fatal(err)
		}
	}
	if err := r3.Sweep(acts3); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r3.Q, "a"); !row.ClosedAt.Valid || row.StopTries != 0 {
		t.Fatalf("a session that wrote to the board was counted: %+v", row)
	}

	r2, acts2 := runnerEndedRec(t)
	if _, err := db.AddEvent(r2.Q, "a", "wake"); err != nil {
		t.Fatal(err)
	}
	r2.Ports.Now = func() int64 { return time.Now().Unix() + bareEndS + 1 }
	if err := r2.Sweep(acts2); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r2.Q, "a"); row.StopTries != 0 {
		t.Fatalf("a session that lived was counted: %+v", row)
	}
}

// A live session on a runner that sends no start hook is left alone: only a runner's word that its pane is bare ends it.
func TestALiveRunnerSessionWithNoHookIsLeftAlone(t *testing.T) {
	r, _ := newRec(t, map[string]session.Observed{"a": {TerminalAlive: ptr(true)}}) // unknown: no word of an end
	if err := sessionstate.Terminal(r.Q, "a", "n1:%1", "/wt"); err != nil {
		t.Fatal(err)
	}
	var acts []string
	if err := r.Sweep(&acts); err != nil || len(acts) != 0 {
		t.Fatalf("%v %v", acts, err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.ClosedAt.Valid {
		t.Fatal("a live session was recorded closed")
	}
}
