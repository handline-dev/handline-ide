package heal

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/states/statestest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

func openDB(t *testing.T) db.Q {
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	must(t, err)
	t.Cleanup(func() { d.Close() })
	return d
}

// fakePorts records each step; onRestart, when set, is what a restart does to the agent's rows.
type fakePorts struct {
	person    bool
	held      string
	walled    bool
	refuse    bool // a restart is refused before it runs
	did       []string
	onRestart func()
}

func (f *fakePorts) Agents() []string        { return []string{"a"} }
func (f *fakePorts) NeedsPerson(string) bool { return f.person }
func (f *fakePorts) LoadHeld(string) hold.List {
	if f.held == "" {
		return nil
	}
	return hold.List{{Kind: hold.CPULimit, Cause: f.held}}
}
func (f *fakePorts) WakeWalled(db.Q, string, *db.AgentState) bool { return f.walled }
func (f *fakePorts) Interrupt(agent string) (bool, string) {
	f.did = append(f.did, "interrupt")
	return true, ""
}
func (f *fakePorts) Push(_ db.Q, agent string, rid int64) string {
	f.did = append(f.did, "push")
	return "delivered to " + agent
}
func (f *fakePorts) Restart(agent string, fresh bool) (bool, string, error) {
	if fresh {
		f.did = append(f.did, "relaunch")
	} else {
		f.did = append(f.did, "restart")
	}
	if f.refuse {
		return false, "refused: typed nothing", nil
	}
	if f.onRestart != nil {
		f.onRestart()
	}
	return true, agent + ": restarted", nil
}

// hung leaves agent a RUNNING in its terminal with nothing heard for two hours.
func hung(t *testing.T, q db.Q, now int64) {
	t.Helper()
	must(t, sessiontest.Set(q, "a", states.Running, 0, ""))
	must(t, sessionstate.Terminal(q, "a", "%1", "wt"))
	if _, err := db.AddEventAt(q, now-7200, "a", "UserPromptSubmit"); err != nil {
		t.Fatal(err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// inline is a healer that runs each step before the sweep returns.
func inline(f *fakePorts) *Healer { return &Healer{Ports: f, Go: func(run func()) { run() }} }

// sweepFor sweeps every tick for d seconds from now.
func sweepFor(t *testing.T, h *Healer, q db.Q, now, d int64) {
	t.Helper()
	for at := now; at <= now+d; at += 30 {
		must(t, h.Sweep(q, at))
	}
}

func TestHungAgentRecoversByRestart(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	hung(t, q, now)
	f := &fakePorts{}
	f.onRestart = func() {
		must(t, sessiontest.Set(q, "a", states.Idle, 0, "restarted"))
	}
	h := inline(f)

	must(t, h.Sweep(q, now))
	must(t, h.Sweep(q, now+30))
	if strings.Join(f.did, ",") != "interrupt" {
		t.Fatalf("first the retry, and nothing more before StepWaitS: %v", f.did)
	}
	sweepFor(t, h, q, now+StepWaitS, 10*StepWaitS)
	if strings.Join(f.did, ",") != "interrupt,restart" {
		t.Fatalf("an interrupt that did not take is followed by a restart, and the restart ends it: %v", f.did)
	}
	if cardUp(q) {
		t.Fatal("a healed agent has no card")
	}
	if step, _ := db.Cursor(q, stepKey("a")); step != restartStep {
		t.Fatalf("the ladder is kept while the agent is newly well, at step %d", step)
	}
	sweepFor(t, h, q, now+11*StepWaitS+QuietS, 60)
	if step, _ := db.Cursor(q, stepKey("a")); step != 0 {
		t.Fatalf("the ladder is forgotten after QuietS without trouble, at step %d", step)
	}
}

// A turn that ended on an error that may pass leaves its agent RUNNING: the ladder starts from the error, not from a silence.
func TestATurnThatFailedIsRetriedAtOnce(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	must(t, sessiontest.Set(q, "a", states.Running, 0, ""))
	must(t, sessionstate.Terminal(q, "a", "%1", "wt"))
	prompt := func() {
		if _, err := db.AddEvent(q, "a", "UserPromptSubmit"); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakePorts{}
	// A failure with no may_pass, and a prompt after one in its own second, are no trouble.
	prompt()
	_, err := db.AddEvent(q, "a", "StopFailure")
	must(t, err)
	must(t, inline(f).Sweep(q, now))
	_, err = db.AddEvent(q, "a", "StopFailure", db.KV{K: "may_pass", V: true})
	must(t, err)
	prompt()
	must(t, inline(f).Sweep(q, now))
	if len(f.did) != 0 {
		t.Fatalf("a live turn was taken for a failed one: %v", f.did)
	}
	_, err = db.AddEvent(q, "a", "StopFailure", db.KV{K: "may_pass", V: true})
	must(t, err)
	must(t, inline(f).Sweep(q, now))
	if strings.Join(f.did, ",") != "interrupt" {
		t.Fatalf("a failed turn is retried at once: %v", f.did)
	}
}

// An agent a restart got going that hangs again soon after goes on up the ladder instead of starting over, so a hang that keeps coming
// back reaches the card.
func TestAHangThatKeepsComingBackReachesTheCard(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	f := &fakePorts{}
	f.onRestart = func() { must(t, sessiontest.Set(q, "a", states.Idle, 0, "restarted")) }
	h := inline(f)
	for i, want := range []string{"interrupt,restart", "interrupt,restart,relaunch", "interrupt,restart,relaunch"} {
		at := now + int64(i)*10*StepWaitS
		hung(t, q, at)
		sweepFor(t, h, q, at, 5*StepWaitS)
		if strings.Join(f.did, ",") != want {
			t.Fatalf("hang %d: %v", i+1, f.did)
		}
	}
	if !cardUp(q) {
		t.Fatal("the third hang within QuietS puts the card up")
	}
}

// A step runs off the tick: while it is still running no sweep starts another for the same agent.
func TestAStepRunsOffTheTickAndOneAtATime(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	hung(t, q, now)
	f := &fakePorts{}
	var held []func()
	h := &Healer{Ports: f, Go: func(run func()) { held = append(held, run) }}
	sweepFor(t, h, q, now, 10*StepWaitS)
	if len(held) != 1 || len(f.did) != 0 {
		t.Fatalf("one step started and none run on the tick: %d held, %v", len(held), f.did)
	}
	held[0]()
	sweepFor(t, h, q, now+11*StepWaitS, 0)
	if len(held) != 2 || strings.Join(f.did, ",") != "interrupt" {
		t.Fatalf("the next step starts once the first is over: %d held, %v", len(held), f.did)
	}
}

// heldPorts are fakePorts whose interrupt says it has begun and then waits to be let go.
type heldPorts struct {
	*fakePorts
	begun, release chan struct{}
}

func (p *heldPorts) Interrupt(agent string) (bool, string) {
	close(p.begun)
	<-p.release
	return p.fakePorts.Interrupt(agent)
}

// Wait holds the daemon's close (and a test's cleanup) until a step on its own goroutine has ended: the step still writes to the database.
func TestWaitReturnsOnlyAfterARunningStepEnds(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	hung(t, q, now)
	p := &heldPorts{fakePorts: &fakePorts{}, begun: make(chan struct{}), release: make(chan struct{})}
	h := &Healer{Ports: p}
	must(t, h.Sweep(q, now))
	select {
	case <-p.begun:
	case <-time.After(5 * time.Second):
		t.Fatal("no step started")
	}
	waited := make(chan struct{})
	go func() { h.Wait(); close(waited) }()
	select {
	case <-waited:
		t.Fatal("Wait returned while a step was still running")
	case <-time.After(100 * time.Millisecond):
	}
	close(p.release)
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return after the step ended")
	}
}

func TestAgentThatStaysStuckHasOneCardAndNoTask(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	hung(t, q, now)
	tid, err := db.NewTask(q, "the work", "a", "b", 0, db.DefaultPriority, "", 0, "")
	must(t, err)
	must(t, db.SetCurrentTask(q, "a", tid, true))
	f := &fakePorts{}
	h := inline(f)

	sweepFor(t, h, q, now, 20*StepWaitS)
	if strings.Join(f.did, ",") != "interrupt,restart,relaunch" {
		t.Fatalf("each step once, in order: %v", f.did)
	}
	if !cardUp(q) {
		t.Fatal("the card is up while it stays stuck")
	}
	var tasks int
	must(t, q.QueryRow("SELECT COUNT(*) FROM tasks WHERE title != 'the work'").Scan(&tasks))
	if tasks != 0 {
		t.Fatalf("no task is made for the founder: %d", tasks)
	}
	// The trouble ends and a turn ends the stop: the card goes at once, and the trouble back raises it again.
	must(t, sessiontest.Set(q, "a", states.Idle, 0, "well"))
	if _, err := sessionstate.Started(q, "a"); err != nil {
		t.Fatal(err)
	}
	if cardUp(q) {
		t.Fatal("a turn ends the card")
	}
	hung(t, q, now+30*StepWaitS)
	must(t, h.Sweep(q, now+30*StepWaitS))
	if !cardUp(q) {
		t.Fatal("the trouble back within the ladder raises the card again")
	}
}

func TestUndeliveredMessageIsPushed(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	must(t, sessiontest.Set(q, "a", states.Idle, 0, ""))
	task, err := db.AddRequest(q, db.NewRequest{Requester: "b", Target: "a", Body: "a task", Kind: "task"})
	must(t, err)
	_, err = q.Exec("UPDATE board_requests SET ts = ? WHERE id = ?", now-3600, task)
	must(t, err)
	f := &fakePorts{}
	h := inline(f)
	must(t, h.Sweep(q, now))
	if len(f.did) != 0 {
		t.Fatalf("a task queued for an idle agent is the task queue's, not a stuck delivery: %v", f.did)
	}

	msg, err := db.AddRequest(q, db.NewRequest{Requester: "b", Target: "a", Body: "hello", Kind: "say"})
	must(t, err)
	must(t, h.Sweep(q, now))
	if len(f.did) != 0 {
		t.Fatalf("a fresh message is not stuck: %v", f.did)
	}
	_, err = q.Exec("UPDATE board_requests SET ts = ? WHERE id = ?", now-UndeliveredS, msg)
	must(t, err)
	must(t, h.Sweep(q, now))
	if strings.Join(f.did, ",") != "push" {
		t.Fatalf("a message waiting UndeliveredS is delivered again: %v", f.did)
	}
}

func TestPromptOnScreenIsLeftToThePerson(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	hung(t, q, now)
	f := &fakePorts{person: true}
	sweepFor(t, inline(f), q, now, 20*StepWaitS)
	if len(f.did) != 0 {
		t.Fatalf("an agent at a prompt has its own card; nothing is done to it: %v", f.did)
	}
}

// handline.auditor (10-26): held by the machine's load, it was alerted as stuck, retried, restarted and relaunched for 19 minutes. A hold is
// the reason a message waits, not trouble; the founder's message is still trouble, since the load never holds it.
func TestAMessageTheLoadHoldsIsNotStuck(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	must(t, sessiontest.Set(q, "a", states.Idle, 0, ""))
	msg, err := db.AddRequest(q, db.NewRequest{Requester: "b", Target: "a", Body: "hello", Kind: "say"})
	must(t, err)
	_, err = q.Exec("UPDATE board_requests SET ts = ? WHERE id = ?", now-30*60, msg)
	must(t, err)
	f := &fakePorts{held: "the machine load is high"}
	sweepFor(t, inline(f), q, now, 20*StepWaitS)
	if len(f.did) != 0 {
		t.Fatalf("a held agent was healed: %v", f.did)
	}
	founder, err := db.AddRequest(q, db.NewRequest{Requester: actor.OwnerKey, Target: "a", Body: "are you there?", Kind: "say"})
	must(t, err)
	_, err = q.Exec("UPDATE board_requests SET ts = ? WHERE id = ?", now-UndeliveredS, founder)
	must(t, err)
	must(t, inline(f).Sweep(q, now))
	if strings.Join(f.did, ",") != "push" {
		t.Fatalf("the founder's message waiting UndeliveredS is still pushed: %v", f.did)
	}
}

// A turn that runs tools for 40 minutes is heard at each tool call and never hung; one that hears nothing for 30 minutes still is.
func TestALongTurnOfToolCallsIsNotHungButASilentOneIs(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	must(t, sessiontest.Set(q, "a", states.Running, 0, ""))
	must(t, sessionstate.Terminal(q, "a", "%1", "wt"))
	if _, err := db.AddEventAt(q, now, "a", "UserPromptSubmit"); err != nil {
		t.Fatal(err)
	}
	f := &fakePorts{}
	h := inline(f)
	for at := now; at <= now+40*60; at += 30 {
		if (at-now)%(4*60) == 0 {
			_, err := q.Exec("INSERT INTO agent_heard(agent, at) VALUES('a', ?) ON CONFLICT(agent) DO UPDATE SET at = excluded.at", at) // a PostToolUse
			must(t, err)
		}
		must(t, h.Sweep(q, at))
	}
	if len(f.did) != 0 {
		t.Fatalf("a turn running tools was healed: %v", f.did)
	}
	sweepFor(t, h, q, now+40*60, 31*60)
	if len(f.did) == 0 || f.did[0] != "interrupt" {
		t.Fatalf("a turn with nothing heard for 30 minutes was not retried: %v", f.did)
	}
}

func cardUp(q db.Q) bool {
	row, err := db.GetAgentState(q, "a")
	return err == nil && row != nil && row.StopKind.String == string(verdict.StuckStuck)
}

// A stop only an account or a person ends is the stop model's: an undelivered message to an agent stopped on its login gets no step, while
// one stopped on a start still does.
func TestAnAgentStoppedOnItsAccountIsNotLadderedForAnUndeliveredMessage(t *testing.T) {
	for _, c := range []struct {
		kind verdict.StuckKind
		want string
	}{{verdict.StuckLogin, ""}, {verdict.StuckStart, "push"}} {
		q := openDB(t)
		now := time.Now().Unix()
		must(t, statestest.Stalled(q, "a", string(c.kind), "stopped", nil))
		msg, err := db.AddRequest(q, db.NewRequest{Requester: "b", Target: "a", Body: "hello", Kind: "say"})
		must(t, err)
		_, err = q.Exec("UPDATE board_requests SET ts = ? WHERE id = ?", now-15*60, msg)
		must(t, err)
		f := &fakePorts{}
		must(t, inline(f).Sweep(q, now))
		if got := strings.Join(f.did, ","); got != c.want {
			t.Errorf("%s stop: steps %q, want %q", c.kind, got, c.want)
		}
	}
}

// An agent closed as idle that gets work while every account is at its wall waits for the window; the ladder would throw its conversation away.
func TestAMessageWaitingOnTheAccountWallIsNotStuck(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	must(t, sessiontest.Set(q, "a", states.Idle, 0, ""))
	for _, from := range []string{"b", actor.OwnerKey} {
		msg, err := db.AddRequest(q, db.NewRequest{Requester: from, Target: "a", Body: "hello", Kind: "say"})
		must(t, err)
		_, err = q.Exec("UPDATE board_requests SET ts = ? WHERE id = ?", now-30*60, msg)
		must(t, err)
	}
	f := &fakePorts{walled: true}
	sweepFor(t, inline(f), q, now, 20*StepWaitS)
	if len(f.did) != 0 {
		t.Fatalf("an agent waiting on its account was healed: %v", f.did)
	}
	f.walled = false
	must(t, inline(f).Sweep(q, now))
	if strings.Join(f.did, ",") != "push" {
		t.Fatalf("with room on an account the message is pushed as before: %v", f.did)
	}
}

// A drawn session that prevented a restart does not hold the ladder forever.
func TestARefusedRestartAdvancesTheLadder(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	hung(t, q, now)
	f := &fakePorts{refuse: true}
	h := inline(f)
	must(t, db.SetCursor(q, stepKey("a"), retryStep)) // the retry is behind it
	must(t, db.SetCursor(q, atKey("a"), now-StepWaitS))
	must(t, h.Sweep(q, now))
	if step, _ := db.Cursor(q, stepKey("a")); step != restartStep {
		t.Fatalf("the refused restart must count, at step %d", step)
	}
	sweepFor(t, h, q, now+StepWaitS, 2*StepWaitS)
	if !cardUp(q) {
		t.Fatal("the refused restarts must reach the card")
	}
	row, err := db.GetAgentState(q, "a")
	must(t, err)
	if why := row.StopFactsMap()["why"]; !strings.Contains(why, "refused: typed nothing") {
		t.Fatalf("the card details must say why the restart failed: %q", why)
	}
}

// stuckAtCard hangs agent a and sweeps it to the card.
func stuckAtCard(t *testing.T, q db.Q, h *Healer, now int64) {
	t.Helper()
	hung(t, q, now)
	sweepFor(t, h, q, now, 20*StepWaitS)
	if !cardUp(q) {
		t.Fatal("setup: the card is not up")
	}
}

func queueWork(t *testing.T, q db.Q) { t.Helper(); queueRequest(t, q, db.NewRequest{}) }

func queueNotice(t *testing.T, q db.Q) { t.Helper(); queueRequest(t, q, db.NewRequest{Notice: true}) }

func queueRequest(t *testing.T, q db.Q, r db.NewRequest) {
	t.Helper()
	r.Requester, r.Target, r.Body, r.Kind = "b", "a", "work", "say"
	_, err := db.AddRequest(q, r)
	must(t, err)
}

func TestAStoppedAgentIsTriedAgainWhenWhatHeldItEnds(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	f := &fakePorts{walled: true}
	h := inline(f)
	stuckAtCard(t, q, h, now)
	cardAt, _ := db.Cursor(q, cardAtKey("a"))
	at := cardAt
	must(t, h.Sweep(q, at+ReopenS))
	if row, _ := db.GetAgentState(q, "a"); row.State != states.Stalled {
		t.Fatalf("still held, so still stopped: %s", row.State)
	}
	f.walled = false
	must(t, h.Sweep(q, at+ReopenS+1))
	row, err := db.GetAgentState(q, "a")
	must(t, err)
	if row.State != states.Queued {
		t.Fatalf("the cause ended, so the agent is queued to try again: %s", row.State)
	}
	if step, _ := db.Cursor(q, stepKey("a")); step != 0 {
		t.Fatalf("a new ladder, at step %d", step)
	}
}

func TestAStoppedAgentIsTriedAgainOnNewWorkAfterAGrowingGap(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	f := &fakePorts{}
	h := inline(f)
	stuckAtCard(t, q, h, now)
	cardAt, _ := db.Cursor(q, cardAtKey("a"))
	queueNotice(t, q)
	must(t, h.Sweep(q, cardAt+ReopenS+1))
	if row, _ := db.GetAgentState(q, "a"); row.State != states.Stalled {
		t.Fatal("a notice is not new work")
	}
	queueWork(t, q)
	must(t, h.Sweep(q, cardAt+ReopenS-1))
	if row, _ := db.GetAgentState(q, "a"); row.State != states.Stalled {
		t.Fatal("new work waits out the gap")
	}
	must(t, h.Sweep(q, cardAt+ReopenS))
	if row, _ := db.GetAgentState(q, "a"); row.State != states.Queued {
		t.Fatalf("new work from an agent tries it again: %s", row.State)
	}
	if reopenGap(2) != 2*ReopenS {
		t.Fatalf("the gap doubles: %d", reopenGap(2))
	}
}

// A fault that stays ends at the card: each round reaches it again, and after MaxRounds new work no longer reopens it.
func TestAFaultThatStaysEndsAtTheCard(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	f := &fakePorts{}
	h := inline(f)
	at := now
	for round := 0; round < MaxRounds; round++ {
		hung(t, q, at)
		sweepFor(t, h, q, at, 20*StepWaitS)
		if !cardUp(q) {
			t.Fatalf("round %d does not end at the card", round)
		}
		queueWork(t, q)
		at += 20*StepWaitS + reopenGap(MaxRounds)
		must(t, h.Sweep(q, at))
	}
	if rounds, _ := db.Cursor(q, roundKey("a")); rounds != MaxRounds {
		t.Fatalf("every round was tried: %d", rounds)
	}
	hung(t, q, at)
	sweepFor(t, h, q, at, 20*StepWaitS)
	queueWork(t, q)
	must(t, h.Sweep(q, at+20*StepWaitS+reopenGap(MaxRounds)))
	if row, _ := db.GetAgentState(q, "a"); row.State != states.Stalled || !cardUp(q) {
		t.Fatalf("after the last round new work leaves the agent at the card: %s", row.State)
	}
}

func TestAStepTheStartGateHeldIsNotCounted(t *testing.T) {
	q := openDB(t)
	now := time.Now().Unix()
	hung(t, q, now)
	f := &fakePorts{refuse: true, held: "its machine did not answer"}
	h := inline(f)
	must(t, db.SetCursor(q, stepKey("a"), retryStep))
	must(t, db.SetCursor(q, atKey("a"), now-StepWaitS))
	must(t, h.Sweep(q, now))
	if step, _ := db.Cursor(q, stepKey("a")); step != retryStep {
		t.Fatalf("a restart refused by the gate is no try, at step %d", step)
	}
}
