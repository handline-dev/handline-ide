package db

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

func ask(t *testing.T, q Q, from, to, body, kind string) int64 {
	t.Helper()
	rid, err := AddRequest(q, NewRequest{Requester: from, Target: to, Body: body, Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	return rid
}

func TestHoldHeadMakesOnlyAnEligibleHeadCurrent(t *testing.T) {
	const setCurrent = true
	q := open(t)
	_, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', 'b', 'a', 1), (2, 'two', 'b', 'a', 1)")
	must(t, err)
	rid := ask(t, q, "a", "b", "work", "task")
	must(t, LinkRequest(q, 1, rid))
	must(t, SetCurrentTask(q, "b", 2, setCurrent))
	must(t, HoldHead(q, "b"))
	if id, _, _ := CurrentTask(q, "b"); id != 2 {
		t.Fatalf("replaced open current task: %d", id)
	}
	_, err = q.Exec("UPDATE tasks SET done_evidence = 'done', done_at = 1 WHERE id = 2")
	must(t, err)
	must(t, HoldHead(q, "b"))
	if id, _, _ := CurrentTask(q, "b"); id != 1 {
		t.Fatalf("did not hold head: %d", id)
	}
}

func TestChangingCurrentTaskForgetsOnlyTheOpenSessionsClaim(t *testing.T) {
	const setCurrent, clearCurrent = true, false
	q := open(t)
	_, err := q.Exec("INSERT INTO nodes(id, joined_at) VALUES('n', 1)")
	must(t, err)
	_, err = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', 'b', 'a', 1), (2, 'two', 'b', 'a', 1)")
	must(t, err)
	_, err = q.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at, session) VALUES('b', 'n', 'h', 1, 's')")
	must(t, err)
	_, err = q.Exec("INSERT INTO session_claims(session, node, agent, task, claim) VALUES('s', 'n', 'b', 1, 0)")
	must(t, err)
	must(t, SetCurrentTask(q, "b", 1, setCurrent))
	// The session's original claim was registered before the task became current.
	_, err = q.Exec("INSERT OR REPLACE INTO session_claims(session, node, agent, task, claim) VALUES('s', 'n', 'b', 1, 0)")
	must(t, err)
	must(t, SetCurrentTask(q, "b", 1, setCurrent))
	var count int
	must(t, q.QueryRow("SELECT COUNT(*) FROM session_claims WHERE session = 's'").Scan(&count))
	if count != 1 {
		t.Fatal("same task forgot its session")
	}
	must(t, SetCurrentTask(q, "b", 0, clearCurrent))
	must(t, q.QueryRow("SELECT COUNT(*) FROM session_claims WHERE session = 's'").Scan(&count))
	if count != 1 {
		t.Fatal("clearing current task forgot its session")
	}
	must(t, SetCurrentTask(q, "b", 2, setCurrent))
	must(t, q.QueryRow("SELECT COUNT(*) FROM session_claims WHERE session = 's'").Scan(&count))
	if count != 0 {
		t.Fatal("new task kept the old session's claim")
	}
}

func TestHoldHeadLosesToAConcurrentTaskChange(t *testing.T) {
	const setCurrent = true
	for _, change := range []string{"current", "handoff", "close", "block", "withdraw"} {
		t.Run(change, func(t *testing.T) {
			q := open(t)
			_, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', 'b', 'a', 1), (2, 'two', 'b', 'a', 1)")
			must(t, err)
			rid := ask(t, q, "a", "b", "work", "task")
			must(t, LinkRequest(q, 1, rid))
			tx, err := q.(*sql.DB).Begin()
			must(t, err)
			switch change {
			case "current":
				must(t, SetCurrentTask(tx, "b", 2, setCurrent))
			case "handoff":
				_, err = tx.Exec("UPDATE tasks SET owner = 'c' WHERE id = 1")
				must(t, err)
			case "close":
				_, err = tx.Exec("UPDATE tasks SET done_evidence = 'done' WHERE id = 1")
				must(t, err)
			case "block":
				_, err = tx.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
				must(t, err)
			case "withdraw":
				_, err = store.ExecRequests(tx, "UPDATE @requests SET state = 'withdrawn' WHERE id = ?", rid)
				must(t, err)
			}
			finished := make(chan error, 1)
			read := make(chan struct{})
			proceed := make(chan struct{})
			go func() { finished <- holdHead(q, "b", func() { close(read); <-proceed }) }()
			<-read
			must(t, tx.Commit())
			close(proceed)
			must(t, <-finished)
			current, held, err := CurrentTask(q, "b")
			must(t, err)
			if change == "current" && (!held || current != 2) || change != "current" && held {
				t.Fatalf("current %d held %v", current, held)
			}
		})
	}
}

func TestHoldHeadSkipsWaitingTaskEvenWhenItsHeadIsAPersonsAnswer(t *testing.T) {
	q := open(t)
	_, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', 'b', 'a', 1), (2, 'blocker', 'c', 'a', 1)")
	must(t, err)
	_, err = q.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	must(t, err)
	rid := ask(t, q, "a", "b", "answer", "task")
	must(t, LinkRequest(q, 1, rid))
	_, err = q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'p1', 'task_turn_pop', ?)", `{"task_id":1,"agent":"p1","request_id":`+itoa(rid)+`}`)
	must(t, err)
	head, err := EffectiveTaskHead(q, "b")
	must(t, err)
	if head == nil || head.ID != rid {
		t.Fatalf("answer is not the head: %+v", head)
	}
	must(t, HoldHead(q, "b"))
	if id, held, err := CurrentTask(q, "b"); err != nil || held {
		t.Fatalf("held waiting task %d: %v", id, err)
	}
}

func TestAnAskQueuesInOrderAndASayIsNeverTheHead(t *testing.T) {
	q := open(t)
	say := ask(t, q, "a", "b", "psst", "say")
	first := ask(t, q, "a", "b", "one", "ask")
	second := ask(t, q, "c", "b", "two", "ask")
	head, _ := HeadOfQueue(q, "b", 0)
	if head == nil || head.ID != first {
		t.Fatalf("head %+v", head)
	}
	if h, _ := HeadOfQueue(q, "b", first); h == nil || h.ID != second {
		t.Fatalf("head after skipping %+v", h)
	}
	pend, _ := SendNowPending(q, "b")
	if len(pend) != 1 || pend[0].ID != say {
		t.Fatalf("a say is told at once: %+v", pend)
	}
	PromoteToFront(q, second)
	if h, _ := HeadOfQueue(q, "b", 0); h.ID != second {
		t.Fatalf("promoted request is not first: %d", h.ID)
	}
	if r, _ := GetRequest(q, first); r.ChainID.String != itoa(first) {
		t.Fatalf("a request with no parent starts its own chain: %q", r.ChainID.String)
	}
}

func TestDeliveryThenLandingMovesARequestOutOfTheQueue(t *testing.T) {
	q := open(t)
	rid := ask(t, q, "a", "b", "hi", "ask")
	if ok, _ := MarkDelivered(q, rid); !ok {
		t.Fatal("not delivered")
	}
	MarkTyped(q, rid, "s1")
	if rows, _ := AwaitingLanding(q, "b"); len(rows) != 1 {
		t.Fatal("typed, not landed, is awaited")
	}
	OweAgain(q, rid)
	if r, _ := GetRequest(q, rid); r.DeliveredAt.Valid || r.TypedAt.Valid {
		t.Fatal("owed again keeps its marks")
	}
	MarkDelivered(q, rid)
	MarkTyped(q, rid, "s1")
	MarkLanded(q, rid)
	r, _ := GetRequest(q, rid)
	if r.State != "landed" || !r.LandedAt.Valid {
		t.Fatalf("%+v", r)
	}
	if ok, _ := MarkDelivered(q, rid); ok {
		t.Fatal("a landed request is delivered again")
	}
}

// A retyped request clears its marks; the CLI can still land it from a prompt it queued mid-turn, with no delivery stamping them again.
func TestARetypedRequestThatLandsReadsAsDelivered(t *testing.T) {
	q := open(t)
	rid := ask(t, q, "a", "b", "hi", "ask")
	_, err := MarkDelivered(q, rid)
	must(t, err)
	must(t, MarkTyped(q, rid, "s1"))
	must(t, OweAgain(q, rid))
	must(t, MarkSeenLanded(q, rid))
	r, _ := GetRequest(q, rid)
	if r.State != "landed" || !r.DeliveredAt.Valid {
		t.Fatalf("landed with no delivered_at: %+v", r)
	}
}

// The CLI's echo can land a request before the send records its typing: the typing is still recorded, once.
func TestATypingRecordedAfterTheLandingIsKeptOnce(t *testing.T) {
	q := open(t)
	rid := ask(t, q, "a", "b", "hi", "say")
	MarkDelivered(q, rid)
	MarkLanded(q, rid)
	MarkTyped(q, rid, "s1")
	first, _ := GetRequest(q, rid)
	if !first.TypedAt.Valid || first.TypedSess.String != "s1" {
		t.Fatalf("%+v", first)
	}
	MarkTyped(q, rid, "s2")
	if r, _ := GetRequest(q, rid); r.TypedSess.String != "s1" {
		t.Fatalf("a landed request's typing is not moved: %+v", r)
	}
}

func TestClosingARequestKeepsItsVerdictAsTheReasonOnceAndWritesNoAnswerRow(t *testing.T) {
	q := open(t)
	rid := ask(t, q, "a", "b", "q?", "ask")
	ok, err := CloseIfQueued(q, rid, "done", "yes")
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := CloseIfQueued(q, rid, "done", "again"); ok {
		t.Fatal("closed twice")
	}
	if r, _ := GetRequest(q, rid); r.State != "landed" || r.Reason.String != "yes" {
		t.Fatalf("%+v", r)
	}
	var n int
	q.QueryRow("SELECT COUNT(*) FROM requests WHERE requester = 'b' AND target = 'a'").Scan(&n)
	if n != 0 {
		t.Fatalf("%d answer rows: a close writes none", n)
	}
}

func TestATypedRequestClosedBeforeItsLandingIsSeenLandsAtItsTyping(t *testing.T) {
	q := open(t)
	say, refused, gone, untyped := ask(t, q, "a", "b", "typed", "say"), ask(t, q, "a", "b", "refused", "ask"),
		ask(t, q, "a", "b", "taken back", "say"), ask(t, q, "a", "b", "untyped", "say")
	for _, rid := range []int64{say, refused, gone} {
		if _, err := MarkDelivered(q, rid); err != nil {
			t.Fatal(err)
		}
		if err := MarkTyped(q, rid, "s1"); err != nil {
			t.Fatal(err)
		}
	}
	Now = func() int64 { return 1500 } // closed later than typed
	for rid, state := range map[int64]string{say: "done", refused: "rejected", gone: "withdrawn", untyped: "done"} {
		if ok, err := CloseIfQueued(q, rid, state, ""); !ok || err != nil {
			t.Fatal(rid, ok, err)
		}
	}
	for _, rid := range []int64{say, refused} {
		if r, _ := GetRequest(q, rid); r.State != Landed || r.LandedAt.Int64 != 1000 || r.StateAt.Int64 != 1500 {
			t.Fatalf("lands at its typing: %+v", r)
		}
	}
	for _, rid := range []int64{gone, untyped} {
		if r, _ := GetRequest(q, rid); r.LandedAt.Valid {
			t.Fatalf("never seen to arrive, so no landing: %+v", r)
		}
	}
}

func TestADecisionTaskStaysOpenWhenItsCardLeavesTheQueue(t *testing.T) {
	q := open(t)
	tid, _ := NewTask(q, "decide", actor.OwnerKey, "a", 0, DefaultPriority, "", 0, "")
	card := ask(t, q, "a", actor.OwnerKey, "which?", "ask")
	LinkRequest(q, tid, card)
	if ids, _ := OpenDecisionCardIDs(q, "a", "", nil); len(ids) != 1 || ids[0] != card {
		t.Fatal(ids)
	}
	CloseIfQueued(q, card, "done", "the first")
	if task, _ := GetTask(q, tid); task.Ended() {
		t.Fatalf("a decision ends by task.done, not by its card: %+v", task)
	}
}

func TestASayOnATaskThatLandsLeavesTheTaskSentNoMore(t *testing.T) {
	q := open(t)
	tid, _ := NewTask(q, "work", "b", "a", 0, DefaultPriority, "", 0, "")
	rid := ask(t, q, "a", "b", "how is it going?", "say")
	LinkRequest(q, tid, rid)
	if task, _ := GetTask(q, tid); !task.SentAt.Valid {
		t.Fatal("a queued say marks the task sent")
	}
	MarkDelivered(q, rid)
	if err := MarkLanded(q, rid); err != nil {
		t.Fatal(err)
	}
	if task, _ := GetTask(q, tid); task.SentAt.Valid {
		t.Fatalf("a landed say still marks its task sent: %+v", task)
	}
}

func TestATaskDeliveryIsHeldUntilItsTaskEnds(t *testing.T) {
	q := open(t)
	tid, _ := NewTask(q, "work", "b", "a", 0, DefaultPriority, "", 0, "")
	rid := ask(t, q, "a", "b", "do it", "task")
	LinkRequest(q, tid, rid)
	if task, _ := GetTask(q, tid); !task.SentAt.Valid {
		t.Fatal("a queued delivery marks the task sent")
	}
	MarkDelivered(q, rid)
	MarkLanded(q, rid)
	if rows, _ := QueuedFor(q, "b"); len(rows) != 1 {
		t.Fatalf("the held delivery leaves the queue: %d", len(rows))
	}
	if r, _ := LiveDelivery(q, tid, "b"); r == nil || r.ID != rid {
		t.Fatal("no live delivery")
	}
	if task, _ := GetTask(q, tid); !task.DeliveredAt.Valid {
		t.Fatal("landing stamps the task delivered")
	}
	if _, err := MarkTaskDone(q, tid, "abc"); err != nil {
		t.Fatal(err)
	}
	if rows, _ := QueuedFor(q, "b"); len(rows) != 0 {
		t.Fatalf("an ended task stays in the queue: %d", len(rows))
	}
}

func TestNoticesAreBornLandedAndWaitForADigest(t *testing.T) {
	q := open(t)
	n, _ := AddRequest(q, NewRequest{Requester: NoticeRequester, Target: "b", Body: "T1 done by x: ok", Kind: "say", Notice: true})
	r, _ := GetRequest(q, n)
	if r.State != "landed" || !r.LandedAt.Valid || r.DeliveredAt.Valid {
		t.Fatalf("%+v", r)
	}
	waiting, _ := AgentsWithNotices(q)
	if len(waiting) != 1 || waiting[0].Agent != "b" || waiting[0].Since != 1000 {
		t.Fatal(waiting)
	}
	MarkNoticesDigested(q, []int64{n})
	if p, _ := PendingNotices(q, "b"); len(p) != 0 {
		t.Fatal("still pending")
	}
}

func TestAStandingDenialIsTheSameMessageRefusedBefore(t *testing.T) {
	q := open(t)
	ask(t, q, "a", "b", "one", "ask")
	d, _ := AddRequest(q, NewRequest{Requester: "a", Target: "b", Body: "dup", State: "denied"})
	if id, _ := StandingDenial(q, "a", "b", "dup", 0); id != d {
		t.Fatal(id)
	}
}

func TestAHandoffStartsInFlightAdvancesAndLeavesTheOldestFirst(t *testing.T) {
	q := open(t)
	if h, err := InFlightFor(q, "a"); err != nil || h != nil {
		t.Fatalf("%v %v", h, err)
	}
	if err := StartHandoff(q, "h1", "a", "s1", "idle", 500); err != nil {
		t.Fatal(err)
	}
	h, err := InFlightFor(q, "a")
	if err != nil || h == nil || h.ID != "h1" || h.Step != "requested" || h.State != "in_flight" || h.SessionID.String != "s1" || h.Deadline.Int64 != 500 {
		t.Fatalf("%+v %v", h, err)
	}
	if err := AdvanceHandoff(q, "h1", "captured", "", "note"); err != nil {
		t.Fatal(err)
	}
	h, _ = InFlightFor(q, "a")
	if h.Step != "captured" || h.State != "in_flight" || h.Detail.String != "note" {
		t.Fatalf("an empty state keeps the one there: %+v", h)
	}
	if err := AdvanceHandoff(q, "h1", "done", "finished", ""); err != nil {
		t.Fatal(err)
	}
	if h, _ := InFlightFor(q, "a"); h != nil {
		t.Fatalf("a finished handoff is not in flight: %+v", h)
	}
	// Starting the same id again replaces it.
	if err := StartHandoff(q, "h1", "a", "", "idle", 600); err != nil {
		t.Fatal(err)
	}
	if h, _ := InFlightFor(q, "a"); h == nil || h.Deadline.Int64 != 600 || h.SessionID.Valid {
		t.Fatalf("%+v", h)
	}
}

// The agent already holds an open current task, so holdDelivered does not clear the note: only MarkDelivered's own rule can.
func TestOnlyATaskRequestEndsTheIdleProgressNote(t *testing.T) {
	q := open(t)
	cur := seedTask(t, q, "w", "a")
	LinkRequest(q, cur, ask(t, q, "a", "w", "first", "task"))
	SetCurrentTask(q, "w", cur, true)
	note := func() string { v, _, _ := Meta(q, AgentProgressKey("w")); return v }
	SetMeta(q, AgentProgressKey("w"), "handoff note")
	MarkDelivered(q, ask(t, q, "a", "w", "psst", "say"))
	if note() != "handoff note" {
		t.Fatalf("a say cleared the note: %q", note())
	}
	linkedAsk := ask(t, q, "a", "w", "q", "ask")
	LinkRequest(q, seedTask(t, q, "w", "a"), linkedAsk)
	MarkDelivered(q, linkedAsk)
	if note() != "handoff note" {
		t.Fatalf("a linked non-task request cleared the note: %q", note())
	}
	rid := ask(t, q, "a", "w", "work", "task")
	LinkRequest(q, seedTask(t, q, "w", "a"), rid)
	MarkDelivered(q, rid)
	if note() != "" {
		t.Fatalf("a task request left the note: %q", note())
	}
}

// seed runs each statement on q.
func seed(t *testing.T, q Q, stmts ...sqltext.SQL) {
	t.Helper()
	for _, s := range stmts {
		if _, err := q.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
}

// headsAre: EffectiveHead and EffectiveTaskHead both pick request want for agent.
func headsAre(t *testing.T, q Q, agent string, want int64, why string) {
	t.Helper()
	for name, head := range map[string]func(Q, string) (*Request, error){"EffectiveHead": EffectiveHead, "EffectiveTaskHead": EffectiveTaskHead} {
		if h, err := head(q, agent); err != nil || h == nil || h.ID != want {
			t.Fatalf("%s: %s: %+v %v", name, why, h, err)
		}
	}
}

func TestAHeadWhoseTaskIsBlockedDoesNotHoldTheQueue(t *testing.T) {
	q := open(t)
	// b holds T1 (delivered, now waiting on T9) and T2 (queued, also waiting on T9); T3 is free behind them.
	seed(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', 'b', 'a', 1), (2, 'two', 'b', 'a', 1), (3, 'three', 'b', 'a', 1), (9, 'nine', 'c', 'a', 1)",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, queue_order) VALUES"+
			"(11, 1, 'a', 'b', 'T1', 'landed', 'task', 1, 11), (12, 2, 'a', 'b', 'T2', 'queued', 'task', 1, 12), (13, 3, 'a', 'b', 'T3', 'queued', 'task', 1, 13)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 11), (2, 12), (3, 13)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 9, 1), (2, 9, 1)")
	headsAre(t, q, "b", 13, "T1 and T2 wait on T9, so T3 is what b can act on")
	if _, err := q.Exec("DELETE FROM task_blocks WHERE task_id = 2"); err != nil {
		t.Fatal(err)
	}
	if h, _ := EffectiveHead(q, "b"); h == nil || h.ID != 12 {
		t.Fatalf("T2 is free again and comes first: %+v", h)
	}
}

func TestAPersonsAnswerOnABlockedTaskIsNotHeld(t *testing.T) {
	q := open(t)
	// T1 waits on T9. b, its owner, has a landed answer (19), an agent's pass (21), a plain founder request (22) and the founder's new
	// answer (23) on it.
	seed(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', 'b', 'a', 1), (9, 'nine', 'c', 'a', 1)",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, queue_order, landed_at) VALUES"+
			"(19, 1, 'p1', 'b', 'old answer', 'landed', 'task', 1, 19, 1), (21, 2, 'p1', 'b', 'alice passed', 'queued', 'task', 1, 21, NULL), "+
			"(22, 3, 'p1', 'b', 'founder, no turn', 'queued', 'task', 1, 22, NULL), (23, 4, 'p1', 'b', 'answer', 'queued', 'task', 1, 23, NULL)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 19), (1, 21), (1, 22), (1, 23)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 9, 1)",
		`INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'p1', 'task_turn_pop', '{"task_id": 1, "agent": "p1", "request_id": 19}'), `+
			`(2, 'p1', 'task_turn_pop', '{"task_id": 1, "agent": "alice", "request_id": 21}'), (4, 'p1', 'task_turn_pop', '{"task_id": 1, "agent": "p1", "request_id": 23}')`)
	headsAre(t, q, "b", 23, "the landed answer, the founder ending alice's turn and a request no turn sent wait on T9; the founder's new answer does not")
}

func TestATaskDeliveryCountsForItsOwnerAndItsActingTurnHolderOnly(t *testing.T) {
	q := open(t)
	// T1 is a's; c holds its top turn, b a turn below it.
	seed(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', 'a', 'a', 1)",
		"INSERT INTO task_turns(task_id, pos, agent, pushed_by, since) VALUES(1, 1, 'b', 'a', 1), (1, 2, 'c', 'b', 1)",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, queue_order) VALUES"+
			"(11, 1, 'p1', 'a', 'to a', 'queued', 'task', 1, 11), (12, 1, 'p1', 'b', 'to b', 'queued', 'task', 1, 12), (13, 1, 'p1', 'c', 'to c', 'queued', 'task', 1, 13)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 11), (1, 12), (1, 13)")
	for agent, want := range map[string]int{"a": 1, "b": 0, "c": 1} {
		if rows, err := QueuedFor(q, agent); err != nil || len(rows) != want {
			t.Fatalf("%s: %d queued, want %d (%v)", agent, len(rows), want, err)
		}
	}
}

// A person's say to an agent is written to that person's store and an agent's answer to the same store; another person's say goes to
// theirs; a say between agents, and a task request of the person, stay on the board. The ids are one count across all of them.
func TestASayOfAPersonWithAnAgentIsKeptInThePersonsStore(t *testing.T) {
	q := open(t)
	d := q.(*sql.DB)
	for _, person := range []string{"p1", "p2"} {
		if err := store.AttachPerson(d, person, filepath.Join(t.TempDir(), person+".sqlite")); err != nil {
			t.Fatal(err)
		}
	}
	ana := ask(t, q, "p1", "a1", "from ana", "say")
	answer := ask(t, q, "a1", "p1", "to ana", "say")
	ben := ask(t, q, "p2", "a1", "from ben", "say")
	between := ask(t, q, "a1", "a2", "between agents", "say")
	task := ask(t, q, "p1", "a1", "work", "task")
	where := func(id int64) (found []string) {
		tables, err := store.RequestTables(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range tables {
			var n int
			if err := d.QueryRow(string("SELECT COUNT(*) FROM "+table+" WHERE id = ?"), id).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n == 1 {
				found = append(found, string(table))
			}
		}
		return found
	}
	one, _ := store.PersonSchemaOf(d, "p1")
	two, _ := store.PersonSchemaOf(d, "p2")
	for _, c := range []struct {
		id   int64
		want string
	}{{ana, string(one) + ".requests"}, {answer, string(one) + ".requests"}, {ben, string(two) + ".requests"}, {between, "main.board_requests"}, {task, "main.board_requests"}} {
		if got := where(c.id); len(got) != 1 || got[0] != c.want {
			t.Errorf("request %d is held in %v, want %s", c.id, got, c.want)
		}
	}
	if ids := []int64{ana, answer, ben, between, task}; ana >= answer || answer >= ben || ben >= between || between >= task {
		t.Fatalf("ids do not rise across the places: %v", ids)
	}
	var onBoard int
	if err := d.QueryRow("SELECT COUNT(*) FROM requests WHERE state IS NOT NULL").Scan(&onBoard); err != nil || onBoard != 5 {
		t.Fatalf("the view reads %d requests: %v", onBoard, err)
	}
}
