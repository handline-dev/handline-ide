package lifecycle

import (
	"errors"
	"github.com/handline/handline/go/agentctl/verdict"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
)

// A start no machine that is On can take is a wait: it counts toward no stall.
func TestStartForWorkHeldByNoMachineOnIsNoFailedStart(t *testing.T) {
	m, _, _ := newManager(t)
	m.Spawn.(*fakeSpawn).said = macDown.Text()
	m.Agents = fakeAgents{repo: "/repo"}
	sayTo(t, m.Q, "a", "x")
	for range verdict.MaxTries + 1 {
		if said, err := m.StartForWork("a"); err != nil || !strings.HasPrefix(said, "a: waits - "+macDown.Text()) {
			t.Fatalf("%q %v", said, err)
		}
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row != nil && (row.StopTries != 0 || row.State == states.Stalled) {
		t.Fatalf("%+v", row)
	}
}

func TestStartForWorkNeedsARepoARoomAndCountsFailuresUntilItStalls(t *testing.T) {
	m, _, _ := newManager(t)
	sp := m.Spawn.(*fakeSpawn)
	sayTo(t, m.Q, "a", "x")
	if said, _ := m.StartForWork("a"); !strings.Contains(said, "give its workspace a folder") {
		t.Fatal(said)
	}
	m.Agents = fakeAgents{repo: "/repo"}
	if said, err := m.StartForWork("a"); err != nil || !strings.HasPrefix(said, "a: could not be started - spawn said") || strings.Contains(said, "more") {
		t.Fatalf("%q %v", said, err)
	}
	if len(sp.spawned) != 1 || sp.spawned[0] != "a@/repo" || sp.cmds[0] != "why "+StartCause {
		t.Fatalf("a start for waiting work is recorded as a start, not a launch: %v %v", sp.spawned, sp.cmds)
	}
	var told []string
	m.OnStartStall = func(_ db.Q, agent, why string) { told = append(told, agent+": "+why) }
	m.StartForWork("a")
	if len(told) != 0 {
		t.Fatalf("a failure short of the stall tells no one: %v", told)
	}
	m.StartForWork("a")
	row, _ := db.GetAgentState(m.Q, "a")
	if row.State != states.Stalled || row.StopTries != verdict.MaxTries {
		t.Fatalf("three failed starts stall it: %+v", row)
	}
	if said, _ := m.StartForWork("a"); !strings.Contains(said, "not started again - 3 attempts have failed") {
		t.Fatal(said)
	}
	if len(told) != 1 || !strings.HasPrefix(told[0], "a: spawn said") {
		t.Fatalf("the stall is told once, with the reason: %v", told)
	}
	// A start that works clears the streak, and an agent with a worktree starts there, not in a second one.
	_ = sessiontest.Set(m.Q, "b", states.Idle, 0, "")
	_ = sessionstate.Terminal(m.Q, "b", "", "/wt-b")
	rid, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "a", Target: "b", Body: "job", Kind: "task"})
	sp.ok = true
	if said, _ := m.StartForWork("b"); said != "b: started for work waiting - start-in said" || len(sp.startedIn) != 1 || sp.startedIn[0] != "b@/wt-b" {
		t.Fatalf("%q %v", said, sp.startedIn)
	}
	if last := sp.cmds[len(sp.cmds)-1]; last != "hl launch b --why 'start'" {
		t.Fatalf("the start in its worktree records its cause: %q", last)
	}
	var got int64
	if err := m.Q.QueryRow("SELECT json_extract(payload, '$.request_id') FROM events WHERE agent = 'b' AND kind = 'started_for_work'").Scan(&got); err != nil || got != rid {
		t.Fatalf("the event names the work that was waiting: %d %v", got, err)
	}
}

func TestWakeAgentLockedWakesWithoutTakingTheTerminal(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Typing = busyTyping{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	if ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true}); ok || said != TypingElsewhere+"; not waking twice" {
		t.Fatalf("a terminal in use is not typed at: %v %q", ok, said)
	}
	ok, said, err := m.wake("a", WakeOpts{Force: true})
	if err != nil || !ok || said != "relaunched with the wake prompt" || len(tm.relaunched) != 1 {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	// The relaunch typed into the pane marks the worktree trusted too.
	if sp := m.Spawn.(*fakeSpawn); !slices.Equal(sp.trusted, []string{"a@/wt"}) {
		t.Fatalf("trusted %v", sp.trusted)
	}
}

type busyTyping struct{}

func (busyTyping) TakeTerminal(string) (func(), bool) { return nil, false }

func TestStartForWorkHandsSpawnTheRepoExpandedAndResolved(t *testing.T) {
	m, _, _ := newManager(t)
	sp := m.Spawn.(*fakeSpawn)
	home := t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", home)
	sayTo(t, m.Q, "a", "x")
	m.Agents = fakeAgents{repo: "~/code/x"}
	m.StartForWork("a")
	want := realpath(filepath.Join(home, "code", "x"))
	if len(sp.spawned) != 1 || sp.spawned[0] != "a@"+want {
		t.Fatalf("%v, want %s", sp.spawned, want)
	}
}

func TestStartForWorkThatCannotTryTheStartIsNotCountedAgainstTheAgent(t *testing.T) {
	m, _, _ := newManager(t)
	m.Agents = fakeAgents{repo: "/repo"}
	sayTo(t, m.Q, "a", "x")
	m.Spawn.(*fakeSpawn).err = syscall.EMFILE
	for i := 0; i < verdict.MaxTries+1; i++ {
		if _, err := m.StartForWork("a"); !errors.Is(err, syscall.EMFILE) {
			t.Fatalf("the shortage is returned: %v", err)
		}
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if row != nil && (row.State == states.Stalled || row.StopTries != 0) {
		t.Fatalf("a descriptor shortage must not count or stall: %+v", row)
	}
}

// A start only spawns: the stop record's tries end when a session is seen running (db.Started), not when the spawn returned.
func TestAFreshStartLeavesTheTriesToTheSessionSeen(t *testing.T) {
	m, _, _ := newManager(t)
	sp := m.Spawn.(*fakeSpawn)
	m.Agents = fakeAgents{repo: "/repo"}
	sayTo(t, m.Q, "a", "x")
	countFailures(t, m.Q, verdict.MaxTries-1)
	sp.ok = true
	if said, _ := m.StartForWork("a"); !strings.HasPrefix(said, "a: started for work waiting") {
		t.Fatalf("%q", said)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.StopTries != verdict.MaxTries-1 {
		t.Fatalf("a start that only spawned ended the stop: %+v", row)
	}
}

func TestAWakeReservationCarriesItsAccountWhereTheLoadQueryReadsIt(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	// usage.activeSQL counts a reservation by events.account, not by the payload
	var account string
	if err := m.Q.QueryRow("SELECT COALESCE(account, '') FROM events WHERE agent = 'a' AND kind = 'wake_reserved'").Scan(&account); err != nil || account != "resume-acct" {
		t.Fatalf("the reservation's account column: %q %v", account, err)
	}
}

func TestAWakeHoldsItsSlotFromTheMomentItIsDecided(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "a", "wake_reserved"); !ok || p["account"] != "resume-acct" {
		t.Fatalf("a resume reserves the account its session lives on: %v %v", ok, p)
	}
	_ = sessionstate.Terminal(m.Q, "w", "t3", "/wt-w")
	sessiontest.Close(m.Q, "w", "sess-w")
	db.AddEvent(m.Q, "w", "Stop")
	if ok, said, err := m.wake("w", WakeOpts{Force: true, Warm: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "w", "wake_reserved"); !ok || p["account"] != "resume-acct" {
		t.Fatalf("a warm resume reserves the account its session lives on: %v %v", ok, p)
	}
	_ = sessionstate.Terminal(m.Q, "f", "t4", "/wt-f")
	sessiontest.Close(m.Q, "f", "")
	db.AddEvent(m.Q, "f", "Stop")
	if ok, said, err := m.wake("f", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "f", "wake_reserved"); !ok || p["account"] != "room-acct" {
		t.Fatalf("a fresh start reserves where find_room points: %v %v", ok, p)
	}
	_ = sessionstate.Terminal(m.Q, "b", "t2", "/wt-b")
	sessiontest.Close(m.Q, "b", "sess-b")
	db.AddEvent(m.Q, "b", "Stop")
	if ok, said, err := m.wake("b", WakeOpts{Force: true, MovedTo: "other"}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "b", "wake_reserved"); !ok || p["account"] != "other" {
		t.Fatalf("a move holds the slot it moves to: %v %v", ok, p)
	}
}

// fullLaunch: the agent's own account is paused.
type fullLaunch struct{ fakeLaunch }

func (fullLaunch) WakeWait(db.Q, string, *db.AgentState) *WakeWait {
	return &WakeWait{Account: "a", Window: "slot", Slot: true, Paused: true}
}
func (fullLaunch) DescribeWakeWait(w *WakeWait) string { return DescribeWakeWait(w) }
func (fullLaunch) Place(string, map[string]string, Asker) (string, string) {
	return "", "no account can take one more agent"
}

// slowLaunch has a slower-paced account with room.
type slowLaunch struct{ fullLaunch }

func (slowLaunch) Place(string, map[string]string, Asker) (string, string) { return "slow", "" }

func TestAResumeOntoAFullAccountWaitsAndHoldsNothing(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = fullLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	ok, said, err := m.wake("a", WakeOpts{Force: true})
	if err != nil || ok || said != "waiting for a: it is paused; resume it in the app's settings" || len(tm.relaunched) != 0 {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, _, ok, _ := db.LastEvent(m.Q, "a", "wake_reserved"); ok {
		t.Fatal("a wait reserves nothing")
	}
}

func TestARecentlyActiveResumeOntoAFullAccountMovesToWhereAnotherHasRoom(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = slowLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop") // its cache is warm: it still does not wait on a full account while another has a slot
	ok, said, err := m.wake("a", WakeOpts{Force: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["from"] != "a" || p["to"] != "slow" || p["reason"] != "a was paused." {
		t.Fatalf("%v %v", moved, p)
	}
}

// The move is written when the launch on the new account has happened, not when it was decided: a launch that fails has moved nobody.
func TestAMoveThatDoesNotLaunchIsNotRecorded(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, tm.launchOK = "Here is your request.", false
	m.Launch = slowLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	if ok, _, _ := m.wake("a", WakeOpts{Force: true}); ok {
		t.Fatal("the launch was meant to fail")
	}
	if _, _, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved {
		t.Fatal("a move that never launched was recorded")
	}
}

func TestARestartAskedToKeepTheConversationMovesOffAFullAccountWhereAnotherHasRoom(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = slowLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	ok, said, err := m.wake("a", WakeOpts{Force: true, Warm: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["to"] != "slow" {
		t.Fatalf("when a slot frees cannot be told, so it is not waited for past the cache: %v %v", moved, p)
	}
}

// wallLaunch: the agent's own account "a" is at its 5h wall; Place answers dest (why when none).
type wallLaunch struct {
	fakeLaunch
	dest, why string
	left      *map[string]string // what Place was told to leave out, when set
}

func (wallLaunch) WakeWait(db.Q, string, *db.AgentState) *WakeWait {
	return &WakeWait{Account: "a", Pct: 99, Window: "5h"}
}
func (wallLaunch) DescribeWakeWait(w *WakeWait) string { return DescribeWakeWait(w) }
func (l wallLaunch) Place(_ string, ex map[string]string, _ Asker) (string, string) {
	if l.left != nil {
		*l.left = ex
	}
	return l.dest, l.why
}

// planHandoff answers MovePlan and keeps whether the wake asked it as a start.
type planHandoff struct {
	fakeHandoff
	dest, why string
	starting  *bool
	backoff   bool
}

func (h planHandoff) MovePlan(_ db.Q, _, _ string, starting bool) (string, string) {
	*h.starting = starting
	return h.dest, h.why
}
func (h planHandoff) BackingOff(db.Q, string) bool { return h.backoff }

func TestAPersonsStartOnAWalledPinnedAccountResumesWhereThereIsRoom(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	var left map[string]string
	m.Launch = wallLaunch{dest: "b", left: &left}
	var asked bool
	m.Handoff = planHandoff{starting: &asked, backoff: true} // the daemon's own wake would not move; a person's does not ask
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	db.AddEvent(m.Q, "a", "moved_account", db.KV{K: "from", V: "b"}, db.KV{K: "to", V: "a"})
	sessiontest.Close(m.Q, "a", "sess-1")
	if _, err := db.AddEvent(m.Q, "a", "Stop"); err != nil { // its cache lives: no cold repick moves it first
		t.Fatal(err)
	}
	ok, said, err := m.wake("a", WakeOpts{Force: true, Person: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["from"] != "a" || p["to"] != "b" || p["note_written"] != false ||
		p["reason"] != "a's 5-hour window was at 99%. It went to b, where it lasts longest." {
		t.Fatalf("%v %v", moved, p)
	}
	if last := tm.relaunched[len(tm.relaunched)-1]; strings.Contains(last, "--resume") {
		t.Fatalf("a move starts from the handoff, not the old session: %v", tm.relaunched)
	}
	if _, out := left["a"]; !out {
		t.Fatalf("the account the wake found walled is left out of the pick: %v", left)
	}
}

func TestAMoveOfAContextPastTheResumeLimitStartsFresh(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = slowLaunch{}
	m.Handoff = fakeHandoff{ctx: ResumeMaxContext}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	if err := db.SetHandoff(m.Q, "a", "# handoff · a\nwritten by the agent just before the close:\n  next: the review"); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("fresh from the handoff: %v", tm.relaunched)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["resumed"] != false || p["note_written"] != true {
		t.Fatalf("the move says the conversation was not kept, and that the note written at the close went along: %v %v", moved, p)
	}
}

func TestAPersonsStartWithNowhereToGoKeepsTheWallAndSaysWhyItDidNotMove(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = wallLaunch{why: "no account can take one more agent (b: no free slot)"}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	ok, said, err := m.wake("a", WakeOpts{Force: true, Person: true})
	want := DescribeWakeWait(&WakeWait{Account: "a", Pct: 99, Window: "5h"}) + "; not moved: no account can take one more agent (b: no free slot)"
	if err != nil || ok || said != want || len(tm.relaunched) != 0 {
		t.Fatalf("%v %q %v", ok, said, err)
	}
}

func TestADaemonWakeOnAWalledAccountAsksThePlanAsAStart(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	var starting bool
	m.Launch = wallLaunch{}
	m.Handoff = planHandoff{dest: "b", starting: &starting}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	ok, said, err := m.wake("a", WakeOpts{Force: true, Warm: true})
	if err != nil || !ok || !starting {
		t.Fatalf("a warm restart asks the plan as a start, and follows it: %v %q %v %v", ok, said, err, starting)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["to"] != "b" || p["resumed"] != false {
		t.Fatalf("the move says it started fresh: %v %v", moved, p)
	}
	if s, _ := db.GetSwitch(m.Q, "a"); s == nil || s.Phase != db.SwitchStarting || s.To != "b" {
		t.Fatalf("a wake off the wall shows its start: %+v", s)
	}
}

func TestAColdResumeOntoAFullAccountMovesWherePlaceSays(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = slowLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	if err := db.SetAccount(m.Q, "a", "a", "recorded"); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(m.Q, "a", "sess-1") // no activity on record: its cache is cold
	ok, said, err := m.wake("a", WakeOpts{Force: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["from"] != "a" || p["to"] != "slow" {
		t.Fatalf("a cold wake on a full account moves: %v %v", moved, p)
	}
	if _, p, held, _ := db.LastEvent(m.Q, "a", "wake_reserved"); !held || p["account"] != "slow" {
		t.Fatalf("and holds the slot it moved to: %v %v", held, p)
	}
}

func TestAColdWakeUnderTheResumeLimitStartsFresh(t *testing.T) {
	for _, ctx := range []int64{0, ResumeMaxContext - 1} {
		m, d, tm := newManager(t)
		d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
		m.Handoff = fakeHandoff{ctx: ctx}
		_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
		sessiontest.Close(m.Q, "a", "sess-1") // no activity on record: its cache is cold
		if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
			t.Fatalf("%v %q %v", ok, said, err)
		}
		if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
			t.Fatalf("context %d: resumed, not started fresh: %q", ctx, tm.relaunched)
		}
	}
}

// A cold wake takes its record and starts fresh at once: it never waits for, nor asks for, a note.
func TestAColdWakeTakesItsRecordAndStartsAtOnce(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "hi", true, true
	h := &recordingHandoff{fakeHandoff: fakeHandoff{ctx: ResumeMaxContext}}
	m.Handoff = h
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	ok, said, err := m.wake("a", WakeOpts{Force: true})
	if err != nil || !ok || len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("%v %q %v %q", ok, said, err, tm.relaunched)
	}
	if strings.Join(h.calls, ",") != "record" {
		t.Fatalf("the record only: %q", h.calls)
	}
}

// A record a cold wake took is that wake's: a launch that fails clears it, so no later session is handed it as if it had been parked.
func TestARecordAColdWakeTookIsClearedWhenItsLaunchFails(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "hi", true, false
	m.Handoff = &recordingHandoff{fakeHandoff: fakeHandoff{ctx: ResumeMaxContext}, q: m.Q}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if ok, _, _ := m.wake("a", WakeOpts{Force: true}); ok {
		t.Fatal("launched")
	}
	if rec, _ := db.GetHandoff(m.Q, "a"); rec != "" {
		t.Fatalf("the failed launch kept a record no session was handed: %q", rec)
	}
}

// recordingHandoff names the record and note calls in their order; with q, Record keeps a record as the real one does.
type recordingHandoff struct {
	fakeHandoff
	calls []string
	q     db.Q
}

func (h *recordingHandoff) Record(_ db.Q, agent, session string) ([]string, error) {
	h.calls = append(h.calls, "record")
	if h.q != nil {
		return nil, db.SetHandoff(h.q, agent, "record of "+session)
	}
	return nil, nil
}
func (h *recordingHandoff) Archive(_ db.Q, agent, text string) error {
	h.calls = append(h.calls, "archive "+agent+": "+text)
	return nil
}

func TestAColdWakeIsHandedWhatWokeItAsItsFirstPrompt(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Handoff = fakeHandoff{ctx: ResumeMaxContext} // too big to read again
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1") // no activity on record: its cache is cold
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("one fresh launch: %q", tm.relaunched)
	}
	text := d.prompt
	if !strings.HasSuffix(text, "\n\nHere is your request.") {
		t.Fatalf("not left for a first turn spent on the handoff: %q", text)
	}
	if len(d.told) != 1 || d.told[0] != "" {
		t.Fatalf("told once, to the new session: %q", d.told)
	}
}

func TestAColdResumeWithNowhereToGoWaitsForItsSlot(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = fullLaunch{} // every other account is full too
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || ok || said != "waiting for a: it is paused; resume it in the app's settings" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
}

func TestAColdResumeWhoseOwnAccountIsFullOnlyByOlderWaitersDoesNotMoveToItself(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = fullLaunch{} // the account is full, and no other account has a free slot
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if ok, _, err := m.wake("a", WakeOpts{Force: true}); err != nil || ok {
		t.Fatalf("it waits: %v %v", ok, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved {
		t.Fatalf("and is not moved, least of all to the account it is on: %v", p)
	}
}

// headroomLaunch has room on every account, "roomy" the most; asked counts the picks. full has the agent's own account full.
type headroomLaunch struct {
	fakeLaunch
	asked *int
	full  bool
}

func (l headroomLaunch) WakeWait(q db.Q, agent string, row *db.AgentState) *WakeWait {
	if l.full {
		return fullLaunch{}.WakeWait(q, agent, row)
	}
	return nil
}

func (l headroomLaunch) Place(_ string, exclude map[string]string, _ Asker) (string, string) {
	*l.asked++
	if len(exclude) != 0 {
		return "", "the cold pick leaves no account out"
	}
	return "roomy", ""
}

func TestAColdWakeGoesToTheAccountWithTheMostHeadroomStartingFresh(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	asked := 0
	m.Launch = headroomLaunch{asked: &asked, full: true} // its own account is full, and that is not what moves it
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	db.SetAccount(m.Q, "a", "own", "recorded")
	sessiontest.Close(m.Q, "a", "sess-1") // no activity on record: its cache is cold
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["from"] != "own" || p["to"] != "roomy" {
		t.Fatalf("a cold wake moves to the most headroom: %v %v", moved, p)
	}
	if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("carrying its session to another account: %q", tm.relaunched)
	}
	if _, p, held, _ := db.LastEvent(m.Q, "a", "wake_reserved"); !held || p["account"] != "roomy" {
		t.Fatalf("and holds the slot it moved to: %v %v", held, p)
	}
}

func TestAColdWakeOwedAPersonsMoveStartsWhereThePersonPut(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	asked := 0
	m.Launch = headroomLaunch{asked: &asked}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	db.SetAccount(m.Q, "a", "own", "recorded")
	sessiontest.Close(m.Q, "a", "sess-1")
	askOwnersMove(t, m, "move", "picked")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, _, _ := db.LastEvent(m.Q, "a", "moved_account"); p["to"] != "picked" || asked != 0 {
		t.Fatalf("the person's pick holds: %v, asked %d", p, asked)
	}
	if _, p, held, _ := db.LastEvent(m.Q, "a", "wake_reserved"); !held || p["account"] != "picked" {
		t.Fatalf("%v %v", held, p)
	}
}

func TestAColdWakeWhoseOwnAccountHasTheMostHeadroomStays(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	asked := 0
	m.Launch = headroomLaunch{asked: &asked}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	db.SetAccount(m.Q, "a", "roomy", "recorded")
	sessiontest.Close(m.Q, "a", "sess-1")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved || asked != 1 {
		t.Fatalf("not moved: %v %v, asked %d", moved, p, asked)
	}
}

func TestAWakeWhileTheCacheLivesKeepsItsAccount(t *testing.T) {
	for _, warm := range []bool{false, true} {
		m, d, tm := newManager(t)
		d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
		asked := 0
		m.Launch = headroomLaunch{asked: &asked}
		_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
		db.SetAccount(m.Q, "a", "own", "recorded")
		sessiontest.Close(m.Q, "a", "sess-1")
		if !warm {
			_, _ = db.AddEvent(m.Q, "a", "Stop") // its cache lives
		}
		if ok, said, err := m.wake("a", WakeOpts{Force: true, Warm: warm}); err != nil || !ok {
			t.Fatalf("%v %q %v", ok, said, err)
		}
		if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved || asked != 0 {
			t.Fatalf("warm restart %v: not moved: %v %v, asked %d", warm, moved, p, asked)
		}
	}
}

// roomLaunch has room on every account but "full".
type roomLaunch struct{ fakeLaunch }

type changingLaunch struct {
	fakeLaunch
	beforeCommand func()
}

func (l changingLaunch) CommandFor(agent, account, why, by string) (string, error) {
	if l.beforeCommand != nil {
		l.beforeCommand()
	}
	return l.fakeLaunch.CommandFor(agent, account, why, by)
}

func TestAStartThatLosesItsEndReleasesItsReservation(t *testing.T) {
	for _, when := range []string{"before mark", "failed launch"} {
		t.Run(when, func(t *testing.T) {
			m, d, terminal := newManager(t)
			d.waitingMsg, d.tookPrompt = "work", true
			check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
			check(sessiontest.Close(m.Q, "a", "sess-1"))
			_, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a", ID: "end", Step: "starting", StepAt: m.now(), Why: "restart", AskedBy: "p1", Next: "fresh", Start: `{"by":"p1","fresh":true}`}, sessionstate.EndNow)
			if err != nil {
				t.Fatal(err)
			}
			stop := func() {
				_, outcome, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a", ID: "stop", Step: "starting", StepAt: m.now(), Why: "stop", AskedBy: "p1", Next: "nothing"}, sessionstate.EndNow)
				if err != nil || outcome != sessionstate.EndChanged {
					t.Fatalf("stop: %s %v", outcome, err)
				}
			}
			if when == "before mark" {
				m.Launch = changingLaunch{beforeCommand: stop}
			} else {
				terminal.onRelaunch = stop
				terminal.notTaken = "did not start"
			}
			if ok, _, err := m.wake("a", WakeOpts{Force: true}); err != nil || ok {
				t.Fatalf("wake: %v %v", ok, err)
			}
			var reserved, dropped, failed int
			if err := m.Q.QueryRow(`SELECT COUNT(*) FILTER (WHERE kind='wake_reserved'), COUNT(*) FILTER (WHERE kind='wake_dropped'), COUNT(*) FILTER (WHERE kind='wake_failed') FROM events WHERE agent='a'`).Scan(&reserved, &dropped, &failed); err != nil {
				t.Fatal(err)
			}
			if reserved != 1 || dropped != 1 || failed != 0 {
				t.Fatalf("reserved=%d dropped=%d failed=%d", reserved, dropped, failed)
			}
			end, err := sessionstate.CurrentEnd(m.Q, "a")
			if err != nil || end == nil || end.Next != "nothing" {
				t.Fatalf("newer stop: %+v %v", end, err)
			}
		})
	}
}

func (roomLaunch) CanChoose(_, acct string) Verdict {
	if acct == "full" {
		return Verdict{Why: "has no free slot"}
	}
	return Verdict{OK: true}
}

func TestAClosedAgentMovedByHandStartsFreshOnTheNewAccountOnce(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = roomLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	askOwnersMove(t, m, "move", "full")
	ok, said, err := m.wake("a", WakeOpts{Force: true})
	if err != nil || ok || said != "full has no free slot - waiting to start a there (moved by the owner)" || len(tm.relaunched) != 0 {
		t.Fatalf("a destination with no room waits: %v %q %v", ok, said, err)
	}
	askOwnersMove(t, m, "new", "beta")
	tm.launchOK = false
	if ok, _, err := m.wake("a", WakeOpts{Force: true}); err != nil || ok {
		t.Fatalf("a launch that fails: %v %v", ok, err)
	}
	tm.launchOK = true
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["to"] != "beta" || p["trigger"] != "forced" || p["resumed"] != false {
		t.Fatalf("the move is on the record, started fresh: %v %v", moved, p)
	}
	var n int
	m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a' AND kind = 'moved_account'").Scan(&n)
	if n != 1 {
		t.Fatalf("once across the retry, not %d times", n)
	}
	if _, p, held, _ := db.LastEvent(m.Q, "a", "wake_reserved"); !held || p["account"] != "beta" {
		t.Fatalf("it starts on the account it was moved to: %v %v", held, p)
	}
	if last := tm.relaunched[len(tm.relaunched)-1]; strings.Contains(last, "--resume") {
		t.Fatalf("a move starts from the handoff, not the old session: %v", tm.relaunched)
	}
	sessiontest.Close(m.Q, "a", "sess-2")
	row, _ := db.GetAgentState(m.Q, "a")
	if m.moveOwed("a", row) != nil {
		t.Fatal("the wake used the move up: the next one picks as usual")
	} // A session that comes up with no wake recorded (a trust screen, a hand relaunch) and is closed again: the move was for the close
	// before.
	end, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a", ID: "later", Step: "starting", StepAt: m.now(), Why: "forced", AskedBy: "the owner", Next: "fresh", NextAccount: "beta"}, sessionstate.EndNow)
	if err != nil || end == nil {
		t.Fatalf("new end: %+v %v", end, err)
	}
	_ = sessionstate.Up(m.Q, "a")
	if _, err := sessionstate.CompleteEndStart(m.Q, "a", end, m.now(), nil, ""); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(m.Q, "a", "sess-3")
	m.Q.Exec("UPDATE agent_state SET closed_at = closed_at + 5 WHERE agent = 'a'")
	row, _ = db.GetAgentState(m.Q, "a")
	if m.moveOwed("a", row) != nil {
		t.Fatal("a close after the move voids it")
	}
	// The daemon's move off a blocked login says so, not that a person moved it.
	if _, _, err := sessionstate.AskEnd(m.Q, sessionstate.End{Agent: "a", ID: "login", Step: "starting", StepAt: m.now(), Why: "login", AskedBy: "daemon", Next: "fresh", NextAccount: "beta"}, sessionstate.EndNow); err != nil {
		t.Fatal(err)
	}
	if at, wait := m.wakeAccount("a", row, "", start{}, WakeOpts{}); wait != "" || at.move == nil || at.move.trigger != "login" || at.move.why != "Your login expired" {
		t.Fatalf("%+v %q", at.move, wait)
	}
}

// lateObserve lists the agent's session only once a launch has been typed, as a resume that is still booting when the wait ends.
type lateObserve struct {
	tm  *fakeTerm
	pid int
}

func (l lateObserve) LiveSessions() (map[string]int, bool) {
	if len(l.tm.relaunched) == 0 {
		return map[string]int{}, true
	}
	return map[string]int{"a": l.pid}, true
}

func TestAResumeThatComesUpAfterTheWaitIsNotLaunchedOverFresh(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", false, false
	m.Observe, m.TermRun = lateObserve{tm, 77}, &fakeTermRun{pid: 77, status: "idle"}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true})
	if !ok || len(tm.relaunched) != 1 {
		t.Fatalf("%v %q launches %v", ok, said, tm.relaunched)
	}
}

func TestARelaunchIsToldAsALaunchOnceItsLineIsTyped(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	var told []string
	m.OnLaunch = func(agent string) {
		if _, _, ok, _ := db.LastEvent(m.Q, agent, "launching"); !ok {
			t.Error("told before the launching event was recorded")
		}
		told = append(told, agent)
	}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(told) != 1 || told[0] != "a" {
		t.Fatalf("told %q", told)
	}
}

// firstTurn is a terminal host where a launch typed at a shell draws a session that is mid-turn until done closes: the turn a woken
// session runs on its wake prompt.
type firstTurn struct {
	mu       sync.Mutex
	launched map[string]bool
	done     chan struct{}
}

func (*firstTurn) Name() string                   { return "fake" }
func (*firstTurn) Available() bool                { return true }
func (*firstTurn) ListTerminals() map[string]bool { return map[string]bool{"t1": true, "t2": true} }
func (f *firstTurn) ReadScreen(handle string, _ int) *term.Screen {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.launched[handle] {
		return &term.Screen{Tail: []string{"~/work $ "}, Source: "screen"}
	}
	rule := strings.Repeat("─", 60)
	return &term.Screen{Tail: []string{"✻ Working… (esc to interrupt)", rule, "│ > │", rule}, Source: "screen"}
}
func (f *firstTurn) Send(handle, _ string, enter bool) (bool, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if enter {
		f.launched[handle] = true
	}
	return true, ""
}
func (f *firstTurn) WaitIdle(string, int, func([]string) bool) bool { <-f.done; return true }

func (*firstTurn) CreateTerminal(string, string, string, string) (string, string) { return "", "" }
func (*firstTurn) CloseTerminal(string, bool) (bool, string)                      { return true, "" }
func (*firstTurn) RespawnTerminal(string) (bool, string)                          { return true, "" }

// hostRelaunch is fakeTerm with the real Relaunch, over a host of the test's own.
type hostRelaunch struct {
	*fakeTerm
	t *term.Term
}

func (h hostRelaunch) Relaunch(handle, cmd string, started func() bool) (bool, string) {
	return h.t.Relaunch(handle, cmd, started)
}

func TestASecondClosedAgentIsWokenWhileTheFirstOnesFirstTurnRuns(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt = "Here is your request.", true
	host := &firstTurn{launched: map[string]bool{}, done: make(chan struct{})}
	defer close(host.done)
	tt := term.New(host, claudecode.ScreenFor)
	tt.Sleep = func(time.Duration) {}
	m.Term = hostRelaunch{tm, tt}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt/a")
	_ = sessionstate.Terminal(m.Q, "b", "t2", "/wt/b")
	sessiontest.Close(m.Q, "a", "sess-a")
	sessiontest.Close(m.Q, "b", "sess-b")
	woke := make(chan string, 2)
	go func() {
		for _, agent := range []string{"a", "b"} {
			if ok, said, err := m.wake(agent, WakeOpts{Force: true}); !ok || err != nil {
				woke <- agent + ": " + said
				return
			}
			woke <- agent
		}
	}()
	for _, want := range []string{"a", "b"} {
		select {
		case got := <-woke:
			if got != want {
				t.Fatalf("woke %q, want %q", got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s's wake waited on a first turn", want)
		}
	}
	if len(d.told) != 2 {
		t.Fatalf("each told once: %q", d.told)
	}
}

// tryTyping is the terminal lock as it is: whoever holds it, nobody else gets it until it is released.
type tryTyping struct{ mu sync.Mutex }

func (l *tryTyping) TakeTerminal(string) (func(), bool) {
	if !l.mu.TryLock() {
		return nil, false
	}
	return l.mu.Unlock, true
}

// slowSpawn opens a terminal whose session is slow to come up: StartIn waits on up, then says no session ran in time.
type slowSpawn struct {
	fakeSpawn
	q      db.Q
	up     chan struct{}
	mu     sync.Mutex
	opened []string
}

func (s *slowSpawn) StartIn(agent, wt, _ string) (bool, string, error) {
	s.mu.Lock()
	handle := "%" + strconv.Itoa(len(s.opened)+1)
	s.opened = append(s.opened, handle)
	s.mu.Unlock()
	_ = sessionstate.Terminal(s.q, agent, handle, wt)
	<-s.up
	return false, agent + ": started in " + wt + " (terminal " + handle + ")\n  but no session is running in it after 20s", nil
}

// Seen live: every message waiting for a closed agent asked for a start while the first one's session was still coming up, each opened a
// terminal of its own, and three slow starts stalled an agent that came up after all.
func TestASlowStartOpensOneTerminalWhoeverElseAsksMeanwhile(t *testing.T) {
	m, _, _ := newManager(t)
	m.Agents = fakeAgents{repo: "/repo"}
	sp := &slowSpawn{q: m.Q, up: make(chan struct{})}
	m.Spawn, m.Typing = sp, &tryTyping{}
	sayTo(t, m.Q, "a", "x")
	_ = sessiontest.Set(m.Q, "a", states.Idle, 0, "")
	_ = sessionstate.Terminal(m.Q, "a", "", "/wt-a")
	first := make(chan string)
	go func() { said, _ := m.StartForWork("a"); first <- said }()
	for {
		sp.mu.Lock()
		n := len(sp.opened)
		sp.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	for range 2 {
		if said, _ := m.StartForWork("a"); said != "a: a start or wake is under way - not starting twice" {
			t.Fatalf("a second start while the first comes up: %q", said)
		}
	}
	close(sp.up)
	<-first
	if said, _ := m.StartForWork("a"); said != "a: started already - not starting twice" {
		t.Fatalf("a start after the first opened its terminal: %q", said)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if len(sp.opened) != 1 || row.State == states.Stalled || row.StopTries != 1 {
		t.Fatalf("one terminal and no stall: %v %+v", sp.opened, row)
	}
}

// A recorded worktree that is gone is not made again under the agent's name: the start is a spawn, which takes a desk from the pool.
func TestAGoneWorktreeStartsInADeskFromThePool(t *testing.T) {
	m, _, _ := newManager(t)
	sp := m.Spawn.(*fakeSpawn)
	m.Agents = fakeAgents{repo: "/repo"}
	sayTo(t, m.Q, "a", "x")
	_ = sessionstate.Terminal(m.Q, "a", "", "/wt-a")
	sp.gone, sp.ok = map[string]bool{"/wt-a": true}, true
	if said, _ := m.StartForWork("a"); !strings.HasPrefix(said, "a: started for work waiting") || len(sp.startedIn) != 0 || len(sp.spawned) != 1 {
		t.Fatalf("spawned, not started in the gone worktree: %q %v %v", said, sp.startedIn, sp.spawned)
	}
}

func TestTheLoadHoldsTheDaemonsOwnStartsButNotAPersons(t *testing.T) {
	m, _, _ := newManager(t)
	m.LoadHeld = func(string) hold.List { return loadHold() }
	m.Agents = fakeAgents{repo: "/repo"}
	sp := m.Spawn.(*fakeSpawn)
	sayTo(t, m.Q, "a", "x")
	if said, _ := m.StartForWork("a"); !strings.Contains(said, "a: not started - Waiting: the machine load is high") || len(sp.spawned) != 0 {
		t.Fatalf("a start for work went past the load: %q %v", said, sp.spawned)
	}
	_ = sessionstate.Terminal(m.Q, "b", "t1", "/wt")
	sessiontest.Close(m.Q, "b", "sess-1")
	_ = sessiontest.Set(m.Q, "b", states.Idle, 0, "")
	sayTo(t, m.Q, "b", "hi")
	if ok, said, _ := m.WakeAgent("b", WakeOpts{}); ok || !strings.Contains(said, "the machine load is high") {
		t.Fatalf("the daemon's wake went past the load: %v %q", ok, said)
	}
	if row, _ := db.GetAgentState(m.Q, "b"); row.StopTries != 0 {
		t.Fatalf("a held wake counted as a failure: %d", row.StopTries)
	}
	for _, o := range []WakeOpts{{Person: true}, {Force: true}} {
		if _, said, _ := m.WakeAgent("b", o); strings.Contains(said, "the machine load is high") {
			t.Fatalf("%+v: a person's wake or a restart was held: %q", o, said)
		}
	}
}

// The harbor case: closed at 23:07, the founder's message at 23:11, and every wake held by the machine's load until 23:26. A person's
// message is never held: the start or wake for it goes, and the pass is recorded once for that message.
func TestTheLoadNeverHoldsAPersonsMessage(t *testing.T) {
	m, d, _ := newManager(t)
	m.LoadHeld = func(string) hold.List { return loadHold() }
	m.Agents = fakeAgents{repo: "/repo"}
	sp := m.Spawn.(*fakeSpawn)
	passes := func(agent string) int {
		var n int
		if err := m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND kind = 'load_limit_passed'", agent).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	d.head = &db.Request{ID: 7, TS: m.now(), Requester: "lead", Target: "harbor"}
	if said, _ := m.StartForWork("harbor"); !strings.Contains(said, "not started - Waiting: the machine load is high") || passes("harbor") != 0 {
		t.Fatalf("an agent's message went past the load: %q", said)
	}
	d.head = &db.Request{ID: 8, TS: m.now(), Requester: actor.OwnerKey, Target: "harbor"}
	for range 2 {
		if said, _ := m.StartForWork("harbor"); strings.Contains(said, "the machine load is high") {
			t.Fatalf("the founder's message was held: %q", said)
		}
	}
	if passes("harbor") != 1 || len(sp.spawned)+len(sp.startedIn) == 0 {
		t.Fatalf("one pass for one message, and a start: %d %v %v", passes("harbor"), sp.spawned, sp.startedIn)
	}
	d.head = &db.Request{ID: 10, TS: m.now(), Requester: actor.OwnerKey, Target: "harbor"}
	if m.StartForWork("harbor"); passes("harbor") != 2 {
		t.Fatalf("the next message is a pass of its own: %d", passes("harbor"))
	}
	_ = sessionstate.Terminal(m.Q, "b", "t1", "/wt")
	sessiontest.Close(m.Q, "b", "sess-1")
	_ = sessiontest.Set(m.Q, "b", states.Idle, 0, "")
	d.head = &db.Request{ID: 9, TS: m.now(), Requester: actor.OwnerKey, Target: "b"}
	if _, said, _ := m.WakeAgent("b", WakeOpts{}); strings.Contains(said, "the machine load is high") || passes("b") != 1 {
		t.Fatalf("the daemon's wake for the founder's message was held: %q", said)
	}
}

// The harbor case again (10-26): the founder's message is a say, which is never the head of the queue, so the pass above never saw it
// and every wake was held for 13 minutes. A say from the founder that the agent has not been shown is a person's message too.
func TestTheLoadNeverHoldsTheFoundersSay(t *testing.T) {
	m, _, _ := newManager(t)
	m.LoadHeld = func(string) hold.List { return loadHold() }
	_ = sessionstate.Terminal(m.Q, "harbor", "t1", "/wt")
	sessiontest.Close(m.Q, "harbor", "sess-1")
	_ = sessiontest.Set(m.Q, "harbor", states.Idle, 0, "")
	if _, err := db.AddRequest(m.Q, db.NewRequest{Requester: "lead", Target: "harbor", Body: "fyi", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	if _, said, _ := m.WakeAgent("harbor", WakeOpts{}); !strings.Contains(said, "the machine load is high") {
		t.Fatalf("an agent's say went past the load: %q", said)
	}
	if _, err := db.AddRequest(m.Q, db.NewRequest{Requester: actor.OwnerKey, Target: "harbor", Body: "can the corners be rounder?", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	if _, said, _ := m.WakeAgent("harbor", WakeOpts{}); strings.Contains(said, "the machine load is high") {
		t.Fatalf("the daemon's wake for the founder's say was held: %q", said)
	}
}

// The founder's message to an agent closed while its machine is at its CPU limit: the wake passed the hold, then marked the message
// delivered, so the machine asked as the terminal opened saw no person's message and refused. The pass is given to the machine's hold too.
func TestAFoundersMessageCarriesItsPassToTheMachine(t *testing.T) {
	m, _, _ := newManager(t)
	why := macBusy
	m.LoadHeld = func(string) hold.List { return one(why) }
	var passed []string
	m.PassLoad = func(agent string) { passed = append(passed, agent) }
	if err := sessionstate.Terminal(m.Q, "designer", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(m.Q, "designer", "sess-1"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Set(m.Q, "designer", states.Idle, 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddRequest(m.Q, db.NewRequest{Requester: "lead", Target: "designer", Body: "fyi", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.WakeAgent("designer", WakeOpts{}); err != nil {
		t.Fatal(err)
	}
	if len(passed) != 0 {
		t.Fatalf("an agent's say passed the machine: %v", passed)
	}
	if _, err := db.AddRequest(m.Q, db.NewRequest{Requester: actor.OwnerKey, Target: "designer", Body: "look at this", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.WakeAgent("designer", WakeOpts{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(passed, []string{"designer"}) {
		t.Fatalf("the founder's message did not pass the machine: %v", passed)
	}
	passed, why = nil, macDown
	if _, _, err := m.WakeAgent("designer", WakeOpts{}); err != nil {
		t.Fatal(err)
	}
	if len(passed) != 0 {
		t.Fatalf("a machine that cannot run it was passed: %v", passed)
	}
}

// handline.architect (10-26): asked for its handoff note at 21:25, it wrote it and was closed idle at 21:27 before the handoff went on;
// the founder's message at 21:31 woke it by resuming that same session, which answered in the old conversation. A wake while the handoff
// waits is the handoff's new session, with the message as its first prompt.
func TestAWakeDuringAHandoffStartsTheNewSessionNotTheOldOne(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "테스트.", true, true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if err := db.MarkNoteWait(m.Q, "a", "context", m.now()); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.wake("a", WakeOpts{Person: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("the old session was resumed: %q", tm.relaunched)
	}
	text := d.prompt
	if !strings.HasSuffix(text, "\n\n테스트.") {
		t.Fatalf("the message is not the new session's first prompt: %q", text)
	}
	if _, _, kept, _ := db.NoteWait(m.Q, "a"); kept {
		t.Fatal("the handoff still waits after its new session started")
	}
}

func TestFreshWakeNamesCurrentTaskAlreadyGivenToTheOldSession(t *testing.T) {
	m, d, tm := newManager(t)
	d.tookPrompt, tm.launchOK = true, true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	tid, err := db.NewTask(m.Q, "next work", "a", "b", 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetTaskQueued(m.Q, tid, "b"); err != nil {
		t.Fatal(err)
	}
	rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "b", Target: "a", Body: "next work", Kind: "task"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.LinkRequest(m.Q, tid, rid); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Q.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", rid); err != nil {
		t.Fatal(err)
	}
	const held = true
	if err := db.SetCurrentTask(m.Q, "a", tid, held); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkNoteWait(m.Q, "a", "context", m.now()); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.wake("a", WakeOpts{Person: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	text := d.prompt
	if strings.Count(text, "(next work) is yours now and was already given to you: start it") != 1 {
		t.Fatalf("fresh prompt: %q", text)
	}
	const fresh = false
	prompt, err := m.WakePrompt("a", fresh, WakePromptIn{WasClosed: true, Waiting: "next work", WaitingRequest: rid})
	if err != nil || strings.Contains(prompt, "was already given to you") {
		t.Fatalf("task delivered in the first prompt was named twice: %q, %v", prompt, err)
	}
	say, err := db.AddRequest(m.Q, db.NewRequest{Requester: "b", Target: "a", Body: "a comment", Kind: "say"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.LinkRequest(m.Q, tid, say); err != nil {
		t.Fatal(err)
	}
	prompt, err = m.WakePrompt("a", fresh, WakePromptIn{WasClosed: true, Waiting: "a comment", WaitingRequest: say})
	if err != nil || !strings.Contains(prompt, "(next work) is yours now") {
		t.Fatalf("a linked comment hid current work: %q, %v", prompt, err)
	}
	if _, err := db.AddEvent(m.Q, "a", "task_resume_notice", db.KV{K: "task_id", V: tid}, db.KV{K: "request_id", V: say}); err != nil {
		t.Fatal(err)
	}
	prompt, err = m.WakePrompt("a", fresh, WakePromptIn{WasClosed: true, Waiting: "task reminder", WaitingRequest: say})
	if err != nil || strings.Contains(prompt, "was already given to you") {
		t.Fatalf("task reminder was repeated: %q, %v", prompt, err)
	}
	resumed, err := m.WakePrompt("a", !fresh, WakePromptIn{})
	if err != nil || strings.Contains(resumed, "was already given to you") {
		t.Fatalf("resumed session got an extra line: %q, %v", resumed, err)
	}
}

// handline.architect (10-27): closed while its context handoff waited for the note, woken 1h40m later, it resumed the 441k session
// that had already hit the limit, three times. A close after the wait began is never resumed, however late the wake.
func TestAWakeLongAfterACloseDuringAHandoffStillStartsFresh(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "테스트.", true, true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	if err := db.MarkNoteWait(m.Q, "a", "context", m.now()-2*db.NoteWaitStaleS); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(m.Q, "a", "sess-1")
	m.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", m.now()-2*db.NoteWaitStaleS+60) // closed a minute into the wait
	if ok, said, err := m.wake("a", WakeOpts{Person: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("the old session was resumed: %q", tm.relaunched)
	}
}

// A note-wait mark left behind by a handoff that never went on is not owed by an ordinary close long after it: that wake resumes.
func TestAWakeAfterAnOrdinaryCloseResumesPastAStaleNoteWaitMark(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "테스트.", true, true
	m.Handoff = fakeHandoff{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	if err := db.MarkNoteWait(m.Q, "a", "context", m.now()-3*86400); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(m.Q, "a", "sess-1")
	_, _ = db.AddEvent(m.Q, "a", "Stop") // its cache lives
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || !strings.HasSuffix(tm.relaunched[0], "-- --resume sess-1") {
		t.Fatalf("the conversation was not resumed: %q", tm.relaunched)
	}
}

// The load holds new work; a wake that carries on a handoff goes. A plain idle close keeps a handoff record too, so the record is no sign of one.
func TestTheLoadDoesNotHoldTheWakeThatCompletesAHandoff(t *testing.T) {
	const held = "the machine load is high"
	setup := func() (*Manager, *fakeTerm) {
		m, d, tm := newManager(t)
		m.LoadHeld = func(string) hold.List { return loadHold() }
		d.waitingMsg, d.tookPrompt, tm.launchOK = "hi", true, true
		sessionUp(m, tm)
		_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
		return m, tm
	}
	wake := func(m *Manager) string {
		_, said, _ := m.WakeAgent("a", WakeOpts{})
		return said
	}
	m, _ := setup()
	if ok, _, _ := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); !ok {
		t.Fatal("not closed")
	}
	if said := wake(m); !strings.Contains(said, held) {
		t.Fatalf("an ordinary idle close went past the load: %q", said)
	}
	m, _ = setup()
	db.MarkNoteWait(m.Q, "a", "context", m.now())
	_, _, _ = m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{})
	if said := wake(m); strings.Contains(said, held) {
		t.Fatalf("the wake of a close during a handoff's note wait was held: %q", said)
	}
	m, _ = setup()
	_, _, _ = m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{})
	if err := db.FinishedHandoff(m.Q, "h1", "a", "sess-1", "context", m.now()+60, "done", ""); err != nil {
		t.Fatal(err)
	}
	_ = sessiontest.Set(m.Q, "a", states.Parked, m.now(), "handoff")
	if said := wake(m); strings.Contains(said, held) {
		t.Fatalf("the park a completed handoff left was held: %q", said)
	}
	m, _ = setup()
	if err := db.FinishedHandoff(m.Q, "h1", "a", "sess-1", "context", m.now()+60, "done", ""); err != nil {
		t.Fatal(err)
	}
	m.Q.Exec("UPDATE handoff SET updated = ? WHERE id = 'h1'", m.now()-3*86400)
	_, _, _ = m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{})
	_ = sessiontest.Set(m.Q, "a", states.Parked, m.now(), "idle")
	if said := wake(m); !strings.Contains(said, held) {
		t.Fatalf("a park long after an old released handoff went past the load: %q", said)
	}
}

// A session closed with its context at the agent's limit starts fresh with the handoff; under the limit it is resumed.
func TestAWakeAfterACloseOverTheContextLimitStartsFresh(t *testing.T) {
	for _, full := range []bool{true, false} {
		m, d, tm := newManager(t)
		d.waitingMsg, d.tookPrompt, tm.launchOK = "hi", true, true
		m.Handoff = fakeHandoff{full: full}
		_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
		sessiontest.Close(m.Q, "a", "sess-1")
		_, _ = db.AddEvent(m.Q, "a", "Stop") // its cache lives
		if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
			t.Fatalf("%v %q %v", ok, said, err)
		}
		if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") == full {
			t.Fatalf("full=%v: wrong launch: %q", full, tm.relaunched)
		}
	}
}

// A start whose resume is dropped (a full context) goes at once, as a resume does.
func TestAFreshWakeGoesAtOnce(t *testing.T) {
	for _, full := range []bool{true, false} {
		m, d, tm := newManager(t)
		d.waitingMsg, d.tookPrompt, tm.launchOK = "hi", true, true
		h := &recordingHandoff{fakeHandoff: fakeHandoff{full: full}}
		m.Handoff = h
		_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
		sessiontest.Close(m.Q, "a", "sess-1")
		_, _ = db.AddEvent(m.Q, "a", "Stop") // its cache lives
		ok, said, err := m.wake("a", WakeOpts{Force: true})
		if err != nil || !ok || len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") != !full {
			t.Fatalf("full=%v: %v %q %v %q", full, ok, said, err, tm.relaunched)
		}
	}
}

// A wake no machine that is On can take lets its account slot go (wake_dropped answers a waiting start) and counts no failure.
func TestAWakeHeldByNoMachineOnDropsItsSlot(t *testing.T) {
	m, d, _ := newManager(t)
	d.waitingMsg, d.tookPrompt = "hi", true
	m.Spawn.(*fakeSpawn).said = macDown.Text()
	_ = sessionstate.Terminal(m.Q, "a", "", "/wt")
	_ = sessiontest.Close(m.Q, "a", "sess-1")
	if ok, said, _ := m.wake("a", WakeOpts{Force: true}); ok || !strings.Contains(said, macDown.Text()) {
		t.Fatalf("%v %q", ok, said)
	}
	var dropped, failed int
	_ = m.Q.QueryRow("SELECT COUNT(*) FILTER (WHERE kind = 'wake_dropped'), COUNT(*) FILTER (WHERE kind = 'wake_failed') FROM events WHERE agent = 'a'").
		Scan(&dropped, &failed)
	if row, _ := db.GetAgentState(m.Q, "a"); dropped != 1 || failed != 0 || row.StopTries != 0 {
		t.Fatalf("dropped %d, failed %d, %+v", dropped, failed, row)
	}
}

// A wake that goes past its machine's CPU limit passes the launch too; a launch the limit still refuses is a wait: one try, no fresh
// fallback over the resume, and no failure counted.
func TestAWakeRefusedForCPULoadWaits(t *testing.T) {
	m, d, _ := newManager(t)
	d.waitingMsg, d.tookPrompt = "hi", true
	busy := macBusy.Text()
	var passed []string
	m.LoadHeld = func(string) hold.List { return one(macBusy) }
	m.PassLoad = func(agent string) { passed = append(passed, agent) }
	sp := m.Spawn.(*fakeSpawn)
	sp.said = busy
	_ = sessionstate.Terminal(m.Q, "a", "", "/wt")
	_ = sessiontest.Close(m.Q, "a", "sess-1")
	for i := range verdict.MaxTries + 1 {
		if ok, said, _ := m.wake("a", WakeOpts{Force: true, Person: true}); ok || said != busy || len(sp.startedIn) != i+1 || len(passed) != i+1 {
			t.Fatalf("%v %q, starts %d, passed %d", ok, said, len(sp.startedIn), len(passed))
		}
	}
	var failed int
	_ = m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a' AND kind = 'wake_failed'").Scan(&failed)
	if row, _ := db.GetAgentState(m.Q, "a"); failed != 0 || row.StopTries != 0 || row.State == states.Stalled {
		t.Fatalf("failed %d, %+v", failed, row)
	}
	n := len(passed)
	if _, _, _ = m.wake("a", WakeOpts{Force: true}); len(passed) != n {
		t.Fatal("an agent's forced wake went past the CPU limit")
	}
	d.head = &db.Request{ID: 9, TS: m.now(), Requester: actor.OwnerKey, Target: "a"}
	if _, _, _ = m.wake("a", WakeOpts{}); len(passed) != n+1 {
		t.Fatal("the daemon's wake for the founder's message did not pass the launch")
	}
	m.LoadHeld = func(string) hold.List { return nil }
	if _, _, _ = m.wake("a", WakeOpts{Person: true}); len(passed) != n+2 {
		t.Fatal("a person's wake passed only while the load read over the limit, which may rise by the launch")
	}
}

// Nothing waiting for it: a full session is not woken to start fresh.
func TestAClosedFullSessionIsNotWokenForNothing(t *testing.T) {
	m, d, tm := newManager(t)
	d.tookPrompt, tm.launchOK = true, true
	m.Handoff = fakeHandoff{full: true}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if ok, _, _ := m.wake("a", WakeOpts{}); ok || len(tm.relaunched) != 0 {
		t.Fatalf("woke with nothing waiting: %q", tm.relaunched)
	}
}

// A wake for a message is new work: the load holds it though its session was full. The held wake leaves the session as it was, so it
// starts fresh once the load lets it go.
func TestAWakeOfAFullSessionIsStillHeldByTheLoad(t *testing.T) {
	m, d, tm := newManager(t)
	m.LoadHeld = func(string) hold.List { return loadHold() }
	d.waitingMsg, d.tookPrompt, tm.launchOK = "hi", true, true
	m.Handoff = fakeHandoff{full: true}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	_, said, _ := m.WakeAgent("a", WakeOpts{})
	if !strings.Contains(said, "the machine load is high") || len(tm.relaunched) != 0 {
		t.Fatalf("not held: %q %q", said, tm.relaunched)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.ResumeSession.String != "sess-1" {
		t.Fatalf("the held wake let go of the session: %q", row.ResumeSession.String)
	}
}

// The founder's pause holds the daemon's own starts like the load, and lets a person's message go with no load pass recorded.
func TestThePauseHoldsAnAgentsMessageButNotAPersonsAndRecordsNoLoadPass(t *testing.T) {
	m, d, _ := newManager(t)
	m.LoadHeld = func(string) hold.List { return one(pausedOpen) }
	m.Agents = fakeAgents{repo: "/repo"}
	sp := m.Spawn.(*fakeSpawn)
	d.head = &db.Request{ID: 7, TS: m.now(), Requester: "lead", Target: "harbor"}
	if said, _ := m.StartForWork("harbor"); !strings.Contains(said, "new work is paused") || len(sp.spawned)+len(sp.startedIn) != 0 {
		t.Fatalf("an agent's message went past the pause: %q", said)
	}
	d.head = &db.Request{ID: 8, TS: m.now(), Requester: actor.OwnerKey, Target: "harbor"}
	if said, _ := m.StartForWork("harbor"); strings.Contains(said, "paused") || len(sp.spawned)+len(sp.startedIn) == 0 {
		t.Fatalf("the founder's message was held: %q", said)
	}
	var n int
	m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'load_limit_passed'").Scan(&n)
	if n != 0 {
		t.Fatal("a pause recorded a load pass")
	}
}

// A task task.send_now let go passes the pause as the founder's message does: its agent starts for it.
func TestATaskSendNowLetGoStartsItsAgentWhilePaused(t *testing.T) {
	m, d, _ := newManager(t)
	m.LoadHeld = func(string) hold.List { return one(pausedOpen) }
	m.Agents = fakeAgents{repo: "/repo"}
	sp := m.Spawn.(*fakeSpawn)
	d.head = &db.Request{ID: 9, TS: m.now(), Requester: "lead", Target: "harbor"}
	if said, _ := m.StartForWork("harbor"); !strings.Contains(said, "new work is paused") {
		t.Fatalf("an agent's task went past the pause: %q", said)
	}
	if _, err := db.AddEvent(m.Q, "harbor", db.PausePassed, db.KV{K: "request_id", V: 9}); err != nil {
		t.Fatal(err)
	}
	if said, _ := m.StartForWork("harbor"); strings.Contains(said, "paused") || len(sp.spawned)+len(sp.startedIn) == 0 {
		t.Fatalf("the task send_now let go was held: %q", said)
	}
}

// A restart opens with a separator line the person at the terminal sees: what changed, with its values, and who asked, by name.
func TestARestartNoticeOpensWithASeparatorLineOfWhatChangedAndWho(t *testing.T) {
	got := RestartNotice(actor.OwnerKey, true, []string{"model"}, "model changed (opus-5-5 -> sonnet-5-5)")
	want := "---------- restarted: model changed (opus-5-5 -> sonnet-5-5), by <@p1> ----------\n" +
		"Restarted by <@p1> (resumed) to apply changed settings: model. If something was going wrong before this, retry it."
	if got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
	if got := RestartNotice("the daemon", false, nil, ""); !strings.HasPrefix(got, "---------- restarted by the daemon ----------\nRestarted by the daemon (fresh).") {
		t.Fatalf("%q", got)
	}
}

// A move's wake starts on where the move goes: the wall of the account it leaves, still on its row, does not pick again, so the move
// is written once, by the move, with the reason that decided it (T9362: one move was two moved_account events, pinned and usage_7d).
func TestAMovesWakeDoesNotPickAgainOffTheWallItLeaves(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = wallLaunch{dest: "b"}
	var asked bool
	m.Handoff = planHandoff{dest: "c", starting: &asked}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	ok, said, err := m.wake("a", WakeOpts{MovedTo: "b"})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved || asked {
		t.Fatalf("the wake moved it again: %v (asked %v)", p, asked)
	}
}

// A closed agent owed a fresh session (tick.FreshOwed) starts fresh; a warm restart keeps its conversation.
func TestAWakeOwedAFreshSessionDoesNotResume(t *testing.T) {
	for _, c := range []struct {
		owed, warm, resumed bool
	}{{false, false, true}, {true, false, false}, {true, true, true}} {
		m, d, tm := newManager(t)
		d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
		m.FreshOwed = func(db.Q, string, bool, func() bool) (bool, error) { return c.owed, nil }
		_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
		sessiontest.Close(m.Q, "a", "sess-1")
		db.AddEvent(m.Q, "a", "Stop")
		if ok, said, err := m.wake("a", WakeOpts{Force: true, Warm: c.warm}); err != nil || !ok {
			t.Fatalf("%+v: %v %q %v", c, ok, said, err)
		}
		if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume sess-1") != c.resumed {
			t.Fatalf("%+v: %v", c, tm.relaunched)
		}
	}
}

// A usage move reads whether its own wake resumed: a wake from before the move, or a fresh one, is not a kept conversation.
func TestResumedSinceReadsOnlyTheMovesOwnWake(t *testing.T) {
	m, _, _ := newManager(t)
	if m.resumedSince("a", 0) {
		t.Fatal("no wake at all")
	}
	if _, err := db.AddEvent(m.Q, "a", "wake", db.KV{K: "resumed_session", V: "sess-1"}); err != nil {
		t.Fatal(err)
	}
	before, _, _ := db.LastEventID(m.Q, "a", "wake")
	if m.resumedSince("a", before) {
		t.Fatal("a wake before the move")
	}
	if _, err := db.AddEvent(m.Q, "a", "wake", db.KV{K: "resumed_session", V: nil}); err != nil {
		t.Fatal(err)
	}
	if m.resumedSince("a", before) {
		t.Fatal("a fresh wake")
	}
	if _, err := db.AddEvent(m.Q, "a", "wake", db.KV{K: "resumed_session", V: "sess-1"}); err != nil {
		t.Fatal(err)
	}
	if !m.resumedSince("a", before) {
		t.Fatal("the move's own resumed wake")
	}
}

// The view asks the start's own decision, which writes nothing: a founder's message passes the load but never a machine that cannot run
// it, so after a reclaim the view says the machine holds it, not that it starts in a moment.
func TestHoldsIsTheStartsDecisionAndAMachineHoldsAFoundersMessage(t *testing.T) {
	m, d, _ := newManager(t)
	offline, load := one(airOffline), loadHold()
	d.head = &db.Request{ID: 8, TS: m.now(), Requester: actor.OwnerKey, Target: "harbor"}
	for _, c := range []struct{ why, want hold.List }{{offline, offline}, {load, nil}, {nil, nil}} {
		if held, err := m.Holds("harbor", c.why); err != nil || !reflect.DeepEqual(held, c.want) {
			t.Fatalf("%q held as %q (%v), want %q", c.why.Text(), held.Text(), err, c.want.Text())
		}
	}
	d.head = nil
	if held, _ := m.Holds("harbor", load); !reflect.DeepEqual(held, load) {
		t.Fatalf("the daemon's own start passed the load: %q", held.Text())
	}
	var n int
	if err := m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'load_limit_passed'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("Holds recorded %d passes (%v)", n, err)
	}
}

// countFailures counts n failures of agent a's own, as the daemon does one at a time.
func countFailures(t *testing.T, q db.Q, n int) {
	t.Helper()
	for range n {
		if _, _, err := sessionstate.Failed(q, "a", sessionstate.Cause{Kind: verdict.StuckWake, What: WakeStall, Why: "no session"}); err != nil {
			t.Fatal(err)
		}
	}
}

// A closed agent whose own account is signed out, with no other to go to, is not launched into the CLI's sign-in: nothing is typed and no
// failed wake is counted. Once the sign-in is done the next wake launches it, with nothing pressed.
func TestAResumeOnASignedOutAccountWaitsForTheSignInThenStarts(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	launch := fakeLaunch{signedOut: map[string]bool{"resume-acct": true}}
	m.Launch = launch
	if err := errors.Join(sessionstate.Terminal(m.Q, "a", "t1", "/wt/a"), sessiontest.Close(m.Q, "a", "sess-a")); err != nil {
		t.Fatal(err)
	}
	for range verdict.MaxTries + 1 {
		ok, said, err := m.wake("a", WakeOpts{Force: true, Warm: true})
		if ok || err != nil || said != "resume-acct is not logged in" {
			t.Fatalf("%v %q %v", ok, said, err)
		}
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if len(tm.relaunched) != 0 || row.StopKind.Valid || !row.Closed() {
		t.Fatalf("launched %q, stop %v, closed %v", tm.relaunched, row.StopKind, row.Closed())
	}
	delete(launch.signedOut, "resume-acct")
	if ok, said, err := m.wake("a", WakeOpts{Force: true, Warm: true}); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || !strings.Contains(tm.relaunched[0], "--resume sess-a") {
		t.Fatalf("%q", tm.relaunched)
	}
}

// stampedTerm is a host whose pane was opened for someone else.
type stampedTerm struct{ *fakeTerm }

func (stampedTerm) PaneAgent(string) (string, bool) { return "b", true }

func TestAWakeLeavesAPaneOpenedForAnotherAndOpensItsOwn(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt = "Here is your request.", true
	spawn := &fakeSpawn{ok: true}
	m.Term, m.Spawn = stampedTerm{tm}, spawn
	wt := t.TempDir()
	if err := errors.Join(sessionstate.Terminal(m.Q, "a", "t1", wt), sessiontest.Close(m.Q, "a", "sess-a")); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.wake("a", WakeOpts{Force: true, Warm: true}); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 0 || len(spawn.startedIn) != 1 {
		t.Fatalf("relaunched %q, started %q", tm.relaunched, spawn.startedIn)
	}
}

// askOwnersMove asks to start the closed agent "a" fresh on account, as its owner does.
func askOwnersMove(t *testing.T, m *Manager, id, account string) {
	t.Helper()
	requested := sessionstate.End{Agent: "a", ID: id, Step: "starting", StepAt: m.now(), Why: "forced", AskedBy: "the owner", Next: "fresh", NextAccount: account}
	if _, _, err := sessionstate.AskEnd(m.Q, requested, sessionstate.EndNow); err != nil {
		t.Fatal(err)
	}
}

// The daemon's recovery off a blocked login is kept as the same owed move a person's is, and the wake says which it was.
func TestAClosedAgentMovedOffABlockedLoginIsToldTheLoginExpired(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = roomLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	requested := sessionstate.End{Agent: "a", ID: "recovery", Step: "starting", StepAt: m.now(), Why: "login", AskedBy: "daemon", Next: "fresh", NextAccount: "beta"}
	if _, _, err := sessionstate.AskEnd(m.Q, requested, sessionstate.EndNow); err != nil {
		t.Fatal(err)
	}
	var prompt string // the file is gone once the session has taken it
	tm.onRelaunch = func() {
		launch, err := db.WakeLaunchOf(m.Q, "a")
		if err != nil || launch == nil {
			t.Fatalf("launch: %v %v", launch, err)
		}
		text, err := os.ReadFile(wakePromptPath(m.Home, "a", launch.ID))
		if err != nil {
			t.Fatal(err)
		}
		prompt = string(text)
	}
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); !moved || p["trigger"] != "login" || !strings.HasSuffix(p["reason"].(string), "login expired.") {
		t.Fatalf("the move is the login's: %v %v", moved, p)
	}
	if !strings.Contains(prompt, "Your login expired") {
		t.Fatalf("prompt: %s", prompt)
	}
}
