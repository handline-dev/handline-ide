package supervisor

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/taskboard/handoff"
)

func TestTrackBackgroundWorkFollowsTheFooterAndEndsTheSpell(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	r.term.background = "3 monitors"
	r.must(r.TrackBackgroundWork(r.DB, r.k("bob"), row))
	if !r.hasBackgroundWork(r.DB, r.k("bob")) {
		t.Fatal("not recorded")
	}
	if n, _ := db.Cursor(r.DB, "bgcount:"+r.k("bob")); n != 1 {
		t.Fatal(n)
	}
	if since, ok := r.bgSince(r.DB, r.k("bob")); !ok || since != r.clock {
		t.Fatal(since, ok)
	}
	r.term.background = ""
	r.must(r.TrackBackgroundWork(r.DB, r.k("bob"), row))
	if r.hasBackgroundWork(r.DB, r.k("bob")) {
		t.Fatal("still recorded")
	}
	if n, _, _ := db.LastEventID(r.DB, r.k("bob"), "background_work_ended"); n == 0 {
		t.Fatal("no end event")
	}
	// a closed session runs nothing
	r.term.background = "1 monitor"
	r.TrackBackgroundWork(r.DB, r.k("bob"), row)
	sessiontest.Close(r.DB, r.k("bob"), "")
	row, _ = db.GetAgentState(r.DB, r.k("bob"))
	r.TrackBackgroundWork(r.DB, r.k("bob"), row)
	if r.hasBackgroundWork(r.DB, r.k("bob")) {
		t.Fatal("a closed session reports work")
	}
}

func TestBackgroundWorkGoesStaleBeforeThePromptCacheLapses(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	r.term.background = "1 monitor"
	r.TrackBackgroundWork(r.DB, r.k("bob"), row)
	start := r.clock
	lead := staleLead(r)
	// The session's own TTL: stale once the grace and a resume's margin or less is left, whatever the silence.
	r.sessions.cacheLeft = map[string]int64{r.k("bob"): lead + 1}
	if r.bgStale(r.DB, r.k("bob"), start+10) {
		t.Fatal("stale too soon")
	}
	r.sessions.cacheLeft[r.k("bob")] = lead
	if !r.bgStale(r.DB, r.k("bob"), start+10) {
		t.Fatal("not stale with the cache about to lapse")
	}
	// A running turn is never forgotten work.
	_ = sessiontest.Set(r.DB, r.k("bob"), "RUNNING", 0, "")
	if r.bgStale(r.DB, r.k("bob"), start+10) {
		t.Fatal("a running turn is stale")
	}
	_ = sessiontest.Set(r.DB, r.k("bob"), "IDLE", 0, "")
	// No TTL known: an hour from what the agent last showed beside the work.
	r.sessions.cacheLeft = nil
	edge := start + states.PromptCacheS - lead
	if r.bgStale(r.DB, r.k("bob"), edge-1) || !r.bgStale(r.DB, r.k("bob"), edge) {
		t.Fatal("the fallback clock is not an hour from the silence")
	}
	if silent, ok := r.bgSilentS(r.DB, r.k("bob"), start+100); !ok || silent != 100 {
		t.Fatal(silent, ok)
	}
	db.AddEventAt(r.DB, edge-10, r.k("bob"), "Stop")
	if r.bgStale(r.DB, r.k("bob"), edge) {
		t.Fatal("stale with recent activity")
	}
}

// staleLead is how long before its prompt cache lapses an agent's background work goes stale: its grace and a resume's margin.
func staleLead(r *rig) int64 {
	return states.BgGraceS + int64(handoff.Margin(states.PromptCacheS))
}

// One notice, one clock: an agent that owes nothing may be stopped a grace after it was told with nothing shown since; one that owes
// something a grace after it, once its work is stale.
func TestBgMayStopAGraceAfterTheOneNotice(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	r.term.background = "1 monitor"
	r.TrackBackgroundWork(r.DB, r.k("bob"), row)
	now := r.clock + 1000
	if r.bgMayStop(r.DB, r.k("bob"), now) {
		t.Fatal("stopped before it was told")
	}
	if err := db.SetCursor(r.DB, db.BgToldKey(r.k("bob")), r.clock); err != nil {
		t.Fatal(err)
	}
	if !r.bgMayStop(r.DB, r.k("bob"), now) {
		t.Fatal("told and silent past the grace, but not stoppable")
	}
	if r.bgHolds(r.DB, r.k("bob"), now) {
		t.Fatal("still holds")
	}
	// something owed: only once its work is stale, a grace after the notice
	r.ask("alice", r.k("bob"), "waiting", "ask")
	if r.bgMayStop(r.DB, r.k("bob"), now) {
		t.Fatal("stopped while it owes an answer and its work is not stale")
	}
	if r.bgMayStop(r.DB, r.k("bob"), r.clock+states.PromptCacheS-staleLead(r)) {
		t.Fatal("stopped on the agent's own notice: its supervisor was never told")
	}
	if err := db.SetCursor(r.DB, "stale_bg_told:"+r.k("bob"), r.clock); err != nil {
		t.Fatal(err)
	}
	if !r.bgMayStop(r.DB, r.k("bob"), r.clock+states.PromptCacheS-staleLead(r)) {
		t.Fatal("stale and a grace past the notice, but not stoppable")
	}
	if err := db.SetCursor(r.DB, "stale_bg_told:"+r.k("bob"), r.clock+states.PromptCacheS-staleLead(r)); err != nil {
		t.Fatal(err)
	}
	if r.bgMayStop(r.DB, r.k("bob"), r.clock+states.PromptCacheS-staleLead(r)+states.BgGraceS-1) {
		t.Fatal("stopped within its grace")
	}
	// The work ends: what was said about its stretch goes with it.
	for _, key := range []string{"stale_bg_untold:", "bg_stop_noted:"} {
		if err := db.SetCursor(r.DB, key+r.k("bob"), 1); err != nil {
			t.Fatal(err)
		}
	}
	r.term.background = ""
	if err := r.TrackBackgroundWork(r.DB, r.k("bob"), row); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{db.BgToldKey(r.k("bob")), "stale_bg_told:" + r.k("bob"), "stale_bg_untold:" + r.k("bob"), "bg_stop_noted:" + r.k("bob")} {
		if v, _ := db.Cursor(r.DB, key); v != 0 {
			t.Fatal(key, v)
		}
	}
}

// The agent's reply to the notice holds its work one grace more, and no longer.
func TestBgMayStopAGraceAfterTheReply(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	r.term.background = "1 monitor"
	if err := r.TrackBackgroundWork(r.DB, r.k("bob"), row); err != nil {
		t.Fatal(err)
	}
	reply, grace := r.clock+1000, states.BgGraceS
	if err := db.SetCursor(r.DB, db.BgToldKey(r.k("bob")), r.clock); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEventAt(r.DB, reply, r.k("bob"), "Stop"); err != nil {
		t.Fatal(err)
	}
	if r.bgMayStop(r.DB, r.k("bob"), reply+grace-1) || !r.bgMayStop(r.DB, r.k("bob"), reply+grace) {
		t.Fatal("the reply does not hold the work exactly one grace")
	}
}

func TestForgottenResolveFindsAToldTaskNobodyAnswered(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	head := r.task("bob", r.k("alice"), "the job")
	r.DeliverQueued(r.DB, r.k("bob"))
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	if f := r.forgottenResolve(r.DB, r.k("bob"), row, r.clock); f == nil || f.Head.ID != head || f.Behind != 0 {
		t.Fatalf("%+v", f)
	}
	if f := r.forgottenResolve(r.DB, r.k("bob"), row, r.clock+700); f == nil || f.IdleS != 700 {
		t.Fatalf("%+v", f)
	}
	// it asked something and is waiting on the answer: not forgotten
	ask := r.ask("bob", r.k("alice"), "can you check?", "ask")
	tasks, err := db.TasksForRequest(r.DB, head)
	r.must(err)
	r.must(db.LinkRequest(r.DB, tasks[0].ID, ask))
	if f := r.forgottenResolve(r.DB, r.k("bob"), row, r.clock); f != nil {
		t.Fatal("a wait on an ask is not a forgotten resolve")
	}
}

func TestForgottenResolveUsesCurrentTaskPastQueueHead(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	older := r.task("bob", r.k("alice"), "older")
	current := r.task("bob", r.k("alice"), "current")
	tasks, err := db.TasksForRequest(r.DB, current)
	r.must(err)
	const held = true
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
	_, err = db.MarkDelivered(r.DB, current)
	r.must(err)
	r.must(db.MarkLanded(r.DB, current))
	delivery, err := db.GetRequest(r.DB, current)
	r.must(err)
	if delivery.State != db.Landed || !delivery.QueueOrder.Valid {
		t.Fatalf("current delivery is not landed work: %+v", delivery)
	}
	r.must(db.SetCursor(r.DB, "notify:"+r.k("bob"), current))
	row := mustState(r, r.k("bob"))
	if f := r.forgottenResolve(r.DB, r.k("bob"), row, r.clock+NudgeAfterS); f == nil || f.Head.ID != current {
		t.Fatalf("older task masked the current task: %+v", f)
	}
	ask := r.ask("bob", r.k("alice"), "another task?", "ask")
	other, err := db.TasksForRequest(r.DB, older)
	r.must(err)
	r.must(db.LinkRequest(r.DB, other[0].ID, ask))
	sent, err := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock+NudgeAfterS)
	r.must(err)
	if !sent || !strings.HasPrefix(r.term.last(), "T2 (#2) is still yours") {
		t.Fatalf("current task was not reminded: %v %q", sent, r.term.last())
	}
	_, err = r.exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1)", tasks[0].ID, other[0].ID)
	r.must(err)
	if f := r.forgottenResolve(r.DB, r.k("bob"), row, r.clock+NudgeAfterS); f != nil {
		t.Fatalf("blocked current task was reminded: %+v", f)
	}
}

func TestNudgeWalksTheScheduleAndStops(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	head := r.task("bob", r.k("alice"), "the job")
	r.DeliverQueued(r.DB, r.k("bob"))
	r.term.typed = nil
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	if sent, _ := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock+NudgeAfterS-1); sent {
		t.Fatal("nudged before the first rung")
	}
	r.clock += NudgeAfterS
	sent, err := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock)
	r.must(err)
	if !sent || !strings.HasPrefix(r.term.last(), "T1 (#1) is still yours and you have been idle 10m. A command of yours that is still running: poll it until it ends and carry on, do not hand the task on with it unfinished. Done: hand it on (`hl task handoff T1 ...`) or `hl task done T1`.") {
		t.Fatalf("%v %q", sent, r.term.last())
	}
	if r.nudgeCount(r.DB, r.k("bob"), head) != 1 {
		t.Fatal("not counted")
	}
	// not again inside the retry gap, nor before the second rung
	if sent, _ := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock+NudgeRetryS); sent {
		t.Fatal("nudged before the second rung")
	}
	r.clock += verdict.HungAfterS
	r.term.typed = nil
	r.DB.Exec("UPDATE events SET ts = ts - 3600 WHERE kind = 'nudged'")
	if sent, _ := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock); !sent {
		t.Fatal("second rung missed")
	}
	r.clock += 2 * 3600
	if sent, _ := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock); !sent {
		t.Fatal("third rung missed")
	}
	if !r.nudgeExhausted(r.DB, r.k("bob"), head) {
		t.Fatal("not exhausted")
	}
	r.clock += 10 * 3600
	if sent, _ := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock); sent {
		t.Fatal("typed past the last rung")
	}
}

func TestNudgeForAMessageNamesTheAnswerVerb(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	rid := r.ask("alice", r.k("bob"), "can you look?", "ask")
	// an ask is typed at once and stays open until answered; make it the told head
	r.TellNow(r.DB, rid)
	db.SetCursor(r.DB, "notify:"+r.k("bob"), rid)
	if f := r.forgottenResolve(r.DB, r.k("bob"), mustState(r, r.k("bob")), r.clock+1000); f != nil {
		t.Fatal("only a task head is forgotten")
	}
}

func mustState(r *rig, agent string) *db.AgentState {
	s, err := db.GetAgentState(r.DB, agent)
	r.must(err)
	return s
}

func TestTasksBlockedOnTheAgentsOwnAsksDoNotHoldItsNextTaskOrHideItsForgottenResolve(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	first, second := r.task("bob", "alice", "one"), r.task("bob", "alice", "two")
	third := r.task("bob", "alice", "three")
	// bob asked alice something for each of the first two: they wait on the answers.
	for _, rid := range []int64{first, second} {
		ask := r.ask("bob", "alice", "which way?", "ask")
		tasks, err := db.TasksForRequest(r.DB, rid)
		r.must(err)
		r.must(db.LinkRequest(r.DB, tasks[0].ID, ask))
	}
	r.DeliverQueued(r.DB, r.k("bob"))
	if h, _ := db.GetRequest(r.DB, third); h == nil || !h.DeliveredAt.Valid {
		t.Fatalf("both tasks ahead are blocked, so the third is delivered: %+v", h)
	}
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	if f := r.forgottenResolve(r.DB, r.k("bob"), row, r.clock); f == nil || f.Head.ID != third {
		t.Fatalf("the asks that block the tasks ahead are not a wait on the third: %+v", f)
	}
}
