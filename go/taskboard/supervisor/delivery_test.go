package supervisor

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
)

func (r *rig) ask(from, to, body, kind string) int64 {
	r.t.Helper()
	out, err := r.Ask(r.DB, AskIn{Target: r.k(to), Body: body, Requester: r.k(from), Kind: kind})
	r.must(err)
	if !out.OK {
		r.t.Fatalf("ask refused: %s", r.named(out.Message))
	}
	out.Finish()
	return out.RID
}

func TestASayIsTypedWithItsLines(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	out, err := r.Say(r.DB, SayIn{Target: r.k(("bob")), Body: "Done:\n\n- one\x07\n- two\n", Requester: r.k(("alice"))})
	r.must(err)
	head := mustReq(r, out.RID)
	if got := r.ids(tellText(r.DB, head, 1, nil, notParked, nil, "", "")); !strings.HasPrefix(r.named(got), "#1 from alice/lead, waiting for you:\nDone:\n\n- one\n- two\n`hl read #1`") {
		t.Fatalf("%q", got)
	}
}

func TestAHandoffNoteIsTypedWithItsLinesAndTheTitleOnItsOwn(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	for note, want := range map[string]string{
		"Step 1:\n- a\x07\n- b": "T1 handed to you. Note: Step 1:\n- a\n- b\nTitle: write the docs\n",
		"check it":              "T1 handed to you. Note: check it Title: write the docs\n",
	} {
		head := mustReq(r, r.ask(r.k("alice"), r.k(("bob")), "T1 handed to you by alice: write the docs\n\n"+note, "task"))
		if got := tellText(r.DB, head, 1, nil, notParked, nil, "", ""); !strings.Contains(r.named(got), "waiting for you:\n"+want) {
			t.Errorf("%q", got)
		}
	}
}

func TestDeliverQueuedTellsTheHeadTaskThenBatchesWhatArrivesBehindIt(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	head := r.task(r.k("bob"), r.k(("alice")), "first job")
	sent, err := r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if !sent {
		t.Fatal("not delivered")
	}
	if n, _ := db.Cursor(r.DB, "notify:"+r.k("bob")); n != head {
		t.Fatalf("notify cursor %d", n)
	}
	if got := r.term.last(); !strings.HasPrefix(r.named(got), "#1 from alice/lead, waiting for you:\nfirst job\n`hl read #1` shows it whole; you own T1 now: hand it on with ") {
		t.Fatalf("%q", got)
	}
	// two more arrive behind the open head: told as a batch, once a minute
	r.task(r.k("bob"), r.k(("alice")), "second job")
	r.task(r.k("bob"), r.k(("alice")), "third job")
	r.term.typed = nil
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent {
		t.Fatal("a batch inside the minute")
	}
	r.clock += BatchEveryS
	sent, _ = r.DeliverQueued(r.DB, r.k(("bob")))
	if !sent || !strings.HasPrefix(r.term.last(), "2 more tasks queued behind #1, which is still open:\n#2 from alice/lead: second job\n#3 from alice/lead: third job\n") {
		t.Fatalf("%v %q", sent, r.term.last())
	}
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent {
		t.Fatal("told twice")
	}
}

func TestSeveralUntoldTasksGoOutAsOneBatchWithTheHeadFirst(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.task(r.k("bob"), r.k(("alice")), "one")
	r.task(r.k("bob"), r.k(("alice")), "two")
	sent, _ := r.DeliverQueued(r.DB, r.k(("bob")))
	if !sent || !strings.HasPrefix(r.term.last(), "2 tasks waiting for you:\n#1 from alice/lead: one\n#2 from alice/lead: two\n`hl read <id>` shows one whole.") {
		t.Fatalf("%v %q", sent, r.term.last())
	}
	if n, _ := db.Cursor(r.DB, "notify:"+r.k("bob")); n != 1 {
		t.Fatal(n)
	}
}

func TestDeliverQueuedExplainsWhyItIsHolding(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.task(r.k("bob"), r.k(("alice")), "job")
	r.Agents.(*sessionAgents).live[r.k(("bob"))] = false
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent || len(r.term.typed) != 0 {
		t.Fatal("told an agent with no session")
	}
	why, contestable, ok := r.HeldReason(r.k("bob"), r.clock)
	if !ok || why != "no live session" || contestable {
		t.Fatalf("%q %v %v", why, contestable, ok)
	}
	if !r.logged("request 1 is held - no live session") {
		t.Fatal(r.logs)
	}
	r.logs = nil
	r.DeliverQueued(r.DB, r.k(("bob")))
	if r.logged("is held") {
		t.Fatal("the same reason is logged on every tick")
	}
}

func TestTheLoadHoldsATaskForAnAgentAtItsPromptButNotOneMidTurn(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.task(r.k("bob"), r.k(("alice")), "job")
	r.LoadHeld = func(string) hold.List { return busyList("3 of 3 agents mid-turn") }
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent || len(r.term.typed) != 0 {
		t.Fatal("a task started a turn past the load")
	}
	if why, _, ok := r.HeldReason(r.k("bob"), r.clock); !ok || why != busyList("3 of 3 agents mid-turn").Text() {
		t.Fatalf("%q %v", why, ok)
	}
	r.must(sessiontest.Set(r.DB, r.k(("bob")), states.Running, 0, ""))
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); !sent {
		t.Fatal("an agent mid-turn was not told")
	}
}

func TestDeliverQueuedToATerminalAgentSaysWhyItHolds(t *testing.T) {
	t.Run("a live session through the peer inbox: delivered", func(t *testing.T) {
		r := newRig(t)
		r.agentUp(r.k("bob")) // the port answers structured and live
		r.task(r.k("bob"), r.k(("alice")), "job")
		if sent, err := r.DeliverQueued(r.DB, r.k(("bob"))); err != nil || !sent || len(r.term.typed) != 1 {
			t.Fatalf("%v %v %v", sent, err, r.term.typed)
		}
	})
	t.Run("no live session: no live session", func(t *testing.T) {
		r := newRig(t)
		r.agentUp(r.k("bob"))
		r.Agents.(*sessionAgents).live[r.k(("bob"))] = false
		r.task(r.k("bob"), r.k(("alice")), "job")
		r.DeliverQueued(r.DB, r.k(("bob")))
		if why, _, ok := r.HeldReason(r.k("bob"), r.clock); !ok || why != "no live session" {
			t.Fatalf("%q %v", why, ok)
		}
	})
}

type noSession struct{ *fakeTerm }

func (noSession) SessionOnScreen(string) (bool, bool) { return false, true }

func TestResolvingAnAskTypesNothingAtItsAsker(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("alice"))
	q := r.ask(r.k("alice"), r.k(("bob")), "what time is it", "ask")
	ok, msg, err := r.Resolve(r.DB, ResolveIn{RID: q, Verdict: "noon"})
	r.must(err)
	if !ok || slices.Contains(strings.Fields(msg), r.k("alice")) { // by word: a message id like msg_a1ce8f7 holds the key's letters
		t.Fatal(ok, msg)
	}
	if last := r.term.last(); last != "" {
		t.Fatalf("an answer is no longer typed at whoever asked: %q", last)
	}
}

// A wake whose launch took no session gives its first prompt back: the message is owed again, and the next start is handed it.
func TestAWaitingPromptGivenBackIsOwedAgain(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	rid := r.ask(r.k("alice"), r.k("bob"), "wake up", "ask")
	text, owed, ok, err := r.waitingPrompt(r.k("bob"))
	r.must(err)
	r.must(owed.returnRequest())
	if row, _ := db.GetRequest(r.DB, rid); !ok || row.DeliveredAt.Valid {
		t.Fatal("still marked delivered after it was given back")
	}
	again, _, ok, err := r.waitingPrompt(r.k("bob"))
	if err != nil || !ok || again != text {
		t.Fatalf("the next start: %v %v %q", ok, err, again)
	}
}

func TestWaitingPromptIsTheTellTheNextTickWouldType(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	rid := r.ask(r.k("alice"), r.k(("bob")), "wake up", "ask")
	text, told, ok, err := r.waitingPrompt(r.k(("bob")))
	r.must(err)
	if !ok || !strings.HasPrefix(r.ids(text), "#1 from alice/lead, waiting for you:\nwake up\n") {
		t.Fatalf("%q", text)
	}
	if row, _ := db.GetRequest(r.DB, rid); !row.DeliveredAt.Valid {
		t.Fatal("not marked delivered before the launch")
	}
	r.must(told.finish("s7"))
	if n, _ := db.Cursor(r.DB, "notify:"+r.k("bob")); n != rid {
		t.Fatal(n)
	}
	if s, _ := db.NotifiedSession(r.DB, r.k(("bob"))); s != "s7" {
		t.Fatal(s)
	}
	r.must(db.MarkLanded(r.DB, rid)) // the resumed session read it: it leaves the line
	rid = r.ask(r.k("alice"), r.k(("bob")), "start fresh", "ask")
	_, told, _, _ = r.waitingPrompt(r.k(("bob")))
	r.must(told.finish("")) // a fresh start is recorded against the live session
	if s, _ := db.NotifiedSession(r.DB, r.k(("bob"))); s != "s1" {
		t.Fatal(s)
	}
}

func TestWakeSelectionDoesNotMarkTheRequestDelivered(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	rid := r.ask(r.k("alice"), agent, "wake up", "ask")
	selection, err := r.SelectWake(r.DB, agent)
	if err != nil || selection == nil || selection.Request.ID != rid || selection.ShownBefore {
		t.Fatalf("selection=%+v err=%v", selection, err)
	}
	if row, err := db.GetRequest(r.DB, rid); err != nil || row.DeliveredAt.Valid {
		t.Fatalf("selection changed delivery: %+v, %v", row, err)
	}
	selectedText, err := r.WakeText(r.DB, agent, selection)
	if err != nil {
		t.Fatal(err)
	}
	oldText, _, ok, err := r.waitingPrompt(agent)
	if err != nil || !ok || selectedText != oldText {
		t.Fatalf("selected=%q existing=%q ok=%v err=%v", selectedText, oldText, ok, err)
	}
}

func TestWakeToldRecordsItsBoardState(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	rid := r.ask(r.k("alice"), agent, "wake up", "ask")
	if err := r.RecordWakeTold(r.DB, agent, rid, "session"); err != nil {
		t.Fatal(err)
	}
	if got, err := db.Cursor(r.DB, "notify:"+agent); err != nil || got != rid {
		t.Fatalf("cursor=%d err=%v", got, err)
	}
	if got, err := db.NotifiedSession(r.DB, agent); err != nil || got != "session" {
		t.Fatalf("session=%q err=%v", got, err)
	}
	row, err := db.GetRequest(r.DB, rid)
	if err != nil || row.TypedAt.Valid {
		t.Fatalf("board recording wrote to request store: %+v, %v", row, err)
	}
}

// The task bob holds stays at the head of his queue once it has landed; the say behind it is what waits for the session that wakes him.
func TestWaitingPromptPassesOverAHeldTaskToTheSayBehindIt(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	held := r.task(r.k("bob"), r.k(("alice")), "the one bob holds")
	if _, err := db.MarkDelivered(r.DB, held); err != nil {
		t.Fatal(err)
	}
	r.must(db.MarkLanded(r.DB, held))
	say := r.ask("sys", r.k(("bob")), "T9 is unblocked", "say")
	text, _, ok, err := r.waitingPrompt(r.k(("bob")))
	r.must(err)
	if !ok || !strings.Contains(text, "T9 is unblocked") {
		t.Fatalf("%v %q", ok, text)
	}
	if row, _ := db.GetRequest(r.DB, say); !row.DeliveredAt.Valid {
		t.Fatal("the say was not marked delivered")
	}
}

// task opens a queued task for owner with the delivery request, as task new does.
func (r *rig) task(owner, opener, title string) int64 {
	r.t.Helper()
	tid, err := db.NewTask(r.DB, title, r.k(owner), r.k(opener), 0, db.DefaultPriority, "", 0, "")
	r.must(err)
	db.SetTaskQueued(r.DB, tid, r.k(opener))
	rid := r.ask(opener, owner, title, "task")
	r.must(db.LinkRequest(r.DB, tid, rid))
	return rid
}

func TestThePauseHoldsAnAgentsMessageToAnAgentAtItsPromptButNotAPersonsOrOneMidTurn(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	paused := hold.List{{Kind: hold.Paused}}
	r.Paused = func() hold.List { return paused }
	rid := r.ask(r.k("alice"), r.k(("bob")), "look at this", "ask")
	if got, _ := r.TellNow(r.DB, rid); !strings.Contains(got, "new work is paused") || len(r.term.typed) != 0 {
		t.Fatalf("an agent's message started a turn while paused: %q %v", got, r.term.typed)
	}
	if got, _ := r.TellNow(r.DB, r.ask(actor.OwnerKey, r.k(("bob")), "from the founder", "ask")); got != "sent" {
		t.Fatalf("the founder's message was held: %q", got)
	}
	r.must(sessiontest.Set(r.DB, r.k(("bob")), states.Running, 0, ""))
	if got, _ := r.TellNow(r.DB, r.ask(r.k("alice"), r.k(("bob")), "mid-turn", "ask")); got != "sent" {
		t.Fatalf("an agent mid-turn was not told: %q", got)
	}
	r.must(sessiontest.Set(r.DB, r.k(("bob")), states.Idle, 0, ""))
	paused = nil
	r.must(r.TellUndelivered(r.DB, r.k(("bob"))))
	if row, _ := db.GetRequest(r.DB, rid); !row.DeliveredAt.Valid {
		t.Fatal("the held message was not told after the pause")
	}
}

func TestThePauseHoldsATaskMidTurnTooButNotOneTheFounderSent(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.must(sessiontest.Set(r.DB, r.k(("bob")), states.Running, 0, ""))
	paused := hold.List{{Kind: hold.Paused}}
	r.Paused = func() hold.List { return paused }
	r.task(r.k("bob"), r.k(("alice")), "job")
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent || len(r.term.typed) != 0 {
		t.Fatalf("a task reached an agent mid-turn while paused: %v", r.term.typed)
	}
	paused = nil
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); !sent {
		t.Fatal("the held task was not told after the pause")
	}
	r2 := newRig(t)
	r2.agentUp(r.k("bob"))
	r2.Paused = func() hold.List { return hold.List{{Kind: hold.Paused}} }
	r2.task(r.k("bob"), actor.OwnerKey, "the founder's own")
	if sent, _ := r2.DeliverQueued(r2.DB, r.k(("bob"))); !sent {
		t.Fatal("a task the founder sent was held by the pause")
	}
}

// While paused, only the deliveries that pass the pause are told, alone; and the load's word for the pause, which the real gate gives
// an agent at its prompt, does not hold them.
func TestWhilePausedOnlyAPassedTaskIsToldAndThePausesLoadWordDoesNotHoldIt(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	paused := hold.List{{Kind: hold.Paused}}
	r.Paused = func() hold.List { return paused }
	r.LoadHeld = func(string) hold.List { return paused }
	r.task(r.k("bob"), r.k(("alice")), "the first job")
	second := r.task(r.k("bob"), r.k(("alice")), "the second job")
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent || len(r.term.typed) != 0 {
		t.Fatalf("told while paused: %v", r.term.typed)
	}
	_, err := db.AddEvent(r.DB, r.k(("bob")), db.PausePassed, db.KV{K: "request_id", V: second})
	r.must(err)
	r.must(db.PromoteToFront(r.DB, second))
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); !sent {
		t.Fatal("the passed task was held")
	}
	typed := strings.Join(r.term.typed, "\n")
	if !strings.Contains(r.named(typed), "the second job") || strings.Contains(r.named(typed), "the first job") {
		t.Fatalf("told: %q", typed)
	}
	r3 := newRig(t)
	r3.agentUp(r.k("bob"))
	r3.Paused = func() hold.List { return paused }
	r3.LoadHeld = func(string) hold.List { return paused }
	r3.task(r.k("bob"), actor.OwnerKey, "the founder's own")
	if sent, _ := r3.DeliverQueued(r3.DB, r.k(("bob"))); !sent {
		t.Fatal("the founder's task at the prompt was held by the pause")
	}
	r2 := newRig(t)
	r2.agentUp(r.k("bob"))
	r2.LoadHeld = func(string) hold.List { return busyList("the computer is busy right now") }
	r2.task(r.k("bob"), actor.OwnerKey, "the founder's own")
	if sent, _ := r2.DeliverQueued(r2.DB, r.k(("bob"))); sent {
		t.Fatal("the load's own hold let the founder's task through at the prompt")
	}
}

func busyList(cause string) hold.List { return hold.List{{Kind: hold.CPULimit, Cause: cause}} }

func TestAnyPersonsMessageIsUrgentNotOnlyTheOwners(t *testing.T) {
	for _, c := range []struct {
		requester string
		want      bool
	}{{actor.OwnerKey, true}, {"p2", true}, {"a3", false}, {"sys", false}} {
		if got := urgent(&db.Request{Requester: c.requester}); got != c.want {
			t.Errorf("urgent(requester %s) = %v, want %v", c.requester, got, c.want)
		}
	}
}

// A delivery names agents by name, never by key: who sent it, and an agent its text mentions.
func TestADeliveryNamesAgentsNotTheirKeys(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	out, err := r.Say(r.DB, SayIn{Target: r.k("bob"), Body: "ask " + addr.Ref(r.k("alice")) + " first", Requester: r.k("alice")})
	r.must(err)
	got := forReader(r.DB, r.k("bob"), tellText(r.DB, mustReq(r, out.RID), 1, nil, notParked, nil, "", "")) // as it is sent
	if keyRe := regexp.MustCompile(`\ba[0-9]+\b`); keyRe.MatchString(got) || !strings.Contains(got, " from alice/lead, waiting for you:\nask @alice/lead first") {
		t.Fatalf("%q", got)
	}
}

// Past its turn with its own subagents running, an agent is given no task, and the task's wait says so; once they end, or the
// background grace since the Stop that listed them is over, it is told.
func TestATaskWaitsForTheSubagentsItsOwnerRunsPastItsTurn(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	ts, err := db.TasksForRequest(r.DB, r.task(r.k("bob"), r.k("alice"), "job"))
	r.must(err)
	tid := ts[0].ID
	running, since := 2, r.clock
	r.Subagents = func(string) (int, int64) { return running, since }
	if sent, _ := r.DeliverQueued(r.DB, r.k("bob")); sent || len(r.term.typed) != 0 {
		t.Fatal("a task was given while its owner's subagents run")
	}
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, tid); rec == nil || rec.Able || !strings.Contains(rec.Why, "waits for its 2 subagents") {
		t.Fatalf("%+v", rec)
	}
	running, since = 1, r.clock-states.BgGraceS
	if r.SubagentWait(r.k("bob"), r.clock) != "" {
		t.Fatal("a subagent whose end was never heard holds past the grace")
	}
	running, since = 0, r.clock
	if sent, _ := r.DeliverQueued(r.DB, r.k("bob")); !sent {
		t.Fatal("not told once its subagents ended")
	}
}

func TestATaskTypedBehindTheHeadIsStartedWhenTheHeadEnds(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	first := r.task(r.k("bob"), r.k(("alice")), "first job")
	second := r.task(r.k("bob"), r.k(("alice")), "second job")
	sent, err := r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if !sent || !strings.HasPrefix(r.term.last(), "2 tasks waiting for you:") {
		t.Fatalf("%v %q", sent, r.term.last())
	}
	// the session echoes both back, so both have landed and the second only waits behind the first
	r.must(db.MarkLanded(r.DB, first))
	r.must(db.MarkLanded(r.DB, second))
	r.term.typed = nil
	_, err = r.exec("UPDATE tasks SET done_evidence = 'done' WHERE title = 'first job'")
	r.must(err)
	if _, _, err := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); err != nil {
		t.Fatal(err)
	}
	r.clock += BatchEveryS
	_, err = r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if typed := r.named(strings.Join(r.term.typed, "\n")); !strings.Contains(typed, "(second job) is yours now and was already given to you: start it") {
		t.Fatalf("the next task was never started: %q", typed)
	}
}

func TestMovedDaemonDeliveryUsesTheQueuedRequester(t *testing.T) {
	r := newRig(t)
	teamtest.Seed(t, r.home, "alice/worker")
	old, target, asker := r.k("bob"), r.k("alice/worker"), r.k("alice")
	rid := r.task(old, asker, "work")
	tasks, err := db.TasksForRequest(r.DB, rid)
	r.must(err)
	_, err = r.exec("UPDATE board_requests SET requester = 'sys' WHERE id = ?", rid)
	r.must(err)
	_, err = r.exec("UPDATE tasks SET owner = ? WHERE id = ?", target, tasks[0].ID)
	r.must(err)
	r.sendMovedTask(r.DB, tasks[0].ID, old, asker)
	row, err := db.GetTask(r.DB, tasks[0].ID)
	r.must(err)
	if row.Acting != target {
		t.Fatalf("owner: %s", row.Acting)
	}
	live, err := db.LiveDelivery(r.DB, tasks[0].ID, target)
	r.must(err)
	if live == nil || live.Requester != asker {
		t.Fatalf("moved delivery: %+v", live)
	}
}

func TestAMovedTaskToldInABatchWaitsForItsFreshSession(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	first := r.task(agent, r.k("alice"), "first")
	second := r.task(agent, r.k("alice"), "moved")
	if sent, err := r.DeliverQueued(r.DB, agent); err != nil || !sent {
		t.Fatalf("initial batch: %v %v", sent, err)
	}
	r.must(db.MarkLanded(r.DB, first))
	r.must(db.MarkLanded(r.DB, second))
	tasks, err := db.TasksForRequest(r.DB, second)
	r.must(err)
	_, err = r.exec("UPDATE tasks SET claim = 1 WHERE id = ?", tasks[0].ID)
	r.must(err)
	_, err = r.exec("UPDATE tasks SET done_evidence = 'done' WHERE title = 'first'")
	r.must(err)
	r.FreshHeld = func(q db.Q, agent string, rid int64) (bool, error) {
		task, _, err := db.CurrentTask(q, agent)
		if err != nil {
			return false, err
		}
		return workrefs.NeedsStart(q, task)
	}
	r.term.typed = nil
	if sent, err := r.DeliverQueued(r.DB, agent); err != nil || sent || len(r.term.typed) != 0 {
		t.Fatalf("old session received task: %v %v %v", sent, err, r.term.typed)
	}
	if id, _, err := db.CurrentTask(r.DB, agent); err != nil || id != tasks[0].ID {
		t.Fatalf("current %d: %v", id, err)
	}
	if cursor, err := db.Cursor(r.DB, "notify:"+agent); err != nil || cursor == second {
		t.Fatalf("cursor advanced to held request: %d %v", cursor, err)
	}
}

func TestAnUnstartedMovedTaskAtTheHeadWaitsForAFreshSession(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	rid := r.task(agent, r.k("alice"), "moved")
	tasks, err := db.TasksForRequest(r.DB, rid)
	r.must(err)
	_, err = r.exec("UPDATE tasks SET claim = 1 WHERE id = ?", tasks[0].ID)
	r.must(err)
	r.FreshHeld = func(q db.Q, agent string, rid int64) (bool, error) {
		task, _, err := db.CurrentTask(q, agent)
		if err != nil {
			return false, err
		}
		return workrefs.NeedsStart(q, task)
	}
	if sent, err := r.DeliverQueued(r.DB, agent); err != nil || sent || len(r.term.typed) != 0 {
		t.Fatalf("delivery: %v %v %v", sent, err, r.term.typed)
	}
	row, err := db.GetAgentState(r.DB, agent)
	r.must(err)
	if row.CurrentTask.Int64 != tasks[0].ID {
		t.Fatalf("current %v", row.CurrentTask)
	}
}

// A task whose branch has not reached the agent's machine is told to a live session only once it has: a first prompt leaves it out without
// marking it delivered, and a wake that has only that task waits.
func TestATaskWaitsForItsBranchToReachTheAgentsMachine(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	rid := r.task(agent, r.k("alice"), "handed on")
	brought := false
	r.BranchHeld = func(db.Q, string, int64) string {
		if brought {
			return ""
		}
		return "T1's branch is being brought to Air"
	}
	delivered := func() bool {
		row, err := db.GetRequest(r.DB, rid)
		r.must(err)
		return row.DeliveredAt.Valid
	}
	if sent, err := r.DeliverQueued(r.DB, agent); err != nil || sent || len(r.term.typed) != 0 {
		t.Fatalf("a live session was told the task before its branch was there: %v %v %v", sent, err, r.term.typed)
	}
	if _, _, ok, err := r.waitingPrompt(agent); err != nil || ok || delivered() {
		t.Fatalf("a first prompt carried or marked the task before its branch was there: %v %v, delivered %v", ok, err, delivered())
	}
	if why, err := r.TellNow(r.DB, rid); err != nil || !strings.Contains(why, "being brought") || delivered() {
		t.Fatalf("a task handed to the live session went ahead of its branch: %q %v, delivered %v", why, err, delivered())
	}
	if why := r.BranchWait(r.DB, agent); why == "" {
		t.Fatal("a wake that has only that task to start for would not wait")
	}
	brought = true
	if why := r.BranchWait(r.DB, agent); why != "" {
		t.Fatalf("a wake still waits with the branch there: %q", why)
	}
	if why, err := r.TellNow(r.DB, rid); err != nil || strings.Contains(why, "being brought") || strings.Contains(why, "already told") {
		t.Fatalf("the task was not told once its branch was there: %q %v", why, err)
	}
}

// A wake with something else to tell does not wait for the held task's branch: it goes on, and its prompt has the message and not the task.
func TestAWakeWithAMessageBesidesTheHeldTaskGoesOn(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	task := r.task(agent, r.k("alice"), "handed on")
	r.BranchHeld = func(_ db.Q, _ string, rid int64) string {
		if rid == task {
			return "T1's branch is being brought to Air"
		}
		return ""
	}
	_, err := db.AddRequest(r.DB, db.NewRequest{Requester: r.k("alice"), Target: agent, Body: "look at this first", Kind: "say"})
	r.must(err)
	if why := r.BranchWait(r.DB, agent); why != "" {
		t.Fatalf("a wake with a message waiting waits for the task: %q", why)
	}
	text, _, ok, err := r.waitingPrompt(agent)
	if err != nil || !ok || !strings.Contains(text, "look at this first") || strings.Contains(text, "handed on") {
		t.Fatalf("the first prompt: %q %v %v", text, ok, err)
	}
	if row, err := db.GetRequest(r.DB, task); err != nil || row.DeliveredAt.Valid {
		t.Fatalf("the held task was marked delivered: %+v %v", row, err)
	}
}
