package supervisor

import (
	"encoding/json"
	"fmt"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestStalledOwnersQueuedRequestExplainsItsWait(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	rid := r.task(r.k("bob"), r.k("alice"), "first")
	tasks, err := db.TasksForRequest(r.DB, rid)
	r.must(err)
	if len(tasks) != 1 {
		t.Fatalf("linked tasks: %d", len(tasks))
	}
	tid := tasks[0].ID
	const holdsTask = true
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), tid, holdsTask))
	r.must(sessiontest.Set(r.DB, r.k("bob"), states.Stalled, 0, "session could not start"))
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, tid); rec == nil || rec.Able || !strings.Contains(rec.Why, "is stalled: session could not start") {
		t.Fatalf("stalled wait: %+v", rec)
	}
	r.must(sessiontest.Set(r.DB, r.k("bob"), states.Idle, 0, ""))
	r.must(r.SweepHolds(r.clock + 1))
	if rec := readHold(r.DB, tid); rec == nil || !rec.Able {
		t.Fatalf("recovered wait: %+v", rec)
	}
}

// carolLeadsBob registers carol beside bob.
func (r *rig) carolLeadsBob() { r.register("carol") }

// A request the CLI landed with its marks cleared (marked landed by a path that stamped none) is delivered: the task does not read as ready to send.
func TestALandedRequestWithNoDeliveryMarkIsNotAWait(t *testing.T) {
	r := newRig(t)
	r.carolLeadsBob()
	r.agentUp(r.k("bob"))
	rid := r.task(r.k("bob"), r.k("alice"), "first")
	_, err := r.DB.Exec("UPDATE board_requests SET state = 'landed', landed_at = ?, delivered_at = NULL, typed_at = NULL WHERE id = ?", r.clock, rid)
	r.must(err)
	r.must(r.SweepHolds(r.clock))
	if raw, _, _ := db.Meta(r.DB, "taskhold:1"); raw != "" {
		t.Fatalf("a landed request still reads as a wait: %s", raw)
	}
}

func TestSweepHoldsRecordsWhyEachTaskWaitsAndWarnsOnceWhenNothingIsInTheWay(t *testing.T) {
	r := newRig(t)
	r.carolLeadsBob()
	r.agentUp(r.k("bob"))
	a := r.newTask(r.k("bob"), r.k(("alice")), "first")
	b := r.newTask(r.k("bob"), r.k(("alice")), "second")
	db.SetCurrentTask(r.DB, r.k(("bob")), a, true)
	r.must(r.SweepHolds(r.clock))
	raw, _, _ := db.Meta(r.DB, "taskhold:1")
	if r.named(raw) != `{"why": "nothing is in the way - the daemon sends it on its next tick", "on": "owner", "able": true, "since": 100000, "able_since": 100000, "free_since": 100000}` {
		t.Fatalf("%s", raw)
	}
	raw, _, _ = db.Meta(r.DB, "taskhold:2")
	if r.named(raw) != `{"why": "behind T1, which bob holds (still open)", "on": "owner", "able": false, "since": 100000, "cause": {"kind":"behind_task","task":1}}` {
		t.Fatalf("%s", raw)
	}
	// blocked
	c := r.newTask(r.k("alice"), r.k(("alice")), "dep")
	db.AddBlock(r.DB, b, c)
	r.clock += 10
	r.must(r.SweepHolds(r.clock))
	raw, _, _ = db.Meta(r.DB, "taskhold:2")
	if r.named(raw) != `{"why": "blocked by T3 (alice)", "on": "task", "able": false, "since": 100010}` {
		t.Fatalf("%s", raw)
	}
	// able for five minutes: each wait is kept once as an event on its owner, and no one is told
	r.clock += AbleWarnS
	r.must(r.SweepHolds(r.clock))
	r.must(r.SweepHolds(r.clock + 1))
	missed := func(agent string) (n int) {
		r.must(r.DB.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND kind = 'delivery_missed'", r.k(agent)).Scan(&n))
		return n
	}
	var told int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE body LIKE '%missed delivery%' OR body LIKE '%has waited%'").Scan(&told))
	if missed("bob") != 1 || missed("alice") != 1 || told != 0 || !r.logged("T1: waited 5 min for an owner that looks able (nothing is in the way") {
		t.Fatalf("bob %d, alice %d, told %d, %v", missed("bob"), missed("alice"), told, r.logs)
	}
	if all, _ := db.FounderNotices(r.DB); len(all) != 0 {
		t.Fatalf("the founder is told: %v", all)
	}
	var payload string
	r.must(r.DB.QueryRow("SELECT payload FROM events WHERE agent = ? AND kind = 'delivery_missed'", r.k("bob")).Scan(&payload))
	if payload != `{"task_id": 1, "waited_s": 310, "why": "nothing is in the way - the daemon sends it on its next tick", "state": "IDLE", "held": ""}` {
		t.Fatalf("%s", payload)
	}
	// a finished task's line goes
	r.done(a, "ok")
	r.must(r.SweepHolds(r.clock + 2))
	if _, found, _ := db.Meta(r.DB, "taskhold:1"); found {
		t.Fatal("a done task still has a line")
	}
}

// Only a task waiting for delivery to an able owner is a missed delivery; a task that waits on purpose never raises the alarm.
func TestTheMissedDeliveryAlarmSkipsTasksThatWaitOnPurpose(t *testing.T) {
	exec := func(r *rig, query sqltext.SQL, args ...any) {
		_, err := r.DB.Exec(string(query), args...)
		r.must(err)
	}
	for _, c := range []struct {
		name  string
		wait  func(r *rig, tid int64)
		alarm bool
	}{
		{"waiting for delivery to an able owner", func(*rig, int64) {}, true},
		{"blocked by a task", func(r *rig, tid int64) { db.AddBlock(r.DB, tid, r.newTask(r.k("alice"), r.k(("alice")), "dep")) }, false},
		{"waiting on its open child", func(r *rig, tid int64) {
			_, err := db.NewTask(r.DB, "child", r.k(("alice")), r.k(("bob")), tid, db.DefaultPriority, "", 0, "")
			r.must(err)
		}, false},
		{"paused, waiting on a human", func(r *rig, tid int64) {
			db.AddBlock(r.DB, tid, r.newTask(actor.OwnerKey, r.k(("bob")), "decide"))
			db.AdvanceTaskTimeout(r.DB, tid, r.clock, 600)
			db.PauseTaskTimeout(r.DB, tid, r.clock)
		}, false},
		{"a draft", func(r *rig, tid int64) {
			exec(r, "UPDATE tasks SET queued_by = NULL, queued_at = NULL WHERE id = ?", tid)
		}, false},
		{"owned by the founder", func(r *rig, tid int64) { exec(r, "UPDATE tasks SET owner = 'human' WHERE id = ?", tid) }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			r.carolLeadsBob()
			r.agentUp(r.k("bob"))
			tid := r.newTask(r.k("bob"), r.k(("alice")), "job")
			c.wait(r, tid)
			r.must(r.SweepHolds(r.clock))
			r.must(r.SweepHolds(r.clock + AbleWarnS))
			var warned int
			r.must(r.DB.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'delivery_missed' AND json_extract(payload, '$.task_id') = ?", tid).Scan(&warned))
			if (warned == 1) != c.alarm || warned > 1 {
				t.Fatalf("alarm %v, %d told", c.alarm, warned)
			}
		})
	}
}

// A queued task an agent opened for itself, with no request out for it, is held while its owner is mid-turn, not able.
func TestASelfOpenedTaskWaitsOnItsOwnersTurn(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k("bob"), "mine")
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, tid); rec == nil || !rec.Able {
		t.Fatalf("an idle owner can take it: %+v", rec)
	}
	const contestable = true
	r.NoteHold(r.k("bob"), "its screen is not idle (mid-turn, or unreadable)", contestable)
	r.must(sessiontest.Set(r.DB, r.k("bob"), "RUNNING", 0, ""))
	r.must(r.SweepHolds(r.clock + 1))
	if rec := readHold(r.DB, tid); rec == nil || rec.Able || rec.Why != "its screen is not idle (mid-turn, or unreadable)" {
		t.Fatalf("held on the owner's turn: %+v", rec)
	}
	r.must(r.SweepHolds(r.clock + AbleWarnS + 1)) // the noted hold has gone stale; the running state still holds it
	r.must(r.SweepHolds(r.clock + 2*AbleWarnS + 2))
	if rec := readHold(r.DB, tid); rec == nil || rec.Able || !strings.Contains(rec.Why, "is mid-turn; it is told when the turn ends") {
		t.Fatalf("a running owner is a queue: %+v", rec)
	}
	var missed int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'delivery_missed'").Scan(&missed))
	if missed != 0 {
		t.Fatal("a held wait is a missed delivery")
	}
}

// A task waits for its owner's turn to end, unless it is one typed mid-turn (send-now): only then is a mid-turn owner a missed delivery,
// and a send-now task held for a fresh session says so on every tick, not only the tick that first held it.
func TestAMidTurnOwnerIsAMissedDeliveryOnlyForATaskTypedMidTurn(t *testing.T) {
	const current = true
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k("alice"), "job")
	rid, err := db.AddRequest(r.DB, db.NewRequest{Requester: r.k("alice"), Target: r.k("bob"), Body: "job", Kind: "task"})
	r.must(err)
	r.must(db.LinkRequest(r.DB, tid, rid))
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), tid, current))
	r.must(sessiontest.Set(r.DB, r.k("bob"), "RUNNING", 0, ""))
	hold := func() string {
		raw, _, _ := db.Meta(r.DB, fmt.Sprintf("taskhold:%d", tid))
		return r.named(raw)
	}
	warned := func() (n int) {
		r.must(r.DB.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'delivery_missed' AND json_extract(payload, '$.task_id') = ?", tid).Scan(&n))
		return n
	}
	sweep := func(times int, each func()) {
		for i := 0; i < times; i++ {
			r.clock += AbleWarnS / 2
			each()
			r.must(r.SweepHolds(r.clock))
		}
	}
	sweep(3, func() {})
	if warned() != 0 || !strings.Contains(hold(), `"why": "bob is mid-turn; it is told when the turn ends"`) {
		t.Fatalf("%d %s", warned(), hold())
	}
	ok, err := db.MarkSendNow(r.DB, rid)
	r.must(err)
	if !ok {
		t.Fatal("not marked send-now")
	}
	r.FreshHeld = func(db.Q, string, int64) (bool, error) { return true, nil }
	sweep(3, func() { _, err := r.TellNow(r.DB, rid); r.must(err) }) // the tick's TellUndelivered
	if warned() != 0 || !strings.Contains(hold(), `"why": "held for the fresh session that starts before it"`) {
		t.Fatalf("%d %s", warned(), hold())
	}
	sweep(3, func() {}) // nothing holds it now, and a send-now task is typed mid-turn
	if warned() != 1 {
		t.Fatalf("a send-now task left untyped mid-turn is a missed delivery: %d %s", warned(), hold())
	}
}

func TestAWaitOnTheOwnerIsFiledUnderItsAccountsWallOrCap(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	if c := r.ownerCause(r.DB, r.k(("bob"))); c != "owner" {
		t.Fatalf("nothing holds the account: %q", c)
	}
	r.life.wait = "full"
	if c := r.ownerCause(r.DB, r.k(("bob"))); c != "full" {
		t.Fatalf("no free slot: %q", c)
	}
	r.Waits = fakeWaits{limit: map[string]bool{r.k(("bob")): true}}
	if c := r.ownerCause(r.DB, r.k(("bob"))); c != "wall" {
		t.Fatalf("at its usage limit: %q", c)
	}
}

func TestAgentReasonNamesTheFirstGateInTheOrderItIsMet(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	if why, able := r.agentReason(r.DB, r.k(("bob")), r.clock); why != "" || !able {
		t.Fatalf("%q %v", why, able)
	}
	r.NoteHold(r.k("bob"), "its screen is not idle (mid-turn, or unreadable)", true)
	if why, able := r.agentReason(r.DB, r.k(("bob")), r.clock); why != "its screen is not idle (mid-turn, or unreadable)" || !able {
		t.Fatalf("%q %v", why, able)
	}
	_ = sessiontest.Set(r.DB, r.k(("bob")), "RUNNING", 0, "")
	if _, able := r.agentReason(r.DB, r.k(("bob")), r.clock); able {
		t.Fatal("a contestable screen reading is contested only when the state says idle")
	}
	db.SetCursor(r.DB, "clear_owed:"+r.k("bob"), 5)
	if why, _ := r.agentReason(r.DB, r.k(("bob")), r.clock); !strings.Contains(r.named(why), "owes a context clear first") {
		t.Fatal(why)
	}
	r.Stuck = fakeStuck{why: "bob is mid-turn - nothing is typed at a working agent"}
	if why, _ := r.agentReason(r.DB, r.k(("bob")), r.clock); !strings.Contains(r.named(why), "mid-turn") {
		t.Fatal(why)
	}
	r.NoteFailure(r.k("bob"), "the wake failed")
	if why, _ := r.agentReason(r.DB, r.k(("bob")), r.clock); why != "the wake failed" {
		t.Fatal(why)
	}
	if why, _ := r.agentReason(r.DB, r.k(("bob")), r.clock+HeldFreshS+1); why == "the wake failed" {
		t.Fatal("a stale failure is still told")
	}
}

func TestABusyAgentPastTheWindowGetsNoDigestUntilItsTurnEndsThenOne(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	for _, body := range []string{"T5 done by alice: it works", "T6 discarded by alice: not needed", "something else"} {
		db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k(("bob")), Body: body, Kind: "say", Notice: true})
	}
	_ = sessiontest.Set(r.DB, r.k(("bob")), "RUNNING", 0, "")
	for _, at := range []int64{10, 900, 5000} {
		r.must(r.SweepDigests(r.clock + at))
		if len(r.term.typed) != 0 {
			t.Fatalf("typed to a working agent %ds after its first notice", at)
		}
	}
	_ = sessiontest.Set(r.DB, r.k(("bob")), "IDLE", 0, "") // the turn ended
	r.turnEnded("bob", r.clock+5020)
	r.must(r.SweepDigests(r.clock + 5030))
	r.must(r.SweepDigests(r.clock + 5060))
	if len(r.term.typed) != 1 {
		t.Fatalf("one digest at the turn's end: %q", r.term.typed)
	}
	want := "Result digest - 3 results since "
	got := r.term.last()
	if !strings.Contains(got, want) || !strings.Contains(r.named(got), "shows one whole:\nT5 · alice · it works (#1)\nT6 · alice · discarded: not needed (#2)\nsomething else (#3)\n") {
		t.Fatalf("%q", got)
	}
	if left, _ := db.PendingNotices(r.DB, r.k(("bob"))); len(left) != 0 {
		t.Fatal("digested notices stay pending")
	}
}

func TestAnAgentThatWorkedSinceGetsItsDigestAtTheWindowNotBefore(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k(("bob")), Body: "T9 done by alice: ok", Kind: "say", Notice: true})
	r.turnEnded("bob", r.clock+30)
	r.must(r.SweepDigests(r.clock + 299))
	if len(r.term.typed) != 0 {
		t.Fatalf("typed before the window ran: %q", r.term.typed)
	}
	r.must(r.SweepDigests(r.clock + 300))
	if !strings.Contains(r.term.last(), "Result digest - 1 result since ") {
		t.Fatalf("%q", r.term.last())
	}
}

// An agent idle since before its notices landed is typed no digest of notices that ask nothing: they ride on its next delivery. One that
// asks it to act is still typed at its prompt.
func TestAnIdleAgentGetsNoDigestOfNoticesThatAskNothingUntilItsNextDelivery(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.turnEnded("bob", r.clock-60)
	db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k("bob"), Body: "T9 done by alice: ok", Kind: "say", Notice: true})
	if _, err := db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k("bob"), Body: "T4 comment by alice: see the log", Kind: "say", Notice: true}); err != nil {
		t.Fatal(err)
	}
	for _, at := range []int64{900, 5000, 86400} {
		r.must(r.SweepDigests(r.clock + at))
	}
	if len(r.term.typed) != 0 {
		t.Fatalf("an idle agent was typed notices that ask nothing: %q", r.term.typed)
	}
	r.clock += 86400
	out, err := r.Say(r.DB, SayIn{Target: r.k("bob"), Body: "what is left?", Requester: r.k("alice")})
	r.must(err)
	_, err = r.TellNow(r.DB, out.RID)
	r.must(err)
	if got := r.term.last(); !strings.Contains(got, "what is left?") || !strings.Contains(got, "Also: T9 done by alice: ok | T4 comment by alice: see the log") {
		t.Fatalf("the next delivery does not carry the notices: %q", got)
	}
	if left, _ := db.PendingNotices(r.DB, r.k("bob")); len(left) != 0 {
		t.Fatal("carried notices stay pending")
	}
}

func TestAnIdleAgentIsStillTypedTheDigestOfANoticeThatAsks(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.turnEnded("bob", r.clock-60)
	db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k("bob"), Body: "T9 done by alice: ok", Kind: "say", Notice: true})
	_, err := r.AskNotice(r.DB, r.k("bob"), "T5 (job), held by bob, has been doing past its 2h timeout. Do it.", "timebox")
	r.must(err)
	r.must(r.SweepDigests(r.clock + 900))
	if got := r.term.last(); !strings.Contains(got, "Result digest - 2 results since ") || !strings.Contains(got, "T5 (job), held by bob") {
		t.Fatalf("%q", got)
	}
}

func TestAnAgentAtItsPromptWithBackgroundWorkStillGetsItsDigest(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.must(db.SetCursor(r.DB, "bgwork:"+r.k("bob"), 1))
	db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k(("bob")), Body: "T9 done by alice: ok", Kind: "say", Notice: true})
	r.turnEnded("bob", r.clock)
	r.must(r.SweepDigests(r.clock + 300))
	if !strings.Contains(r.term.last(), "Result digest - 1 result since ") {
		t.Fatalf("the digest waited on background work: %q", r.term.typed)
	}
}

func TestDigestTextCapsItsLines(t *testing.T) {
	var rows []*db.Request
	for i := 0; i < 23; i++ {
		rows = append(rows, &db.Request{ID: int64(i + 1), Ref: fmt.Sprintf("%012x", i+1), Body: "T1 done by a: " + strings.Repeat("x", 100)})
		rows[i].LandedAt.Valid, rows[i].LandedAt.Int64 = true, 60
	}
	text := DigestText(newRig(t).DB, rows)
	lines := strings.Split(text, "\n")
	if len(lines) != 1+20+1 || lines[21] != "(+3 more: `hl inbox --all`)" {
		t.Fatalf("%d %q", len(lines), lines[21])
	}
	if !strings.HasSuffix(strings.Split(lines[1], " · ")[2], "… (msg_0000000)") {
		t.Fatalf("%q", lines[1])
	}
}

// fatalNotices is how many "is FATAL" requests the board wrote to who, by state.
func (r *rig) fatalNotices(who string) (total int) {
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ? AND requester = ? AND body LIKE '%is FATAL%'",
		who, db.NoticeRequester).Scan(&total))
	return total
}

func (r *rig) stoppedBob(kind string, tries int) {
	for i := 0; i < tries; i++ {
		_, _, err := sessionstate.Failed(r.DB, r.k("bob"), sessionstate.Cause{Kind: verdict.ParseStuckKind(kind), What: "starts failed 3 times"})
		r.must(err)
	}
}

func TestAStoppedAgentIsNoticedToWhoeverWaitsOnItOnlyOnceItNeedsAPersonAndOncePerSpell(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("alice"))
	r.agentUp(r.k("bob"))
	r.newTask(r.k("bob"), r.k("alice"), "bob's job")
	r.stoppedBob("start", verdict.MaxTries-1)
	r.must(r.SweepStopped(r.clock))
	if n := r.fatalNotices(r.k("alice")); n != 0 {
		t.Fatalf("told while it still retries: %d", n)
	}
	r.stoppedBob("start", 1)
	r.must(r.SweepStopped(r.clock + 1))
	var notice int64
	var said string
	r.must(r.DB.QueryRow("SELECT notice, body FROM requests WHERE target = ? AND body LIKE '%is FATAL%'", r.k("alice")).Scan(&notice, &said))
	if notice != 1 || !strings.Contains(said, "is FATAL: 3 starts failed 3 times") {
		t.Fatalf("notice %d %q", notice, said)
	}
	if len(r.term.typed) != 0 {
		t.Fatalf("a notice typed at once: %q", r.term.typed)
	}
	r.must(r.SweepStopped(r.clock + 2))
	if n := r.fatalNotices(r.k("alice")); n != 1 {
		t.Fatal("told twice in one spell")
	}
	r.must(sessiontest.Set(r.DB, r.k("bob"), "IDLE", 0, ""))
	r.must(r.SweepStopped(r.clock + 3))
	if n := r.fatalNotices(r.k("alice")); n != 1 {
		t.Fatalf("the notice is gone: %d", n)
	}
	r.stoppedBob("start", verdict.MaxTries)
	r.must(r.SweepStopped(r.clock + 4))
	if n := r.fatalNotices(r.k("alice")); n != 2 {
		t.Fatalf("a new spell is told afresh: %d", n)
	}
}

func TestAStopOnlyAPersonOrTheAccountEndsTellsNoOne(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("alice"))
	r.agentUp(r.k("bob"))
	r.newTask(r.k("bob"), r.k("alice"), "bob's job")
	r.stoppedBob("login", 1)
	r.must(r.SweepStopped(r.clock))
	if n := r.fatalNotices(r.k("alice")); n != 0 {
		t.Fatalf("a login stop was told: %d", n)
	}
}

func TestANoticeNotYetDeliveredIsTakenBackWhenTheAgentRunsAgainAndADeliveredOneIsLeft(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("alice"))
	r.agentUp(r.k("bob"))
	r.newTask(r.k("bob"), r.k("alice"), "bob's job")
	spell := func(how string, at int64) string {
		r.stoppedBob("start", verdict.MaxTries)
		r.must(r.SweepStopped(at))
		if how == "delivered" {
			_, err := r.DB.Exec("UPDATE board_requests SET delivered_at = 1 WHERE target = ? AND body LIKE '%is FATAL%' AND state = 'landed'", r.k("alice"))
			r.must(err)
		}
		r.must(sessiontest.Set(r.DB, r.k("bob"), "IDLE", 0, ""))
		r.must(r.SweepStopped(at + 1))
		var state string
		r.must(r.DB.QueryRow("SELECT state FROM requests WHERE target = ? AND body LIKE '%is FATAL%' ORDER BY id DESC LIMIT 1", r.k("alice")).Scan(&state))
		return state
	}
	if state := spell("undelivered", r.clock); state != "withdrawn" {
		t.Fatalf("an undelivered notice is %q", state)
	}
	if state := spell("delivered", r.clock+10); state != "landed" {
		t.Fatalf("a delivered notice was taken back: %q", state)
	}
}

func TestLandingSweepConfirmsFindsAndRetypes(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	db.SetAccount(r.DB, r.k(("bob")), "acct", "recorded")
	tr := filepath.Join(r.home, "s1.jsonl")
	r.sessions.transcripts = map[string]string{"s1": tr}
	os.WriteFile(tr, nil, 0o644)
	rid := r.ask(r.k("alice"), r.k(("bob")), "typed but unseen", "ask")
	r.TellNow(r.DB, rid)
	// the transcript does not show it yet and it was typed a moment ago: wait
	r.clock += 10
	r.must(r.LandingSweep(r.DB, r.k(("bob"))))
	if row, _ := db.GetRequest(r.DB, rid); row.State != "queued" || !row.TypedAt.Valid {
		t.Fatalf("%+v", row)
	}
	// past the wait it is owed again
	r.clock += LandingWaitS
	r.must(r.LandingSweep(r.DB, r.k(("bob"))))
	row, _ := db.GetRequest(r.DB, rid)
	if row.TypedAt.Valid || row.DeliveredAt.Valid {
		t.Fatalf("not owed again: %+v", row)
	}
	if !r.logged("request 1 never reached its transcript - typed again") {
		t.Fatal(r.logs)
	}
	// it lands
	r.TellNow(r.DB, rid)
	row, _ = db.GetRequest(r.DB, rid)
	line := `{"type":"queue-operation","operation":"enqueue","content":"` + row.Name(r.DB) + ` from alice, waiting for you:\ntyped but unseen"}` + "\n"
	os.WriteFile(tr, []byte(line), 0o644)
	r.must(r.LandingSweep(r.DB, r.k(("bob"))))
	if row, _ := db.GetRequest(r.DB, rid); row.State != "landed" || !row.LandedAt.Valid {
		t.Fatalf("%+v", row)
	}
}

func TestLandingTakesATypedLineAsLandedWhereTheVendorKeepsNoTranscript(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	db.SetAccount(r.DB, r.k(("bob")), "acct", "recorded")
	rid := r.ask(r.k("alice"), r.k(("bob")), "x", "ask")
	r.TellNow(r.DB, rid)
	r.must(r.LandingSweep(r.DB, r.k(("bob"))))
	if row, _ := db.GetRequest(r.DB, rid); row.State != "landed" {
		t.Fatalf("%+v", row)
	}
}

func TestAHeldCommentWaitsForTheSameWindowAsAnyNotice(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	if _, err := db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k(("bob")), Body: "T4 comment by alice: see the log", Kind: "say", Notice: true}); err != nil {
		t.Fatal(err)
	}
	r.turnEnded("bob", r.clock)
	r.must(r.SweepDigests(r.clock + 10))
	if len(r.term.typed) != 0 {
		t.Fatalf("a comment's tell skipped the window: %q", r.term.typed)
	}
	r.must(r.SweepDigests(r.clock + 900))
	if !strings.Contains(r.term.last(), "T4 comment by alice: see the log") {
		t.Fatalf("%q", r.term.last())
	}
}

// A gate is held by the daemon, not waiting for an agent: the hold sweep keeps no reason for it, so it reads as watching.
func TestTheHoldSweepLeavesAGateAlone(t *testing.T) {
	r := newRig(t)
	_, err := r.exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at, watch_vendor, watch_target, watch_until, " +
		"watch_label) VALUES(1, 'wait for CI', 'gate', 'bob', 1, 'bob', 1, 'github', 'o/r#7', 'ci', 'PR #7 CI')")
	r.must(err)
	r.must(r.SweepHolds(r.clock))
	if raw, _, _ := db.Meta(r.DB, "taskhold:1"); raw != "" {
		t.Fatalf("a gate is held: %s", raw)
	}
}

// A held notice in the digest keeps what happened, how long and what waits behind whole; only the title is cut, and what to do is left out.
func TestADigestLineCutsAHeldNoticesTitleNeverItsFacts(t *testing.T) {
	title := strings.Repeat("a long title ", 6)
	for _, c := range []struct{ text, want string }{
		{"T12 (" + title + "), held by handline.ui, has been doing past its 4h timeout. Behind it: T13 (queued), which T14 waits on. Do it, hand it on.",
			"has been doing past its 4h timeout. Behind it: T13 (queued), which T14 waits on. (msg_x)"},
		{"T12 (" + title + "), held by a, is queued, and T2 has waited on it for 2h. Start it, close it if its work is done.",
			"held by a, is queued, and T2 has waited on it for 2h. (msg_x)"},
		{"T12 (short), held by a, has been doing past its 90m timeout. Do it.", "T12 (short), held by a, has been doing past its 90m timeout. (msg_x)"},
		{"T12 (v1.2 ), held by b, x), held by a, has been doing past its 90m timeout. Do it.",
			"T12 (v1.2 ), held by b, x), held by a, has been doing past its 90m timeout. (msg_x)"},
	} {
		got := digestSummary(c.text, "msg_x")
		if !strings.HasSuffix(got, c.want) || !strings.HasPrefix(got, "T12 (") {
			t.Errorf("%q\nwant the end %q", got, c.want)
		}
		if strings.Contains(c.text, title) && !strings.Contains(got, "…") {
			t.Errorf("the title is cut: %q", got)
		}
	}
	// a cut that the facts leave room for fills the line exactly
	got := digestSummary("T12 ("+title+"), held by a, is queued, and T2 has waited on it for 2h. Start it.", "msg_x")
	if n := len([]rune(strings.TrimSuffix(got, " (msg_x)"))); n != ResultShown+30 && n != ResultShown+29 { // a cut on a space drops it
		t.Errorf("%d runes: %q", n, got)
	}
	// facts that leave no room still keep TitleMin of the title
	long := "T12 (" + strings.Repeat("abcdefghij", 4) + "), held by a, has been doing past its 4h timeout. Behind it: T13 (queued), which T14, T15, T16 " +
		"and 2 more wait on; T17 (queued), which T18 waits on; T19 (queued); +2 more. Do it."
	if got := digestSummary(long, "msg_x"); !strings.HasPrefix(got, "T12 (abcdefghijabcdefghij…), held by a,") {
		t.Errorf("%q", got)
	}
	// a cut that lands on a space drops the space before the ellipsis
	facts := "held by a, is queued, and T2 has waited on it for 2h."
	keep := ResultShown + 30 - len(facts) - len("12") - 7
	spaced := "T12 (" + strings.Repeat("x", keep-1) + " yyyyyyyyyy), " + facts + " Start it."
	if got := digestSummary(spaced, "msg_x"); !strings.HasPrefix(got, "T12 ("+strings.Repeat("x", keep-1)+"…), ") {
		t.Errorf("%q", got)
	}
}

// A fresh start's wake prompt carrying the founder's answer is typed before its session has an id on record: the session its hooks
// report lands it, and once its task waits on another, it is not nudged.
func TestAFreshStartsWakePromptLandsByItsHooksSessionAndItsBlockedTaskIsNotNudged(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	db.SetAccount(r.DB, r.k("bob"), "acct", "recorded")
	r.sessions.live = ""
	tr, old := filepath.Join(r.home, "s9.jsonl"), filepath.Join(r.home, "s0.jsonl")
	r.sessions.transcripts = map[string]string{"s9": tr, "s0": old}
	for _, f := range []string{tr, old} {
		r.must(os.WriteFile(f, nil, 0o644))
	}
	// the session before the relaunch reported last, then the relaunch began
	must(db.AddEvent(r.DB, r.k("bob"), "Stop", db.KV{K: "session_id", V: "s0"}))
	must(db.AddEvent(r.DB, r.k("bob"), "launching"))
	head := r.task("bob", r.k("alice"), "the job")
	must(db.AddEvent(r.DB, r.k("bob"), "task_turn_pop", db.KV{K: "request_id", V: head}, db.KV{K: "agent", V: "p1"}))
	r.DeliverQueued(r.DB, r.k("bob"))
	if row, _ := db.GetRequest(r.DB, head); !row.TypedAt.Valid || row.TypedSess.String != "" {
		t.Fatalf("typed with no session on record: %+v", row)
	}
	row, _ := db.GetRequest(r.DB, head)
	r.must(os.WriteFile(tr, []byte(`{"type":"user","message":{"content":"`+row.Name(r.DB)+` from alice, waiting for you:\nthe job"}}`+"\n"), 0o644))
	tasks, _ := db.TasksForRequest(r.DB, head)
	other := must(db.NewTask(r.DB, "other", r.k("alice"), r.k("alice"), 0, db.DefaultPriority, "", 0, ""))
	r.must(db.AddBlock(r.DB, tasks[0].ID, other))
	state := mustState(r, r.k("bob"))
	if f := r.forgottenResolve(r.DB, r.k("bob"), state, r.clock+700); f == nil {
		t.Fatal("the founder's answer not yet read is nudged whatever its task waits on")
	}
	r.clock += LandingWaitS + 1
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	if row, _ := db.GetRequest(r.DB, head); row.State == "landed" || !row.TypedAt.Valid {
		t.Fatalf("while the new session has reported nothing, it waits: neither landed nor typed again (not looked for in s0): %+v", row)
	}
	must(db.AddEvent(r.DB, r.k("bob"), "SessionStart", db.KV{K: "session_id", V: "s9"}))
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	if row, _ := db.GetRequest(r.DB, head); row.State != "landed" {
		t.Fatalf("its hooks' session shows it: %+v", row)
	}
	if f := r.forgottenResolve(r.DB, r.k("bob"), state, r.clock+700); f != nil {
		t.Fatalf("read, and its task waits on another: not nudged: %+v", f)
	}
}

func TestLandingUsesTheCurrentLaunchDespiteHookReordering(t *testing.T) {
	for _, replay := range []bool{false, true} {
		t.Run(map[bool]string{false: "start before launching", true: "old start replayed"}[replay], func(t *testing.T) {
			r := newRig(t)
			r.agentUp(r.k("bob"))
			r.must(db.SetAccount(r.DB, r.k("bob"), "acct", "recorded"))
			r.sessions.live = ""
			old, current := filepath.Join(r.home, "old.jsonl"), filepath.Join(r.home, "new.jsonl")
			r.sessions.transcripts = map[string]string{"old": old, "new": current}
			r.must(os.WriteFile(old, nil, 0o644))
			must(db.AddEvent(r.DB, r.k("bob"), "session_prepared", db.KV{K: "launch", V: "new"}))
			must(db.AddEvent(r.DB, r.k("bob"), "SessionStart", db.KV{K: "handline_launch", V: "new"}, db.KV{K: "session_id", V: "new"}))
			if replay {
				must(db.AddEvent(r.DB, r.k("bob"), "SessionStart", db.KV{K: "handline_launch", V: "old"}, db.KV{K: "session_id", V: "old"}))
			} else {
				must(db.AddEvent(r.DB, r.k("bob"), "launching", db.KV{K: "prepared_before", V: 0}))
			}
			rid := r.ask(r.k("alice"), r.k("bob"), "are you there", "say")
			text, told, ok, err := r.waitingPrompt(r.k("bob"))
			r.must(err)
			if !ok {
				t.Fatal("nothing waits")
			}
			r.must(told.finish(""))
			line, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": text}})
			r.must(os.WriteFile(current, append(line, '\n'), 0o644))
			r.must(r.LandingSweep(r.DB, r.k("bob")))
			row, err := db.GetRequest(r.DB, rid)
			if err != nil || row.State != db.Landed {
				t.Fatalf("request=%+v err=%v", row, err)
			}
		})
	}
}

func TestLandingWaitsWhileANewLaunchIsNotPrepared(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.must(db.SetAccount(r.DB, r.k("bob"), "acct", "recorded"))
	r.sessions.live = ""
	old := filepath.Join(r.home, "old.jsonl")
	r.sessions.transcripts = map[string]string{"old": old}
	oldPrepared := must(db.AddEvent(r.DB, r.k("bob"), "session_prepared", db.KV{K: "launch", V: "old"}))
	must(db.AddEvent(r.DB, r.k("bob"), "SessionStart", db.KV{K: "handline_launch", V: "old"}, db.KV{K: "session_id", V: "old"}))
	must(db.AddEvent(r.DB, r.k("bob"), "launching", db.KV{K: "prepared_before", V: oldPrepared}))
	rid := r.ask(r.k("alice"), r.k("bob"), "are you there", "say")
	text, told, ok, err := r.waitingPrompt(r.k("bob"))
	r.must(err)
	if !ok {
		t.Fatal("nothing waits")
	}
	r.must(told.finish(""))
	line, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": text}})
	r.must(os.WriteFile(old, append(line, '\n'), 0o644))
	r.clock += LandingWaitS + 1
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	row, err := db.GetRequest(r.DB, rid)
	if err != nil || row.State == db.Landed || !row.TypedAt.Valid {
		t.Fatalf("request=%+v err=%v", row, err)
	}
	current := filepath.Join(r.home, "new.jsonl")
	r.sessions.transcripts["new"] = current
	r.must(os.WriteFile(current, append(line, '\n'), 0o644))
	must(db.AddEvent(r.DB, r.k("bob"), "session_prepared", db.KV{K: "launch", V: "new"}))
	must(db.AddEvent(r.DB, r.k("bob"), "SessionStart", db.KV{K: "handline_launch", V: "new"}, db.KV{K: "session_id", V: "new"}))
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	row, err = db.GetRequest(r.DB, rid)
	if err != nil || row.State != db.Landed {
		t.Fatalf("new session: request=%+v err=%v", row, err)
	}
}

// A say the wake prompt carries stays queued until the woken session's transcript shows it, and lands then.
func TestASayTheWakePromptCarriesLandsOnceItsTranscriptShowsIt(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	db.SetAccount(r.DB, r.k("bob"), "acct", "recorded")
	tr := filepath.Join(r.home, "s1.jsonl")
	r.sessions.transcripts = map[string]string{"s1": tr}
	r.must(os.WriteFile(tr, nil, 0o644))
	rid := r.ask(r.k("alice"), r.k("bob"), "are you there", "say")
	text, told, ok, err := r.waitingPrompt(r.k("bob"))
	r.must(err)
	if !ok {
		t.Fatal("nothing waits")
	}
	r.must(told.finish("")) // a fresh start
	if row, _ := db.GetRequest(r.DB, rid); row.State != "queued" || !row.TypedAt.Valid || row.LandedAt.Valid {
		t.Fatalf("closed before its transcript showed it: %+v", row)
	}
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	if row, _ := db.GetRequest(r.DB, rid); row.State != "queued" {
		t.Fatalf("landed with nothing in its transcript: %+v", row)
	}
	line, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": text}})
	r.must(os.WriteFile(tr, append(line, '\n'), 0o644))
	r.clock += 3
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	if row, _ := db.GetRequest(r.DB, rid); row.State != db.Landed || !row.LandedAt.Valid {
		t.Fatalf("%+v", row)
	}
}

func TestWakeShownReadsOnlyTheNamedSession(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	rid := r.ask(r.k("alice"), agent, "are you there", "say")
	text, _, ok, err := r.waitingPrompt(agent)
	if err != nil || !ok {
		t.Fatalf("waiting prompt: %v %v", ok, err)
	}
	old := filepath.Join(r.home, "old.jsonl")
	newer := filepath.Join(r.home, "new.jsonl")
	line, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": text}})
	if err != nil {
		t.Fatal(err)
	}
	r.must(os.WriteFile(old, append(line, '\n'), 0o644))
	r.must(os.WriteFile(newer, nil, 0o644))
	r.sessions.transcripts = map[string]string{"old": old, "new": newer}
	if shown, err := r.WakeShown(r.DB, rid, "old", "account"); err != nil || !shown {
		t.Fatalf("old shown=%v err=%v", shown, err)
	}
	if shown, err := r.WakeShown(r.DB, rid, "new", "account"); err != nil || shown {
		t.Fatalf("new shown=%v err=%v", shown, err)
	}
}

func TestAStoppedTempWithNoWorkIsNoticedToTheAgentItWasHiredFrom(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("alice"))
	seat, err := team.NewSeat(r.DB, r.k("alice"), r.clock)
	r.must(err)
	r.agentUp(seat)
	r.must(sessiontest.Set(r.DB, seat, "IDLE", 0, ""))
	for i := 0; i < verdict.MaxTries; i++ {
		_, _, err := sessionstate.Failed(r.DB, seat, sessionstate.Cause{Kind: verdict.StuckStart, What: "starts failed 3 times"})
		r.must(err)
	}
	r.must(r.SweepStopped(r.clock))
	if n := r.fatalNotices(r.k("alice")); n != 1 {
		t.Fatalf("the parent is not noticed: %d", n)
	}
}
