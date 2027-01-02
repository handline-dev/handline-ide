package lifecycle

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/states/statestest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/supervisor"
)

func TestCloseFreshEndsTheSessionAndForgetsTheOneItWouldResume(t *testing.T) {
	m, _, tm := newManager(t)
	if ok, said, _ := m.CloseFresh("ghost", SessionStatus{}, CloseOpts{}); ok || !strings.Contains(said, "has never been started") {
		t.Fatalf("%v %q", ok, said)
	}
	sessionUp(m, tm)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	ok, said, err := m.CloseFresh("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{})
	if err != nil || !ok || !strings.Contains(said, "its next wake starts a new session") {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if !row.Closed() || row.ResumeSession.String != "" {
		t.Fatalf("%+v", row)
	}
	if _, ok, _ := db.LastEventID(m.Q, "a", "fresh_close"); !ok {
		t.Fatal("no fresh_close event")
	}
	// Already closed: the mark stays, only the id goes, and the record is taken for the new start.
	_ = sessiontest.Set(m.Q, "b", states.Idle, 0, "")
	sessiontest.Close(m.Q, "b", "sess-2")
	if ok, _, err := m.CloseFresh("b", SessionStatus{}, CloseOpts{}); err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if row, _ := db.GetAgentState(m.Q, "b"); !row.Closed() || row.ResumeSession.String != "" {
		t.Fatalf("%+v", row)
	}
}

func TestACloseNeedsALiveSessionAndEndsItsTerminalWithIt(t *testing.T) {
	m, _, tm := newManager(t)
	run := sessionUp(m, tm)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	run.status = ""
	if ok, why, err := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); err != nil || ok || !strings.Contains(why, "no session process") || tm.closedPane {
		t.Fatalf("%v %q %v", ok, why, err)
	}
	run.status = "idle"
	if ok, why, err := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); err != nil || !ok || why != "a: session ended, terminal closed" {
		t.Fatalf("%v %q %v", ok, why, err)
	}
	if ok, why, _ := m.CloseAgent("none", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); ok || why != "no terminal to close" {
		t.Fatalf("%v %q", ok, why)
	}
}

type noSessionWithReason struct{ *fakeTermRun }

func (noSessionWithReason) SessionWithReason(string) (int, string, string) {
	return 0, "", "no matching record and no vendor CLI in the pane"
}

func TestACloseLogsWhyTheSessionWasNotFound(t *testing.T) {
	m, _, tm := newManager(t)
	run := sessionUp(m, tm)
	m.TermRun = noSessionWithReason{run}
	if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	var logs []string
	m.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	ok, said, err := m.CloseAgent("a", SessionStatus{SessionID: "session"}, CloseOpts{})
	if err != nil || ok || !strings.Contains(said, "no session process") || !strings.Contains(strings.Join(logs, "\n"), "no matching record and no vendor CLI") {
		t.Fatalf("ok=%v said=%q err=%v logs=%v", ok, said, err, logs)
	}
}

// What holds a close: each refusal says what is there, and the terminal stays.
func TestACloseIsHeldByATurnADialogOrBackgroundWork(t *testing.T) {
	modal, unread := &term.Blocker{Kind: term.Modal, Detail: "Pick a theme"}, &term.Blocker{Kind: term.Unreadable}
	for name, c := range map[string]struct {
		status string
		busy   bool
		dialog *term.Blocker
		bg     string
		person bool
		why    string // "" is closed
		cause  CloseCause
	}{
		"an unread screen, waiting on a word, a person asks": {status: "waiting", dialog: unread, person: true},
		"a dialog, a person asks":                            {status: "idle", dialog: modal, person: true, why: "a dialog is open on its screen: Pick a theme", cause: CloseDialog},
		"idle":                                               {status: "idle"},
		"a turn":                                             {status: "busy", busy: true, why: "mid-turn", cause: CloseWorking},
		"a turn its file does not say":                       {status: "unknown", busy: true, why: "its turn was not seen to end", cause: CloseWorking},
		"a dialog":                                           {status: "idle", dialog: modal, why: "a dialog is open on its screen: Pick a theme", cause: CloseDialog},
		"background work":                                    {status: "idle", bg: "1 shell", why: "background work is running (1 shell)", cause: CloseBackground},
		"an unread screen, idle by its file":                 {status: "idle", dialog: unread},
		"an unread screen, waiting on a word":                {status: "waiting", dialog: unread, why: "its screen could not be read", cause: CloseDialog},
	} {
		m, _, tm := newManager(t)
		sessionUp(m, tm).status = c.status
		tm.busy, tm.dialog, tm.bgWork = c.busy, c.dialog, c.bg
		check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
		ok, said, cause, err := m.CloseAgentCause("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{Person: c.person})
		if err != nil || ok != (c.why == "") || !strings.Contains(said, c.why) || cause != c.cause || tm.closedPane != ok {
			t.Errorf("%s: %v %q %d %v, terminal closed %v", name, ok, said, cause, err, tm.closedPane)
		}
	}
}

// A session on a runner leaves no file here, and no pid to prove its end by: the runner's word that it closed the terminal is the proof.
func TestASessionOnARunnerEndsWithTheTerminalTheRunnerCloses(t *testing.T) {
	for _, kept := range []bool{false, true} {
		m, _, tm := newManager(t)
		run := sessionUp(m, tm)
		run.pid, run.status = 0, "unknown"
		m.Term.(*paneTerm).refuse = kept
		check(sessionstate.Terminal(m.Q, "a", "box:%3", "/wt"))
		ok, said, err := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{})
		row, _ := db.GetAgentState(m.Q, "a")
		if err != nil || ok == kept || row.Closed() == kept || (row.Terminal.String == "") == kept {
			t.Fatalf("kept %v: %v %q %v %+v", kept, ok, said, err, row)
		}
	}
}

// A session that outlives its terminal is not started over; once it ends, the next start resumes what the close kept.
func TestACloseThatOutlivesItsTerminalIsRecordedWithItsConversationOnceItEnds(t *testing.T) {
	m, _, tm := newManager(t)
	m.Agents = fakeAgents{repo: "/repo"}
	run := sessionUp(m, tm)
	run.survives = true
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	ok, why, _ := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{})
	if ok || !strings.Contains(why, "its terminal was closed but the session is still running (pid 4242)") {
		t.Fatalf("%v %q", ok, why)
	}
	if said, err := m.StartForWork("a"); err != nil || !strings.Contains(said, "its last session is still running") {
		t.Fatalf("%q %v", said, err)
	}
	if m.SettleOrphanedClose("a") {
		t.Fatal("recorded closed while it runs")
	}
	run.status = ""
	if !m.SettleOrphanedClose("a") {
		t.Fatal("not recorded once it ended")
	}
	if row, _ := db.GetAgentState(m.Q, "a"); !row.Closed() || row.ResumeSession.String != "sess-1" {
		t.Fatalf("%+v", row)
	}
}

// A restart whose session outlives its terminal is owed until that session ends, and then starts as it was asked: resumed, or fresh from
// the record taken before.
func TestARestartThatOutlivesItsTerminalIsStartedOnceItsSessionEnds(t *testing.T) {
	for name, c := range map[string]struct {
		hung, fresh bool
		resume      string
	}{
		"resumed":      {resume: "sess-1"},
		"fresh":        {fresh: true},
		"hung":         {hung: true, resume: "sess-1"},
		"hung, afresh": {hung: true, fresh: true},
	} {
		for _, stopped := range []bool{false, true} { // whether the daemon stops while it waits for the session to end
			restartOutlives(t, name, stopped, c.hung, c.fresh, c.resume)
		}
	}
}

func restartOutlives(t *testing.T, name string, stopped, hung, fresh bool, resume string) {
	t.Helper()
	m, _, tm := newManager(t)
	m.Handoff = keptHandoff{}
	run := sessionUp(m, tm)
	run.survives = true
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	st := SessionStatus{SessionID: "sess-1"}
	check(statestest.Stalled(m.Q, "a", "", "stuck", nil))
	if stopped {
		m.Sleep = func(time.Duration) { panic(errors.New("the daemon stopped")) }
	}
	var ok bool
	var said string
	func() {
		defer func() {
			if r := recover(); r != nil && !stopped {
				panic(r)
			}
		}()
		if hung {
			ok, said, _ = m.RestartHung("a", st, fresh, "p1", "heal")
		} else {
			ok, said, _ = m.RestartAgent("a", st, RestartOpts{Fresh: fresh, By: "p1"})
		}
	}()
	if ok || !stopped && !strings.Contains(said, "it is started again once that session ends") || len(m.Spawn.(*fakeSpawn).startedIn) != 0 {
		t.Fatalf("%s: %v %q", name, ok, said)
	}
	run.status = ""
	if !m.SettleOrphanedClose("a") {
		t.Fatalf("%s: not recorded once it ended", name)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if !row.Closed() || row.State != states.Queued || row.ResumeSession.String != resume {
		t.Fatalf("%s: %+v", name, row)
	}
	end, err := sessionstate.CurrentEnd(m.Q, "a")
	if err != nil || end == nil || end.Step != "starting" || end.AskedBy != "p1" || (end.Next == "fresh") != fresh || end.Start == "" {
		t.Fatalf("%s: restart is not owed after the close: %+v %v", name, end, err)
	}
	if rec, _ := db.GetHandoff(m.Q, "a"); fresh && rec == "" {
		t.Fatalf("%s: started fresh with no record", name)
	}
}

// While a close waits for its session to end, nothing else starts the agent, and no tick records the close in its place.
func TestNothingStartsAnAgentWhoseSessionIsStillEnding(t *testing.T) {
	m, _, tm := newManager(t)
	m.Agents = fakeAgents{repo: "/repo"}
	run := sessionUp(m, tm)
	run.survives = true
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	waited := 0
	m.Sleep = func(time.Duration) {
		if waited++; waited > 1 {
			return
		}
		if yes, err := m.StillEnding("a"); err != nil || !yes {
			t.Errorf("not told as ending: %v %v", yes, err)
		}
		if said, err := m.StartForWork("a"); err != nil || !strings.Contains(said, StillEndingWhy) {
			t.Errorf("%q %v", said, err)
		}
		run.status = ""
		m.Typing = heldTyping{}
		if m.SettleOrphanedClose("a") {
			t.Error("a tick recorded the close its caller still waits for")
		}
	}
	if ok, why, err := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); err != nil || !ok || waited == 0 {
		t.Fatalf("%v %q %v, waited %d", ok, why, err, waited)
	}
	if yes, _ := m.StillEnding("a"); yes {
		t.Fatal("still told as ending once it ended")
	}
}

// keptHandoff writes the record it takes.
type keptHandoff struct{ fakeHandoff }

func (keptHandoff) Record(q db.Q, agent, _ string) ([]string, error) {
	return nil, db.SetHandoff(q, agent, "record")
}

type heldTyping struct{}

func (heldTyping) TakeTerminal(string) (func(), bool) { return nil, false }

type onReleaseTyping struct{ release func() }

func (t onReleaseTyping) TakeTerminal(string) (func(), bool) { return t.release, true }

// The sweep may mark the agent closed while its session is still ending: no wake starts it before that session is gone.
func TestAWakeWaitsForASessionTheSweepTookForClosed(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "work", true, true
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	run := sessionUp(m, tm)
	run.survives = true
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	if ok, _, _ := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); ok {
		t.Fatal("closed while it runs")
	}
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	if ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true}); ok || said != StillEndingWhy || m.SettleOrphanedClose("a") || len(sp.startedIn) != 0 {
		t.Fatalf("%v %q, started %v", ok, said, sp.startedIn)
	}
	if ok, _, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{Fresh: true, By: "p1"}); ok {
		t.Fatal("restarted over a session still ending")
	}
	run.status = ""
	if !m.SettleOrphanedClose("a") {
		t.Fatal("not settled once it ended")
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if owed, _ := m.owed("a", row); owed == nil || !owed.Fresh {
		t.Fatalf("the restart asked for meanwhile is lost: %v", owed)
	}
	if ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true}); !ok || len(sp.startedIn) != 1 {
		t.Fatalf("%v %q", ok, said)
	}
}

func TestMigratedPendingCloseStillBlocksASecondSession(t *testing.T) {
	for _, withHandoff := range []bool{false, true} {
		t.Run(map[bool]string{false: "close", true: "close and handoff"}[withHandoff], func(t *testing.T) {
			m, delivery, terminal := newManager(t)
			delivery.waitingMsg, delivery.tookPrompt, terminal.launchOK = "work", true, true
			spawn := m.Spawn.(*fakeSpawn)
			spawn.ok = true
			run := sessionUp(m, terminal)
			run.survives = true
			check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
			if ok, _, _ := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); ok {
				t.Fatal("closed while the process lives")
			}
			end, err := sessionstate.CurrentEnd(m.Q, "a")
			if err != nil || end == nil || end.PID == 0 {
				t.Fatalf("process proof: %+v %v", end, err)
			}
			check(db.SetCursor(m.Q, "close_pending:a", end.PID))
			check(db.SetCursor(m.Q, "close_pending:a:start", end.PIDStart))
			check(db.SetCursor(m.Q, "close_pending:a:since", m.now()))
			check(db.SetMeta(m.Q, "close_pending:a:resume", end.ResumeSession))
			check(sessiontest.Close(m.Q, "a", "sess-1"))
			var seq int
			var name, path string
			if err := m.Q.QueryRow("PRAGMA database_list").Scan(&seq, &name, &path); err != nil {
				t.Fatal(err)
			}
			for _, statement := range []sqltext.SQL{
				"ALTER TABLE task_change_commits DROP COLUMN release_notes",
				"DROP INDEX nodes_one_solo_per_person",
				"ALTER TABLE nodes ADD COLUMN old_own_tasks TEXT CHECK (old_own_tasks IS NULL OR old_own_tasks IN ('first', 'when_full', 'picked'))",
				"UPDATE nodes SET old_own_tasks = CASE own_tasks WHEN 'standby' THEN 'picked' WHEN 'together' THEN 'when_full' END",
				"ALTER TABLE nodes DROP COLUMN own_tasks",
				"ALTER TABLE nodes RENAME COLUMN old_own_tasks TO own_tasks",
				"ALTER TABLE agent_heard DROP COLUMN own_us",
				"DROP VIEW requests",
				"ALTER TABLE board_requests DROP COLUMN sending",
				"ALTER TABLE board_requests DROP COLUMN send_op",
				"ALTER TABLE board_requests DROP COLUMN send_note",
				"ALTER TABLE board_requests DROP COLUMN send_notices",
				"DROP TABLE session_ends",
			} {
				if _, err := m.Q.Exec(string(statement)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := m.Q.Exec("DROP TABLE wake_launches"); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Q.Exec("DROP TABLE github_connections"); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Q.Exec("DELETE FROM table_changes WHERE name = 'github_connections'"); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Q.Exec("DELETE FROM schema_version WHERE version >= 289"); err != nil {
				t.Fatal(err)
			}
			if withHandoff {
				if _, err := m.Q.Exec("INSERT INTO handoff(id, agent, session_id, trigger_kind, step, deadline, state, updated) VALUES('h', 'a', 'sess-1', 'context', 'recorded', ?, 'in_flight', ?)", m.now()+600, m.now()); err != nil {
					t.Fatal(err)
				}
			}
			if err := m.Q.(*sql.DB).Close(); err != nil {
				t.Fatal(err)
			}
			board, err := storetest.OpenAt(t, path)
			if err != nil {
				t.Fatal(err)
			}
			defer board.Close()
			m.Q = board
			delivery.q = board
			if withHandoff {
				end, err := sessionstate.CurrentEnd(m.Q, "a")
				if err != nil || end == nil {
					t.Fatalf("migrated handoff=%+v: %v", end, err)
				}
				if err := newMoveRigOn(m, nil).v.ResumeHandoff(*end); err != nil {
					t.Fatal(err)
				}
			}
			if ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true}); ok || said != StillEndingWhy || len(spawn.startedIn) != 0 {
				t.Fatalf("live process: ok=%v said=%q started=%v", ok, said, spawn.startedIn)
			}
			run.status = ""
			if !m.SettleOrphanedClose("a") {
				t.Fatal("the ended process was not settled")
			}
			if ok, said, err := m.WakeAgent("a", WakeOpts{Force: true}); err != nil || !ok || len(spawn.startedIn) != 1 {
				t.Fatalf("ended process: ok=%v said=%q err=%v", ok, said, err)
			}
		})
	}
}

// A daemon stopped after it noted the close and before the terminal closed finds the session as it was, not one still ending.
func TestACloseThatNeverReachedTheTerminalIsForgotten(t *testing.T) {
	m, _, tm := newManager(t)
	run := sessionUp(m, tm)
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	end, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a", ID: "close", Step: "ending", StepAt: m.now(), Why: "idle", AskedBy: "daemon", Next: "nothing", Terminal: "t1"}, sessionstate.EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	if end, err = sessionstate.KeepEndProcess(m.Q, *end, int64(run.pid), run.started, m.now()+OrphanGiveUpS, "sess-1", "t1", "sess-1", ""); err != nil || end == nil {
		t.Fatalf("process: %+v %v", end, err)
	}
	if m.SettleOrphanedClose("a") {
		t.Fatal("recorded closed while it runs")
	}
	if yes, _ := m.StillEnding("a"); yes {
		t.Fatal("still told as ending")
	}
	if ok, why, _ := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); !ok {
		t.Fatal(why)
	}
}

func TestARestartLeavesASessionItsMachineCouldNotStartAgain(t *testing.T) {
	m, _, tm := newManager(t)
	sessionUp(m, tm)
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	m.CannotStart = func(string) hold.Reason { return macDown }
	st := SessionStatus{SessionID: "sess-1"}
	ok, said, err := m.RestartAgent("a", st, RestartOpts{By: "boss", Person: true})
	const fresh = false
	hungOK, hungSaid, hungErr := m.RestartHung("a", st, fresh, "the daemon", "heal")
	if err != nil || ok || !strings.HasPrefix(said, "Mac mini is offline") || hungErr != nil || hungOK || hungSaid != said || tm.closedPane {
		t.Fatalf("%v %q %v, hung %v %q %v, terminal closed %v", ok, said, err, hungOK, hungSaid, hungErr, tm.closedPane)
	}
}

// An idle session whose cache ran out is closed before work is told: the wake after it starts fresh from the handoff, whatever its size.
func TestAColdSessionIsClosedBeforeWorkOnlyWhenItsWakeWouldStartFresh(t *testing.T) {
	for _, c := range []struct {
		name            string
		ctx             int64
		full, nextTask  bool
		toolMoved, want bool
	}{
		{name: "small enough to resume", ctx: ResumeMaxContext - 1, want: true},
		{name: "size unread", want: true},
		{name: "too big to read again", ctx: ResumeMaxContext, want: true},
		{name: "its context is full", full: true, want: true},
		{name: "its next task is another's", nextTask: true, want: true},
		{name: "its tool changed", toolMoved: true, want: true},
	} {
		m, d, tm := newManager(t)
		sessionUp(m, tm)
		d.head = &db.Request{ID: 7, Requester: "human"}
		m.Handoff = fakeHandoff{ctx: c.ctx, full: c.full}
		m.FreshOwed = func(db.Q, string, bool, func() bool) (bool, error) { return c.nextTask, nil }
		if c.toolMoved {
			m.ToolMoved = func(string) (string, string) { return "claude", "codex" }
		}
		check(sessionstate.Terminal(m.Q, "a", "t1", "/wt")) // nothing on record of when it last answered: its cache is cold
		row, _ := db.GetAgentState(m.Q, "a")
		tried, closed, err := m.ColdBeforeTyping("a", row, m.now(), SessionStatus{SessionID: "sess-1"})
		if err != nil || tried != c.want || closed != c.want || tm.closedPane != c.want {
			t.Errorf("%s: tried %v closed %v %v", c.name, tried, closed, err)
		}
	}
}

func TestColdCloseDoesNotRetellTheCurrentTaskPastAnotherHead(t *testing.T) {
	for _, idle := range []int64{599, 600} {
		m, d, tm := newManager(t)
		sessionUp(m, tm)
		d.head = &db.Request{ID: 7}
		d.forgotten = &supervisor.Forgotten{Head: &db.Request{ID: 8}, IdleS: idle}
		check(db.SetCursor(m.Q, "notify:a", 7))
		check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
		row, _ := db.GetAgentState(m.Q, "a")
		tried, closed, err := m.ColdBeforeTyping("a", row, m.now(), SessionStatus{SessionID: "sess-1"})
		if err != nil || tried || closed {
			t.Fatalf("idle %d: tried %v closed %v: %v", idle, tried, closed, err)
		}
	}
}

func TestACacheIsExpiredWhenNothingHasHappenedForTheWarmWindow(t *testing.T) {
	m, _, _ := newManager(t)
	now := m.now()
	if yes, _ := m.cacheExpired("", now); yes {
		t.Fatal("no session: nothing to expire")
	}
	if yes, _ := m.cacheExpired("s", now); !yes {
		t.Fatal("no clock at all counts as cold")
	}
	db.AddEventAt(m.Q, now-10, "a", "Stop")
	if yes, _ := m.cacheExpired("s", now); yes {
		t.Fatal("it answered ten seconds ago")
	}
	if yes, _ := m.cacheExpired("s", now+states.ResumeWarmS+10); !yes {
		t.Fatal("warm past the window")
	}
}

func TestWhatIsOwedAClosedAgentWakesIt(t *testing.T) {
	m, _, _ := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	_ = sessiontest.Set(m.Q, "a", states.Idle, 0, "")
	row, _ := db.GetAgentState(m.Q, "a")
	if kind, _, err := m.StartOrWakeNeeded("a", row); err != nil || kind != "" {
		t.Fatalf("nothing owed: %q %v", kind, err)
	}
	if w, _ := m.WaitingFor("a"); w {
		t.Fatal("waiting for nothing")
	}
	if wake, _ := m.WouldWake(row); wake {
		t.Fatal("nothing tries to wake it")
	}
	rid := sayTo(t, m.Q, "a", "hello")
	kind, what, err := m.StartOrWakeNeeded("a", row)
	if err != nil || kind != "wake" || !strings.Contains(what, "1 waiting request") {
		t.Fatalf("%q %q %v", kind, what, err)
	}
	if w, _ := m.WaitingFor("a"); !w {
		t.Fatal("a say is waited on")
	}
	if wake, _ := m.WouldWake(row); !wake {
		t.Fatal("a cause wakes it")
	}
	// A due deadline wakes a parked one with no cause; an open session never wakes.
	if _, err := db.CloseIfQueued(m.Q, rid, "withdrawn", ""); err != nil {
		t.Fatal(err)
	}
	row.State, row.WakeAt.Valid, row.WakeAt.Int64 = states.Parked, true, 1
	if wake, _ := m.WouldWake(row); !wake {
		t.Fatal("due while parked")
	}
	open, _ := db.GetAgentState(m.Q, "b")
	if wake, _ := m.WouldWake(open); wake {
		t.Fatal("no row")
	}
	// No terminal and work queued: started, not woken.
	if kind, what, _ := m.StartOrWakeNeeded("c", nil); kind != "" || what != "" {
		t.Fatal("a stranger with nothing waiting")
	}
	sayTo(t, m.Q, "c", "hi")
	if kind, what, _ := m.StartOrWakeNeeded("c", nil); kind != "start" || what != "work waiting" {
		t.Fatalf("%q %q", kind, what)
	}
}

func TestMovedTaskNoticeStartsOrWakesItsHolder(t *testing.T) {
	m, _, _ := newManager(t)
	if _, err := m.Q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a', 'p1', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(m.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	rid := sayTo(t, m.Q, "a", "T1 (work) moved to this device and is still yours: carry on with it.")
	if err := db.LinkRequest(m.Q, 1, rid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(m.Q, "a", "task_resume_notice", db.KV{K: "task_id", V: 1}, db.KV{K: "request_id", V: rid}); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(m.Q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if kind, _, err := m.StartOrWakeNeeded("a", row); err != nil || kind != "wake" {
		t.Fatalf("closed holder: %q %v", kind, err)
	}
	if kind, _, err := m.StartOrWakeNeeded("a", nil); err != nil || kind != "start" {
		t.Fatalf("holder without a terminal: %q %v", kind, err)
	}
}

func TestRestartClosedAgentEndsStillDrawnTerminal(t *testing.T) {
	m, d, tm := newManager(t)
	d.drawn, d.waitingMsg, d.tookPrompt = true, "Restarted.", true
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	check(sessionstate.Terminal(m.Q, "a", "box:%3", "/wt"))
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss"})
	if err != nil || !ok || !tm.closedPane || len(sp.startedIn) != 1 || len(tm.relaunched) != 0 {
		t.Fatalf("restart: %v %q %v; closed %v, started %v, typed %v", ok, said, err, tm.closedPane, sp.startedIn, tm.relaunched)
	}
}

func TestRestartClosedLocalSessionWaitsWhenItOutlivesTerminal(t *testing.T) {
	m, d, tm := newManager(t)
	d.drawn = true
	run := sessionUp(m, tm)
	run.survives = true
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss"})
	if err != nil || ok || !strings.Contains(said, "session is still running") || !m.stillEnding("a") {
		t.Fatalf("restart: %v %q %v", ok, said, err)
	}
}

func TestRestartAgentRefusesAWorkingAgentAndRestartsAnIdleOneInANewTerminal(t *testing.T) {
	m, d, tm := newManager(t)
	tm.launchOK = true
	d.waitingMsg, d.tookPrompt = "Restarted.", true
	if ok, said, _ := m.RestartAgent("ghost", SessionStatus{}, RestartOpts{}); ok || said != "it has never been started" {
		t.Fatalf("%v %q", ok, said)
	}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	run := sessionUp(m, tm)
	run.status = "busy"
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{}); ok || !strings.Contains(said, "mid-turn") {
		t.Fatalf("%v %q", ok, said)
	}
	run.bgIdle = true // past its turn, its subagents running on
	_ = sessiontest.Set(m.Q, "a", states.Handoff, 0, "")
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{Force: true}); ok || said != "it is mid-handoff" {
		t.Fatalf("%v %q", ok, said)
	}
	_ = sessiontest.Set(m.Q, "a", states.Idle, 0, "")
	db.AddEvent(m.Q, "a", "Stop")
	tm.bgWork = "2 background tasks"
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true}); ok || !strings.Contains(said, "background work") {
		t.Fatalf("a shell in the background was stopped: %v %q", ok, said)
	}
	d.subagents = "a waits for its 2 subagents"
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{}); ok {
		t.Fatalf("the daemon's own restart stopped its subagents: %q", said)
	}
	ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(sp.startedIn) != 1 || sp.startedIn[0] != "a@/wt" || !strings.HasSuffix(sp.cmds[0], "--resume sess-1") || !tm.closedPane || len(tm.relaunched) != 0 {
		t.Fatalf("started %v %v, typed %v, terminal closed %v", sp.startedIn, sp.cmds, tm.relaunched, tm.closedPane)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.Closed() {
		t.Fatalf("%+v", row)
	}
}

func TestRestartFromAStopKeepsTheConversationAndRefusesAChangedStop(t *testing.T) {
	for _, changed := range []bool{false, true} {
		m, d, tm := newManager(t)
		tm.launchOK = true
		d.waitingMsg, d.tookPrompt = "Restarted.", true
		_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
		sessionUp(m, tm)
		if err := statestest.Stalled(m.Q, "a", "stuck", "stopped", nil); err != nil {
			t.Fatal(err)
		}
		expected, err := db.GetAgentState(m.Q, "a")
		if err != nil {
			t.Fatal(err)
		}
		if changed {
			if err := sessionstate.Terminal(m.Q, "a", "t2", "/wt"); err != nil {
				t.Fatal(err)
			}
		}
		sp := m.Spawn.(*fakeSpawn)
		sp.ok = true
		ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true, ExpectedStop: expected})
		if changed {
			if err != nil || ok || !strings.Contains(said, "stopped session changed") || tm.closedPane {
				t.Fatalf("changed: %v %q %v", ok, said, err)
			}
			continue
		}
		if err != nil || !ok || !tm.closedPane || len(sp.cmds) != 1 || !strings.HasSuffix(sp.cmds[0], "--resume sess-1") {
			t.Fatalf("restart: %v %q %v, closed=%v starts=%v", ok, said, err, tm.closedPane, sp.cmds)
		}
	}
}

func TestRestartFromAStopEndsASessionDespiteAStaleClosedMark(t *testing.T) {
	m, d, tm := newManager(t)
	tm.launchOK = true
	d.waitingMsg, d.tookPrompt = "Restarted.", true
	if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	sessionUp(m, tm)
	if err := sessiontest.Close(m.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	if err := statestest.Stalled(m.Q, "a", "stuck", "stopped", nil); err != nil {
		t.Fatal(err)
	}
	expected, err := db.GetAgentState(m.Q, "a")
	if err != nil {
		t.Fatal(err)
	}
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	if ok, said, err := m.RestartAgent("a", SessionStatus{}, RestartOpts{By: "boss", Person: true, ExpectedStop: expected}); err != nil || ok || !strings.Contains(said, "no session id") || tm.closedPane {
		t.Fatalf("missing conversation: %v %q %v, closed=%v", ok, said, err, tm.closedPane)
	}
	ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true, ExpectedStop: expected})
	if err != nil || !ok || !tm.closedPane || len(sp.cmds) != 1 || !strings.HasSuffix(sp.cmds[0], "--resume sess-1") {
		t.Fatalf("restart: %v %q %v, closed=%v starts=%v", ok, said, err, tm.closedPane, sp.cmds)
	}
}

func TestRestartFromAStopKeepsTheRunnerConversationDespiteAStaleClosedMark(t *testing.T) {
	m, _, tm := newManager(t)
	if err := sessionstate.Terminal(m.Q, "a", "box:%1", "/wt"); err != nil {
		t.Fatal(err)
	}
	run := sessionUp(m, tm)
	run.pid = 0
	if err := sessiontest.Close(m.Q, "a", "old-session"); err != nil {
		t.Fatal(err)
	}
	if err := statestest.Stalled(m.Q, "a", "stuck", "stopped", nil); err != nil {
		t.Fatal(err)
	}
	expected, err := db.GetAgentState(m.Q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if why := m.closeDrawnForRestart("a", SessionStatus{SessionID: "current-session"}, nil, expected); why != "" {
		t.Fatal(why)
	}
	row, err := db.GetAgentState(m.Q, "a")
	if err != nil || row.ResumeSession.String != "current-session" || !tm.closedPane {
		t.Fatalf("row=%+v err=%v closed=%v", row, err, tm.closedPane)
	}
}

func TestCompactWritesTheAskForAnOpenAgentMidTurnAndRestartsAClosedOneFresh(t *testing.T) {
	m, d, tm := newManager(t)
	tm.launchOK = true
	d.waitingMsg, d.tookPrompt = "Restarted.", true
	if ok, said, _ := m.Compact("ghost", SessionStatus{}, ""); ok || said != "it has never been started" {
		t.Fatalf("%v %q", ok, said)
	}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	_ = sessiontest.Set(m.Q, "a", states.Handoff, 0, "")
	if ok, said, _ := m.Compact("a", SessionStatus{SessionID: "sess-1"}, "boss"); ok || said != "it is mid-handoff" {
		t.Fatalf("%v %q", ok, said)
	}
	_ = sessiontest.Set(m.Q, "a", states.Running, 0, "")
	if ok, said, err := m.Compact("a", SessionStatus{SessionID: "sess-1"}, "boss"); err != nil || !ok || !strings.Contains(said, "once its turn ends") {
		t.Fatalf("mid-turn is waited for, not refused: %v %q %v", ok, said, err)
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "a", states.CompactAskedKind); !ok || p["by"] != "boss" {
		t.Fatalf("ask %v %v", ok, p)
	}
	if len(tm.relaunched) != 0 {
		t.Fatalf("an open session is not restarted by the call: %v", tm.relaunched)
	}
	_ = sessionstate.Terminal(m.Q, "c", "t2", "/wt")
	sessiontest.Close(m.Q, "c", "sess-9")
	if ok, said, err := m.Compact("c", SessionStatus{}, ""); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, _, asked, _ := db.LastEvent(m.Q, "c", states.CompactAskedKind); asked {
		t.Fatal("a closed agent has no turn to wait for")
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "c", RestartOwedKind); !ok || p["fresh"] != true || p["by"] != actor.OwnerKey || p["cause"] != states.CompactAskedKind {
		t.Fatalf("restarted fresh: %v %v", ok, p)
	}
	m.Handoff = fakeHandoff{full: true}
	ok(t, sessionstate.Terminal(m.Q, "full", "t3", "/wt"))
	ok(t, sessiontest.Close(m.Q, "full", "sess-10"))
	if ok, said, err := m.Compact("full", SessionStatus{}, ""); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, _, _ := db.LastEvent(m.Q, "full", RestartOwedKind); p["cause"] != "context_full" {
		t.Fatalf("a full context asked to compact is still full: %v", p)
	}
	m.Handoff = fakeHandoff{}
	ok(t, sessionstate.Terminal(m.Q, "parked", "t4", "/wt"))
	ok(t, sessiontest.Close(m.Q, "parked", ""))
	_, err := db.AddEvent(m.Q, "parked", "park", db.KV{K: "kind", V: "context"})
	ok(t, err)
	if ok, said, err := m.Compact("parked", SessionStatus{}, ""); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, _, _ := db.LastEvent(m.Q, "parked", RestartOwedKind); p["cause"] != "context_full" {
		t.Fatalf("handed off as full before the ask: %v", p)
	}
}

func TestAWakeNobodyGaveACauseSaysWhatEndedTheLastSession(t *testing.T) {
	m, _, _ := newManager(t)
	cause := func(agent string, events ...db.KV) string {
		t.Helper()
		_ = sessionstate.Terminal(m.Q, agent, "", "/wt")
		sessiontest.Close(m.Q, agent, "")
		for _, e := range events {
			if _, err := db.AddEvent(m.Q, agent, e.K, db.KV{K: "kind", V: e.V}); err != nil {
				t.Fatal(err)
			}
		}
		row, _ := db.GetAgentState(m.Q, agent)
		return m.wakeCause(agent, row, "")
	}
	for _, c := range []struct {
		agent, want string
		events      []db.KV
	}{
		{"plain", "wake", nil},
		{"fresh", "fresh close", []db.KV{{K: "fresh_close"}}},
		{"full", "context_full", []db.KV{{K: "park", V: "context"}}},
		{"asked", states.CompactAskedKind, []db.KV{{K: "park", V: states.CompactAskedKind}}},
		{"task", "task_done", []db.KV{{K: "park", V: states.FreshTaskKind}}},
		{"walled", "wake", []db.KV{{K: "park", V: "usage"}}},
	} {
		if got := cause(c.agent, c.events...); got != c.want {
			t.Errorf("%s: %q, want %q", c.agent, got, c.want)
		}
	}
	row, _ := db.GetAgentState(m.Q, "walled")
	if got := m.wakeCause("walled", row, "acct2"); got != "move" {
		t.Errorf("a move says so: %q", got)
	}
	row, _ = db.GetAgentState(m.Q, "fresh")
	row.ClosedAt.Int64 += 10 // the fresh close was of an earlier session
	if got := m.wakeCause("fresh", row, ""); got != "wake" {
		t.Errorf("an event before the close says nothing of it: %q", got)
	}
}

func TestATaskTheHolderRuleHoldsWakesNobody(t *testing.T) {
	m, _, _ := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	_ = sessiontest.Set(m.Q, "a", states.Idle, 0, "")
	held, _ := db.NewTask(m.Q, "held", "a", "boss", 0, 2, "", 0, "")
	other, _ := db.NewTask(m.Q, "other", "a", "boss", 0, 2, "", 0, "")
	if err := db.SetCurrentTask(m.Q, "a", held, true); err != nil {
		t.Fatal(err)
	}
	// other's delivery is queued, but a holds held: the holder rule keeps it back, so it is no work to wake a for
	rid, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Body: "other", Kind: "task"})
	db.LinkRequest(m.Q, other, rid)
	row, _ := db.GetAgentState(m.Q, "a")
	if c, err := m.ClosedWakeCause("a", row); err != nil || c != nil {
		t.Fatalf("woken for a held task: %+v %v", c, err)
	}
	// once a holds no open task, the same request is work
	db.SetCurrentTask(m.Q, "a", 0, false)
	if c, _ := m.ClosedWakeCause("a", row); c == nil || c.Kind != "work" {
		t.Fatalf("not woken for work it can take: %+v", c)
	}
}

func TestWorkRankIgnoresBlockedHighPriorityWork(t *testing.T) {
	m, _, _ := newManager(t)
	blocker, _ := db.NewTask(m.Q, "blocker", "other", "boss", 0, 2, "", 0, "")
	blocked, _ := db.NewTask(m.Q, "blocked", "a", "boss", 0, 1, "", 0, "")
	runnable, _ := db.NewTask(m.Q, "runnable", "a", "boss", 0, 3, "", 0, "")
	if err := db.AddBlock(m.Q, blocked, blocker); err != nil {
		t.Fatal(err)
	}
	for _, task := range []int64{blocked, runnable} {
		rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Kind: "task", Body: "work"})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.LinkRequest(m.Q, task, rid); err != nil {
			t.Fatal(err)
		}
	}
	row, _ := db.GetAgentState(m.Q, "a")
	rank, err := m.WorkRank("a", row)
	if err != nil || rank.Tier != 3 {
		t.Fatalf("rank = %+v, %v", rank, err)
	}
}

func TestWorkRankUsesTheTaskBeingRetriedBeforeQueuedWork(t *testing.T) {
	m, _, _ := newManager(t)
	task, err := db.NewTask(m.Q, "retry", "a", "boss", 0, 1, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Q.Exec("UPDATE tasks SET sent_at = 1 WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	const inHand = true
	if err := db.SetCurrentTask(m.Q, "a", task, inHand); err != nil {
		t.Fatal(err)
	}
	queued, _ := db.NewTask(m.Q, "later", "a", "boss", 0, 3, "", 0, "")
	rid, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Kind: "task", Body: "later"})
	if err := db.LinkRequest(m.Q, queued, rid); err != nil {
		t.Fatal(err)
	}
	row := &db.AgentState{State: states.Queued, StopRetryAt: sql.NullInt64{Int64: 1, Valid: true}, StopKind: sql.NullString{String: "login", Valid: true}}
	rank, err := m.WorkRank("a", row)
	if err != nil || rank.Tier != 1 {
		t.Fatalf("rank = %+v, %v", rank, err)
	}
}

func TestAHolderWithItsTaskLandedIsWokenForTheTasksBehindIt(t *testing.T) {
	m, _, _ := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	_ = sessiontest.Set(m.Q, "a", states.Idle, 0, "")
	held, _ := db.NewTask(m.Q, "held", "a", "boss", 0, 2, "", 0, "")
	other, _ := db.NewTask(m.Q, "other", "a", "boss", 0, 2, "", 0, "")
	// held was delivered and landed and is unfinished; other's delivery is queued behind it
	hr, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Body: "held", Kind: "task"})
	db.LinkRequest(m.Q, held, hr)
	_, _ = db.MarkSent(m.Q, db.RequestOp(hr), "", nil)
	if err := db.MarkLanded(m.Q, hr); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(m.Q, "a", held, true); err != nil {
		t.Fatal(err)
	}
	rid, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Body: "other", Kind: "task"})
	db.LinkRequest(m.Q, other, rid)
	row, _ := db.GetAgentState(m.Q, "a")
	if c, err := m.ClosedWakeCause("a", row); err != nil || c == nil || c.Kind != "work" {
		t.Fatalf("a closed holder with its task landed and work behind it is not woken: %+v %v", c, err)
	}
}

func TestRestartHungEndsABusyTurnWithoutWaitingAndWakesItInANewTerminal(t *testing.T) {
	m, d, tm := newManager(t)
	tm.launchOK = true
	d.waitingMsg, d.tookPrompt = "Restarted.", true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	_ = sessiontest.Set(m.Q, "a", states.Running, 0, "")
	tm.busy = true // its screen stays mid-turn
	run := sessionUp(m, tm)
	run.status = "busy"
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{Force: true}); ok {
		t.Fatalf("a forced restart waits for the busy turn and gives up: %q", said)
	}
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	ok, said, err := m.RestartHung("a", SessionStatus{SessionID: "sess-1"}, false, "the daemon", "heal")
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if !tm.closedPane || len(sp.startedIn) != 1 || sp.startedIn[0] != "a@/wt" {
		t.Fatalf("pane closed %v, started in %v", tm.closedPane, sp.startedIn)
	}
	if _, owed, ok, _ := db.LastEvent(m.Q, "a", RestartOwedKind); !ok || owed["fresh"] != false || owed["by"] != "the daemon" {
		t.Fatalf("the restart is recorded as resuming its conversation: %v", owed)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.State == states.Running {
		t.Fatalf("still RUNNING: %+v", row)
	}
	check(sessionstate.Terminal(m.Q, "a", "t2", "/wt"))
	run.status, run.survives = "busy", true
	const fresh = false
	if ok, said, _ := m.RestartHung("a", SessionStatus{SessionID: "sess-1"}, fresh, "the daemon", "heal"); ok || len(sp.startedIn) != 1 {
		t.Fatalf("a second session was started over one that still runs: %q %v", said, sp.startedIn)
	}
}

func TestRestartHungDoesNotEndANewTurnAfterReleasingTheTerminal(t *testing.T) {
	m, _, tm := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	_ = sessiontest.Set(m.Q, "a", states.Running, 0, "")
	run := sessionUp(m, tm)
	run.status = "busy"
	released := false
	m.Typing = onReleaseTyping{release: func() {
		if released {
			return
		}
		released = true
		if err := sessionstate.Terminal(m.Q, "a", "t2", "/wt"); err != nil {
			t.Fatal(err)
		}
		if err := sessionstate.Up(m.Q, "a"); err != nil {
			t.Fatal(err)
		}
		if err := sessionstate.TurnStarted(m.Q, "a", 0); err != nil {
			t.Fatal(err)
		}
	}}
	const fresh = false
	_, _, _ = m.RestartHung("a", SessionStatus{SessionID: "sess-1"}, fresh, "daemon", "heal")
	row, err := db.GetAgentState(m.Q, "a")
	if err != nil || !released || row.State != states.Running {
		t.Fatalf("new turn changed: row=%+v released=%v err=%v", row, released, err)
	}
}

func TestLetGoClosesAClosedAgentsTerminalButLeavesAnOpenSessionAndForgetConversationDropsTheResume(t *testing.T) {
	m, _, tm := newManager(t)
	if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.LetGo("a"); err != nil || ok || !strings.Contains(said, "still open") || tm.closedPane {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if err := sessiontest.Close(m.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.LetGo("a"); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if !tm.closedPane || row.Terminal.String != "" || row.ResumeSession.String != "sess-1" || row.Worktree.String != "/wt" {
		t.Fatalf("%+v", row)
	}
	if err := m.ForgetConversation("a"); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.ResumeSession.String != "" {
		t.Fatalf("%+v", row)
	}
	if ok, _, err := m.LetGo("never"); err != nil || !ok {
		t.Fatal("an agent never started is let go at once")
	}
}

// clockHandoff gives each named session's transcript a cache clock: its last response and an hour's TTL; any other session has none.
type clockHandoff struct {
	fakeHandoff
	at map[string]int64
}

func (h clockHandoff) CacheClock(_ db.Q, _, session string) (int64, int64, bool, bool) {
	at, ok := h.at[session]
	return at, 3600, ok, ok
}

func (clockHandoff) CacheMargin(int64) int64 { return 300 }

func TestCacheUntilIsWhenTheWakeStopsResuming(t *testing.T) {
	m, _, tm := newManager(t)
	sessionUp(m, tm)
	now := m.now()
	m.Handoff = clockHandoff{at: map[string]int64{"sess-1": now - 20*60, "": now - 30*60}}
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	if ok, why, err := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, why, err)
	}
	if until, ok, err := m.CacheUntil("a"); err != nil || !ok || until != now+40*60-300 {
		t.Fatalf("closed 20 min after an hour-cached turn: %d (now %d) %v %v", until, now, ok, err)
	}
	if m.cachePast("a", "sess-1", now+40*60-301) || !m.cachePast("a", "sess-1", now+40*60-300) {
		t.Fatal("the wake and the view read one clock")
	}
	check(sessiontest.Resume(m.Q, "a", ""))
	if _, ok, err := m.CacheUntil("a"); err != nil || ok {
		t.Fatalf("closed with nothing to resume: no cache to show, %v %v", ok, err)
	}

	check(sessionstate.Terminal(m.Q, "b", "t2", "/wt2"))
	if until, ok, err := m.CacheUntil("b"); err != nil || !ok || until != now+30*60-300 {
		t.Fatalf("live, idle 30 min after an hour-cached turn: %d (now %d) %v %v", until, now, ok, err)
	}

	check(sessionstate.Terminal(m.Q, "c", "t3", "/wt3"))
	if _, err := m.Q.Exec("UPDATE agent_state SET resume_session = 'no-transcript' WHERE agent = 'c'"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := m.CacheUntil("c"); err != nil || ok {
		t.Fatalf("no transcript and no activity: nothing to go by, %v %v", ok, err)
	}
	must(db.AddEventAt(m.Q, now-100, "c", "Stop"))
	if until, ok, err := m.CacheUntil("c"); err != nil || !ok || until != now-100+states.ResumeWarmS {
		t.Fatalf("no transcript: last activity and the warm window, %d %v %v", until, ok, err)
	}
}

// A launch on a runner is never seen in this machine's process table, so a session that did start reads as one that did not; the next
// wake finds it drawn in the agent's own pane there and takes it, where it used to refuse over it for ever.
func TestAWakeTakesASessionAlreadyDrawnInItsRunnerPane(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.drawn, tm.launchOK = "work", true, true
	sp := m.Spawn.(*fakeSpawn)
	check(sessionstate.Terminal(m.Q, "a", "node1:%3", "/wt"))
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	if ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true}); !ok || len(sp.startedIn) != 0 || len(tm.relaunched) != 0 {
		t.Fatalf("%v %q, started %v, typed %v", ok, said, sp.startedIn, tm.relaunched)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.Closed() {
		t.Fatal("still closed")
	}
}

// A screen that draws a session no process table ever lists ends no sweep: each wake over it counts, and the third stalls the agent.
func TestAWakeOverASessionOnlyDrawnStallsAfterThree(t *testing.T) {
	m, d, _ := newManager(t)
	d.waitingMsg, d.drawn = "work", true
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	for range 3 {
		if ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true}); ok {
			t.Fatalf("woke over a drawn session: %q", said)
		}
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.State != states.Stalled || row.StopTries != 3 {
		t.Fatalf("%s after %d", row.State, row.StopTries)
	}
}

func TestLoginRecoveryResumesWorkAlreadyDeliveredOnce(t *testing.T) {
	m, _, _ := newManager(t)
	q := m.Q
	if err := sessionstate.Terminal(q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(q, "a", "session"); err != nil {
		t.Fatal(err)
	}
	task := must(db.NewTask(q, "work", "a", "boss", 0, 2, "", 0, ""))
	req := must(db.AddRequest(q, db.NewRequest{Requester: "boss", Target: "a", Body: "work", Kind: "task"}))
	check(db.LinkRequest(q, task, req))
	must(db.MarkSent(q, db.RequestOp(req), "", nil))
	check(db.MarkLanded(q, req))
	const current = true
	check(db.SetCurrentTask(q, "a", task, current))
	check(statestest.Stalled(q, "a", "login", "waiting for an account", nil))
	need := func(want string) {
		t.Helper()
		row, err := db.GetAgentState(q, "a")
		if err != nil {
			t.Fatal(err)
		}
		if got, _, err := m.StartOrWakeNeeded("a", row); err != nil || got != want {
			t.Fatalf("start or wake = %q, want %q: %v", got, want, err)
		}
	}
	need("")
	check(sessionstate.Retry(q, "a", "another account is ready"))
	need("wake")
	if !must(m.WaitingFor("a")) {
		t.Fatal("the launch gate refused to resume an interrupted task")
	}
	check(sessionstate.Terminal(q, "a", "", ""))
	need("start")
	check(sessionstate.Terminal(q, "a", "t1", "/wt"))
	must(sessionstate.Started(q, "a"))
	need("")
	if must(m.WaitingFor("a")) {
		t.Fatal("the recovered turn was counted twice")
	}
}

func TestTheCacheIsExpiredForTheNextSendOnlyWhenItWouldStartFreshBecauseOfIt(t *testing.T) {
	m, _, _ := newManager(t)
	for _, err := range []error{sessionstate.Terminal(m.Q, "a", "t1", "/wt"), sessiontest.Close(m.Q, "a", "sess-1"), sessionstate.Terminal(m.Q, "open", "t2", "/wt")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name string
		ctx  int64
		busy bool // the cache holds: it answered a moment ago
		want bool
	}{
		{"lapsed and too big to read again", ResumeMaxContext, false, true},
		{"lapsed and small enough to resume", 0, false, true},
		{"still held", ResumeMaxContext, true, false},
	} {
		m.Handoff = fakeHandoff{ctx: c.ctx}
		if _, err := m.Q.Exec("DELETE FROM events"); err != nil {
			t.Fatal(err)
		}
		for _, agent := range []string{"a", "open"} { // closed, and open with a live session (the wake closes it first)
			if c.busy {
				if _, err := db.AddEventAt(m.Q, m.now()-10, agent, "Stop"); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := m.CacheExpired(agent); err != nil || got != c.want {
				t.Errorf("%s %s: %v %v, want %v", agent, c.name, got, err, c.want)
			}
		}
	}
	if got, _ := m.CacheExpired("nobody"); got {
		t.Error("an agent with no row has no cache to lapse")
	}
}
