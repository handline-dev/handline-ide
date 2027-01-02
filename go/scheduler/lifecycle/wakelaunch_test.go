package lifecycle

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/supervisor"
)

type wakeShownRecorder struct {
	Delivery
	account string
}

type failingWakeRecord struct{ Delivery }

func (failingWakeRecord) RecordWakeTold(db.Q, string, int64, string) error {
	return errors.New("record failed")
}

func (recorder *wakeShownRecorder) WakeShown(_ db.Q, _ int64, _ string, account string) (bool, error) {
	recorder.account = account
	return true, nil
}

func TestReturnWakeLaunchOnlyReturnsItsOwnAttempt(t *testing.T) {
	m, _, _ := newManager(t)
	launch := db.WakeLaunch{Agent: "a", ID: "second", At: 1}
	if kept, err := db.KeepWakeLaunch(m.Q, launch); err != nil || !kept {
		t.Fatalf("keep wake: %v %v", kept, err)
	}
	path := wakePromptPath(m.Home, launch.Agent, launch.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("prompt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.returnWakeLaunch("a", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("another attempt removed the prompt: %v", err)
	}
	if err := m.returnWakeLaunch("a", "second"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("prompt remains: %v", err)
	}
	if got, err := db.WakeLaunchOf(m.Q, "a"); err != nil || got != nil {
		t.Fatalf("wake=%+v err=%v", got, err)
	}
}

func TestBeginWakeLaunchKeepsTheSelectedRequest(t *testing.T) {
	m, _, _ := newManager(t)
	rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "request"})
	if err != nil {
		t.Fatal(err)
	}
	row, err := db.GetRequest(m.Q, rid)
	if err != nil {
		t.Fatal(err)
	}
	selection := &supervisor.WakeSelection{Request: row}
	launch, withdrawn, err := m.beginWakeLaunch("a2", nil, selection, nil)
	if err != nil || withdrawn || launch == nil || launch.Request != rid {
		t.Fatalf("launch=%+v withdrawn=%v err=%v", launch, withdrawn, err)
	}
	row, err = db.GetRequest(m.Q, rid)
	if err != nil || !row.DeliveredAt.Valid {
		t.Fatalf("request=%+v err=%v", row, err)
	}
	stored, err := db.WakeLaunchOf(m.Q, "a2")
	if err != nil || stored == nil || stored.ID != launch.ID {
		t.Fatalf("stored=%+v err=%v", stored, err)
	}
}

func TestStopDuringWakeWinsBeforeTheSessionOpens(t *testing.T) {
	m, _, _ := newManager(t)
	if err := sessionstate.Terminal(m.Q, "a2", "terminal", "/work"); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(m.Q, "a2", "old-session")
	reserveWake(t, m, nil)
	m.Typing = heldTyping{}
	if ok, _, err := m.CloseFresh("a2", SessionStatus{}, CloseOpts{Person: true, By: "p1"}); err != nil || ok {
		t.Fatalf("fresh close accepted while terminal held: %v %v", ok, err)
	}
	if end, err := sessionstate.CurrentEnd(m.Q, "a2"); err != nil || end != nil {
		t.Fatalf("fresh close wrote an end: %+v %v", end, err)
	}
	if ok, said, err := m.CloseAgent("a2", SessionStatus{}, CloseOpts{Person: true, By: "p1"}); err != nil || !ok {
		t.Fatalf("stop=%v said=%q err=%v", ok, said, err)
	}
	end, err := sessionstate.CurrentEnd(m.Q, "a2")
	if err != nil || end == nil || end.Next != "nothing" || end.Step != "starting" {
		t.Fatalf("end=%+v err=%v", end, err)
	}
	row, err := db.GetAgentState(m.Q, "a2")
	if err != nil || row.ResumeSession.String != "old-session" {
		t.Fatalf("state=%+v err=%v", row, err)
	}
}

func TestStopCanReserveAClosedAgentWhileItsMoveOwnsTheTerminal(t *testing.T) {
	m, delivery, _ := newManager(t)
	if err := sessionstate.Terminal(m.Q, "a2", "terminal", "/work"); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(m.Q, "a2", "old-session")
	// With no start under way a held terminal is something else, and the Stop is refused as busy.
	if stopped, err := m.stopStartingWake("a2", "p1"); err != nil || stopped {
		t.Fatalf("stopped nothing: %v %v", stopped, err)
	}
	delivery.head = &db.Request{ID: 1, Target: "a2"}
	stopped, err := m.stopStartingWake("a2", "p1")
	if err != nil || !stopped {
		t.Fatalf("stopped=%v err=%v", stopped, err)
	}
	if launch, _, err := m.beginWakeLaunch("a2", nil, nil, nil); err != nil || launch != nil {
		t.Fatalf("a later wake won over Stop: %+v %v", launch, err)
	}
}

func TestStopBeforeLaunchSurvivesDaemonRestart(t *testing.T) {
	m, delivery, _ := newManager(t)
	if err := sessionstate.Terminal(m.Q, "a2", "", "/work"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(m.Q, "a2", "old-session"); err != nil {
		t.Fatal(err)
	}
	delivery.head = &db.Request{ID: 1, Target: "a2"}
	if stopped, err := m.stopStartingWake("a2", "p1"); err != nil || !stopped {
		t.Fatalf("stop: %v %v", stopped, err)
	}
	var sequence int
	var name, path string
	if err := m.Q.QueryRow("PRAGMA database_list").Scan(&sequence, &name, &path); err != nil {
		t.Fatal(err)
	}
	if err := m.Q.(*sql.DB).Close(); err != nil {
		t.Fatal(err)
	}
	board, err := storetest.OpenAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer board.Close()
	m.Q, delivery.q = board, board
	end, err := sessionstate.CurrentEnd(m.Q, "a2")
	if err != nil || end == nil || end.Next != "nothing" || end.Step != "starting" {
		t.Fatalf("recovered: %+v %v", end, err)
	}
	if said := m.stopStartingEnd("a2", *end); said != "the start was stopped" {
		t.Fatal(said)
	}
	row, err := db.GetAgentState(m.Q, "a2")
	if err != nil || !row.Closed() || row.ResumeSession.String != "old-session" {
		t.Fatalf("conversation: %+v %v", row, err)
	}
}

func TestStopWhileRestartClosesKeepsItsProcessProof(t *testing.T) {
	m, _, _ := newManager(t)
	end, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a2", ID: "restart", Step: "ending", Why: "restart", AskedBy: "p1", Next: "resume"}, sessionstate.EndNow)
	if err != nil {
		t.Fatal(err)
	}
	end, err = sessionstate.KeepEndProcess(m.Q, *end, 123, 5, 100, "session", "pane", "resume", "cut")
	if err != nil || end == nil {
		t.Fatalf("proof: %+v %v", end, err)
	}
	m.Typing = heldTyping{}
	if ok, said, err := m.CloseAgent("a2", SessionStatus{}, CloseOpts{Person: true, By: "p1"}); err != nil || !ok {
		t.Fatalf("stop: %v %q %v", ok, said, err)
	}
	current, err := sessionstate.CurrentEnd(m.Q, "a2")
	if err != nil || current == nil || current.Why != "stop" || current.Next != "nothing" || current.PID != 123 || current.ResumeSession != "resume" || current.CutOff != "cut" {
		t.Fatalf("lost proof: %+v %v", current, err)
	}
}

func TestPersonCanStartAfterStopBeforeItSettles(t *testing.T) {
	m, delivery, terminal := newManager(t)
	delivery.waitingMsg, delivery.tookPrompt, terminal.launchOK = "work", true, true
	m.Spawn.(*fakeSpawn).ok = true
	if err := sessionstate.Terminal(m.Q, "a2", "t1", "/work"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(m.Q, "a2", "old-session"); err != nil {
		t.Fatal(err)
	}
	_, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a2", ID: "stop", Step: "starting", Why: "stop", AskedBy: "p1", Next: "nothing"}, sessionstate.EndNow)
	if err != nil {
		t.Fatal(err)
	}
	ok, said, err := m.WakeAgent("a2", WakeOpts{Person: true, Force: true, Warm: true})
	if err != nil || !ok {
		t.Fatalf("start: %v %q %v", ok, said, err)
	}
	if len(terminal.relaunched) != 1 {
		t.Fatalf("starts: %v", terminal.relaunched)
	}
}

func TestPersonCanRestartAfterStopBeforeItSettles(t *testing.T) {
	m, delivery, terminal := newManager(t)
	delivery.waitingMsg, delivery.tookPrompt, terminal.launchOK = "work", true, true
	m.Spawn.(*fakeSpawn).ok = true
	if err := sessionstate.Terminal(m.Q, "a2", "", "/work"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(m.Q, "a2", "old-session"); err != nil {
		t.Fatal(err)
	}
	_, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a2", ID: "stop", Step: "starting", Why: "stop", AskedBy: "p1", Next: "nothing"}, sessionstate.EndNow)
	if err != nil {
		t.Fatal(err)
	}
	ok, said, err := m.RestartAgent("a2", SessionStatus{}, RestartOpts{Person: true, By: "p1"})
	if err != nil || !ok {
		t.Fatalf("restart: %v %q %v", ok, said, err)
	}
	if len(m.Spawn.(*fakeSpawn).startedIn) != 1 {
		t.Fatalf("starts: %v", m.Spawn.(*fakeSpawn).startedIn)
	}
}

func TestLateAttemptCannotTakeANewerWakePrompt(t *testing.T) {
	m, _, _ := newManager(t)
	first := db.WakeLaunch{Agent: "a2", ID: "first"}
	second := db.WakeLaunch{Agent: "a2", ID: "second"}
	firstPath, err := m.writeReservedWakePrompt(first, "old")
	if err != nil {
		t.Fatal(err)
	}
	if _, took := TakePrompt(firstPath); !took {
		t.Fatal("first prompt was not taken")
	}
	secondPath, err := m.writeReservedWakePrompt(second, "new")
	if err != nil {
		t.Fatal(err)
	}
	if _, took := TakePrompt(firstPath); took {
		t.Fatal("late attempt took the newer prompt")
	}
	if text, took := TakePrompt(secondPath); !took || text != "new" {
		t.Fatalf("second prompt=%q took=%v", text, took)
	}
}

func TestReturnWakeLaunchGivesBackOnlyWhatTheStartWrote(t *testing.T) {
	for name, op := range map[string]func(*db.Request) string{"its first prompt": db.WakeOp, "another write": func(r *db.Request) string { return db.NextOp(r) }} {
		t.Run(name, func(t *testing.T) {
			m, _, _ := newManager(t)
			rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "request"})
			if err != nil {
				t.Fatal(err)
			}
			row, err := db.GetRequest(m.Q, rid)
			if err != nil {
				t.Fatal(err)
			}
			if marked, err := db.MarkSent(m.Q, op(row), "", nil); err != nil || !marked {
				t.Fatalf("mark sent: %v %v", marked, err)
			}
			launch := db.WakeLaunch{Agent: "a2", ID: "one", Request: rid, At: 1}
			if kept, err := db.KeepWakeLaunch(m.Q, launch); err != nil || !kept {
				t.Fatalf("keep wake: %v %v", kept, err)
			}
			if err := m.returnWakeLaunch(launch.Agent, launch.ID); err != nil {
				t.Fatal(err)
			}
			if row, err = db.GetRequest(m.Q, rid); err != nil || row.OnItsWay() != (name == "another write") {
				t.Fatalf("request=%+v err=%v", row, err)
			}
		})
	}
}

func TestFinishWakeLaunchRecordsOnlyItsRequestOnce(t *testing.T) {
	m, _, _ := newManager(t)
	request, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "first"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "later"})
	if err != nil {
		t.Fatal(err)
	}
	row, err := db.GetRequest(m.Q, request)
	if err != nil {
		t.Fatal(err)
	}
	launch := reserveWake(t, m, &supervisor.WakeSelection{Request: row})
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "prepared"})
	for attempt := 0; attempt < 2; attempt++ {
		finished, stop, err := m.finishWakeLaunch("a2", launch.ID, "session", "", "")
		if err != nil || stop || finished != (attempt == 0) {
			t.Fatalf("attempt=%d finished=%v stop=%v err=%v", attempt, finished, stop, err)
		}
	}
	first, err := db.GetRequest(m.Q, request)
	if err != nil || !first.TypedAt.Valid || first.TypedSess.String != "session" {
		t.Fatalf("request=%+v err=%v", first, err)
	}
	later, err := db.GetRequest(m.Q, other)
	if err != nil || later.TypedAt.Valid {
		t.Fatalf("later request=%+v err=%v", later, err)
	}
	var count int
	if err := m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent='a2' AND kind='wake'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("wake events=%d err=%v", count, err)
	}
}

func TestWakeFinishRollsBackTypedWhenBoardCommitFails(t *testing.T) {
	m, delivery, _ := newManager(t)
	m.Delivery = failingWakeRecord{Delivery: delivery}
	request, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "work"})
	if err != nil {
		t.Fatal(err)
	}
	launch := db.WakeLaunch{Agent: "a2", ID: "one", Request: request}
	if kept, err := db.KeepWakeLaunch(m.Q, launch); err != nil || !kept {
		t.Fatalf("reserve: %v %v", kept, err)
	}
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "launch"}, db.KV{K: "account", V: "a1"})
	if _, _, err := m.finishWakeLaunch("a2", launch.ID, "session", "", "a1"); err == nil {
		t.Fatal("commit failure was ignored")
	}
	row, err := db.GetRequest(m.Q, request)
	if err != nil || row.TypedAt.Valid {
		t.Fatalf("typed survived rollback: %+v %v", row, err)
	}
	kept, err := db.WakeLaunchOf(m.Q, "a2")
	if err != nil || kept == nil {
		t.Fatalf("reservation lost: %+v %v", kept, err)
	}
}

func TestFinishWakeLaunchKeepsHandoffForNewerStop(t *testing.T) {
	m, _, _ := newManager(t)
	if err := db.SetHandoff(m.Q, "a2", "carried note"); err != nil {
		t.Fatal(err)
	}
	end, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a2", ID: "old", Step: "starting", StepAt: 1, Why: "restart", AskedBy: "p1", Next: "resume"}, sessionstate.EndNow)
	if err != nil || end == nil {
		t.Fatalf("end=%+v err=%v", end, err)
	}
	launch := db.WakeLaunch{Agent: "a2", ID: "wake", At: 1}
	if kept, err := sessionstate.BeginWakeLaunch(m.Q, launch, end); err != nil || !kept {
		t.Fatalf("keep wake: %v %v", kept, err)
	}
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "prepared"})
	_, outcome, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a2", ID: "new", Step: "starting", StepAt: 2, Why: "stop", AskedBy: "p1", Next: "nothing"}, sessionstate.EndNow)
	if err != nil || outcome != sessionstate.EndChanged {
		t.Fatalf("stop=%s err=%v", outcome, err)
	}
	finished, stop, err := m.finishWakeLaunch("a2", "wake", "session", "", "")
	if err != nil || !finished || !stop {
		t.Fatalf("finished=%v stop=%v err=%v", finished, stop, err)
	}
	if record, err := db.GetHandoff(m.Q, "a2"); err != nil || record != "carried note" {
		t.Fatalf("handoff=%q err=%v", record, err)
	}
	current, err := sessionstate.CurrentEnd(m.Q, "a2")
	if err != nil || current == nil || current.Step != "ending" || current.SessionID != "session" {
		t.Fatalf("opened session was not kept: %+v %v", current, err)
	}
}

func TestSettleWakeWithoutPreparedLaunchReturnsRequest(t *testing.T) {
	m, _, tm := newManager(t)
	sessionUp(m, tm)
	rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "request"})
	if err != nil {
		t.Fatal(err)
	}
	row, err := db.GetRequest(m.Q, rid)
	if err != nil {
		t.Fatal(err)
	}
	reserveWake(t, m, &supervisor.WakeSelection{Request: row})
	pending, stop, err := m.settleWakeLaunch("a2")
	if err != nil || pending || stop {
		t.Fatalf("pending=%v stop=%v err=%v", pending, stop, err)
	}
	row, err = db.GetRequest(m.Q, rid)
	if err != nil || row.DeliveredAt.Valid {
		t.Fatalf("request=%+v err=%v", row, err)
	}
}

func TestSettleWakeWithItsOpenSessionFinishesOnce(t *testing.T) {
	m, _, tm := newManager(t)
	sessionUp(m, tm)
	launch := reserveWake(t, m, nil)
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "launch"}, db.KV{K: "resumes", V: "session"}, db.KV{K: "account", V: "a1"})
	for attempt := 0; attempt < 2; attempt++ {
		pending, stop, err := m.settleWakeLaunch("a2")
		if err != nil || pending || stop {
			t.Fatalf("attempt=%d pending=%v stop=%v err=%v", attempt, pending, stop, err)
		}
	}
	var count int
	if err := m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent='a2' AND kind='wake'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("wake events=%d err=%v", count, err)
	}
}

func TestSupersededWakeChecksTheAccountThatLaunchedIt(t *testing.T) {
	m, delivery, terminal := newManager(t)
	sessionUp(m, terminal)
	recorder := &wakeShownRecorder{Delivery: delivery}
	m.Delivery = recorder
	if err := db.SetAccount(m.Q, "a2", "new-account", ""); err != nil {
		t.Fatal(err)
	}
	launch := reserveWake(t, m, nil)
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "old"}, db.KV{K: "resumes", V: "old-session"}, db.KV{K: "account", V: "old-account"})
	prepared(t, m, db.KV{K: "launch", V: "new"})
	if _, _, err := m.settleWakeLaunch("a2"); err != nil {
		t.Fatal(err)
	}
	if recorder.account != "old-account" {
		t.Fatalf("checked account %q", recorder.account)
	}
}

func TestFreshWakeDoesNotUseAnOlderChatSession(t *testing.T) {
	m, _, terminal := newManager(t)
	sessionUp(m, terminal)
	request, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "work"})
	if err != nil {
		t.Fatal(err)
	}
	row, err := db.GetRequest(m.Q, request)
	if err != nil {
		t.Fatal(err)
	}
	launch := reserveWake(t, m, &supervisor.WakeSelection{Request: row})
	if _, err := db.AddEvent(m.Q, "a2", "chat_session", db.KV{K: "launch", V: "old"}, db.KV{K: "session_id", V: "old-session"}, db.KV{K: "account", V: "a1"}); err != nil {
		t.Fatal(err)
	}
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "new"}, db.KV{K: "account", V: "a1"})
	if _, _, err := m.settleWakeLaunch("a2"); err != nil {
		t.Fatal(err)
	}
	row, err = db.GetRequest(m.Q, request)
	if err != nil || row.TypedSess.String == "old-session" {
		t.Fatalf("old session used: %+v %v", row, err)
	}
}

func TestWakeWithoutPreparedAccountStaysReserved(t *testing.T) {
	m, _, terminal := newManager(t)
	sessionUp(m, terminal)
	launch := reserveWake(t, m, nil)
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "old"})
	pending, _, err := m.settleWakeLaunch("a2")
	if err != nil || !pending {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
	kept, err := db.WakeLaunchOf(m.Q, "a2")
	if err != nil || kept == nil || kept.ID != launch.ID {
		t.Fatalf("reservation: %+v %v", kept, err)
	}
}

func TestSettleWakeUsesTheRunnerScreenWhenItsProcessIsRemote(t *testing.T) {
	m, delivery, tm := newManager(t)
	sessionUp(m, tm)
	m.TermRun = nil
	delivery.drawn = true
	if err := sessionstate.Terminal(m.Q, "a2", term.RunnerHandle("runner", "%1"), "/work"); err != nil {
		t.Fatal(err)
	}
	launch := reserveWake(t, m, nil)
	prepared(t, m, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "launch"}, db.KV{K: "account", V: "a1"})
	delivery.screenUnknown = true
	if pending, _, err := m.settleWakeLaunch("a2"); err != nil || !pending {
		t.Fatalf("unreadable screen: pending=%v err=%v", pending, err)
	}
	delivery.screenUnknown = false
	pending, stop, err := m.settleWakeLaunch("a2")
	if err != nil || pending || stop {
		t.Fatalf("pending=%v stop=%v err=%v", pending, stop, err)
	}
	if launch, err := db.WakeLaunchOf(m.Q, "a2"); err != nil || launch != nil {
		t.Fatalf("wake=%+v err=%v", launch, err)
	}
}

// reserveWake reserves a wake of "a2" with what selection picked.
func reserveWake(t *testing.T, m *Manager, selection *supervisor.WakeSelection) *db.WakeLaunch {
	t.Helper()
	launch, _, err := m.beginWakeLaunch("a2", nil, selection, nil)
	if err != nil || launch == nil {
		t.Fatalf("launch=%+v err=%v", launch, err)
	}
	return launch
}

// prepared records that a launch of "a2" was prepared.
func prepared(t *testing.T, m *Manager, values ...db.KV) {
	t.Helper()
	if _, err := db.AddEvent(m.Q, "a2", db.SessionPreparedKind, values...); err != nil {
		t.Fatal(err)
	}
}
