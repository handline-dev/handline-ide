package supervisor

import (
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
)

func TestTellUndeliveredTypesWhatReachedAnAgentWhileItHadNoSession(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	msg := r.ask(r.k("alice"), r.k(("bob")), "while you slept", "ask")
	task := r.task(r.k("bob"), r.k(("alice")), "a task")
	r.must(r.TellUndelivered(r.DB, r.k(("bob"))))
	if got := r.term.last(); !strings.Contains(r.named(got), "#"+itoa(msg)+" from alice") {
		t.Fatalf("%q", got)
	}
	for _, typed := range r.term.typed {
		if strings.Contains(r.named(typed), "a task") {
			t.Fatalf("a task was told out of its turn: %q (#%d)", typed, task)
		}
	}
	// a closed agent is left to the wake
	sessiontest.Close(r.DB, r.k(("bob")), "")
	r.term.typed = nil
	r.ask(r.k("alice"), r.k(("bob")), "another", "ask")
	r.must(r.TellUndelivered(r.DB, r.k(("bob"))))
	if len(r.term.typed) != 0 {
		t.Fatal("typed at a closed agent")
	}
}

func itoa(n int64) string { return string(rune('0' + n)) }

func TestStartupSettlesOnlyTheSaysNothingTracksAndTypesPendingRows(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	owed := r.ask(r.k("alice"), r.k(("bob")), "sent minutes before the restart", "say") // never told
	told := r.ask(r.k("alice"), r.k(("bob")), "told by the old daemon", "say")
	db.MarkDelivered(r.DB, told)
	tracked := r.ask(r.k("alice"), r.k(("bob")), "written to a session, the ledger holds it", "say")
	batched := r.ask(r.k("alice"), r.k(("bob")), "written with another", "say")
	db.MarkDelivered(r.DB, tracked)
	db.MarkDelivered(r.DB, batched)
	for id, op := range map[int64]string{tracked: "request:" + itoa(tracked), batched: "request:" + itoa(batched-1) + "," + itoa(batched) + ",9"} {
		if _, err := r.DB.Exec("INSERT INTO operations(id, kind, state, agent, created_at, updated_at) VALUES(?, 'send', 'sent', ?, 1, 1)", "send:"+r.k("bob")+":"+op, r.k("bob")); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
	}
	asked := r.ask(r.k("alice"), r.k(("bob")), "old ask", "ask")
	db.MarkDelivered(r.DB, asked)
	r.must(r.SettleInterruptedSends(r.DB))
	state := func(id int64) string { row, _ := db.GetRequest(r.DB, id); return row.State }
	if state(told) != "landed" || state(owed) != "queued" || state(tracked) != "queued" || state(batched) != "queued" {
		t.Fatalf("told %s owed %s tracked %s batched %s", state(told), state(owed), state(tracked), state(batched))
	}
	// what is owed is told by the tick
	r.must(r.TellUndelivered(r.DB, r.k(("bob"))))
	if got := r.term.last(); !strings.Contains(r.named(got), "sent minutes before the restart") {
		t.Fatalf("an undelivered say was not told after the restart: %q", got)
	}
	if row, _ := db.GetRequest(r.DB, asked); row.State != "queued" || !row.TypedAt.Valid {
		t.Fatalf("an old told ask is treated as typed: %+v", row)
	}
}

func TestStartupLeavesAReservedWakeRequestUntouched(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	r.agentUp(agent)
	request := r.ask(r.k("alice"), agent, "waiting in a wake", "say")
	if _, err := db.MarkDelivered(r.DB, request); err != nil {
		t.Fatal(err)
	}
	if kept, err := db.KeepWakeLaunch(r.DB, db.WakeLaunch{Agent: agent, ID: "attempt", Request: request, Notices: "[]", At: 1}); err != nil || !kept {
		t.Fatalf("keep wake: %v %v", kept, err)
	}
	r.must(r.SettleInterruptedSends(r.DB))
	row, err := db.GetRequest(r.DB, request)
	if err != nil || row.State != "queued" || row.TypedAt.Valid {
		t.Fatalf("wake request after startup: %+v, %v", row, err)
	}
}

func TestWakeHidesOnlyItsOwnNotices(t *testing.T) {
	r := newRig(t)
	agent := r.k("bob")
	first, err := db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: agent, Body: "first", Kind: "say", Notice: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: agent, Body: "second", Kind: "say", Notice: true})
	if err != nil {
		t.Fatal(err)
	}
	r.must(db.MarkLanded(r.DB, first))
	r.must(db.MarkLanded(r.DB, second))
	if kept, err := db.KeepWakeLaunch(r.DB, db.WakeLaunch{Agent: agent, ID: "attempt", Notices: "[" + strconv.FormatInt(first, 10) + "]", At: 1}); err != nil || !kept {
		t.Fatalf("keep wake: %v %v", kept, err)
	}
	notices, err := db.PendingNotices(r.DB, agent)
	if err != nil || len(notices) != 1 || notices[0].ID != second {
		t.Fatalf("notices=%+v err=%v", notices, err)
	}
}

func TestSweepNoticesRunsTheStoppedAndDigestSweeps(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k(("bob")), Body: "T3 done by alice: ok", Kind: "say", Notice: true})
	r.turnEnded("bob", r.clock)
	r.must(r.SweepNotices(r.clock + 900))
	if !strings.Contains(r.term.last(), "Result digest - 1 result") {
		t.Fatalf("%q", r.term.last())
	}
}

func TestTheTextsOfAReply(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	q := r.ask(r.k("alice"), r.k(("bob")), "first line of the question\nsecond", "ask")
	out, _ := r.Say(r.DB, SayIn{Target: r.k(("alice")), Body: "the answer", Requester: r.k(("bob")), ParentID: q})
	head := mustReq(r, out.RID)
	if got := r.ids(inReplyTo(r.DB, head)); got != "in reply to #"+itoa(q)+": first line of the question" {
		t.Fatalf("%q", got)
	}
	if got := r.ids(tellText(r.DB, head, 1, nil, notParked, nil, "", "")); !strings.HasPrefix(r.named(got), "#2 from bob/lead (in reply to #1: first line of the question), waiting for you:\nthe answer\n") {
		t.Fatalf("%q", got)
	}
	r.must(db.SetQuote(r.DB, out.RID, "first line"))
	if got := r.ids(tellText(r.DB, mustReq(r, out.RID), 1, nil, notParked, nil, "", "")); !strings.HasPrefix(r.named(got), "#2 from bob/lead (in reply to #1: first line of the question), waiting for you:\n> first line\n\nthe answer\n") {
		t.Fatalf("the quote goes above the words: %q", got)
	}
	// parked and send-now tails
	other := mustReq(r, r.ask(r.k("alice"), r.k(("bob")), "x", "ask"))
	if got := r.ids(tellText(r.DB, other, 2, head, isParked, nil, "", "")); !strings.Contains(r.named(got), "[Queued behind #2, which is still open: the next task comes when you hand it on or finish it.]") {
		t.Fatalf("%q", got)
	}
	if got := r.ids(tellText(r.DB, other, 1, head, notParked, nil, "", "")); !strings.Contains(r.named(got), "[Sent now, ahead of #2, which is still open.]") {
		t.Fatalf("%q", got)
	}
	if states.MoreWaiting("ask", 2) != "2 more waiting - the next comes when you answer this one." || states.MoreWaiting("say", 3) != "" || states.MoreWaiting("task", 0) != "" {
		t.Fatal("more waiting")
	}
}

func mustReq(r *rig, id int64) *db.Request {
	row, err := db.GetRequest(r.DB, id)
	r.must(err)
	return row
}

func TestTheImagesFollowTheBodyAfterTheCut(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	head := mustReq(r, r.ask(r.k("alice"), r.k(("bob")), strings.Repeat("w", 500), "say"))
	lines := "[image 1: /h/attachments/a.png (image/png, 3 KB)]\n[image 2: /h/attachments/b.jpg (image/jpeg, 9 KB)]"
	got := tellText(r.DB, head, 1, nil, notParked, nil, lines, "")
	if !strings.Contains(got, strings.Repeat("w", 400)+"…\n"+lines+"\n") {
		t.Fatalf("%q", got)
	}
	if got := tellText(r.DB, head, 1, nil, notParked, nil, "", ""); strings.Contains(r.named(got), "[image") {
		t.Fatalf("%q", got)
	}
	tid, err := db.NewTask(r.DB, "write the docs", r.k(("bob")), r.k(("alice")), 0, db.DefaultPriority, "", 0, "")
	r.must(err)
	bare := r.ask(r.k("alice"), r.k(("bob")), "", "task")
	r.must(db.LinkRequest(r.DB, tid, bare))
	if got := tellText(r.DB, mustReq(r, bare), 1, nil, notParked, nil, "", ""); strings.Contains(r.named(got), "(empty)") || !strings.Contains(r.named(got), "Title: write the docs") {
		t.Fatalf("a task with no body shows its title: %q", got)
	}
	if got := batchText(r.DB, []*db.Request{mustReq(r, bare)}, nil, nil); strings.Contains(r.named(got), "(empty)") || !strings.Contains(r.named(got), "Title: write the docs") {
		t.Fatalf("%q", got)
	}
	empty := mustReq(r, r.ask(r.k("alice"), r.k(("bob")), "", "say"))
	if got := tellText(r.DB, empty, 1, nil, notParked, nil, lines, ""); strings.Contains(r.named(got), "(empty)") || !strings.Contains(r.named(got), "waiting for you:\n"+lines) {
		t.Fatalf("%q", got)
	}
}
