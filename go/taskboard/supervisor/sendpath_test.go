package supervisor

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

// fakeAgents is the structured sessions: what is sent is kept, and an op sent twice is answered from the first, as the real session does.
type fakeAgents struct {
	mu     sync.Mutex
	live   map[string]bool
	state  delivery.State // what a new send answers
	fail   error
	sent   []sentMsg
	seen   map[string]delivery.Receipt
	onSend func() // runs inside Send, before it answers: where the session's echo can come
}

type sentMsg struct {
	agent, op, text string
	d               delivery.Delivery
}

func (f *fakeAgents) Structured(string) bool { return true }
func (f *fakeAgents) Live(a string) bool     { return f.live[a] }
func (f *fakeAgents) Send(a, op, text string, d delivery.Delivery) (delivery.Receipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return delivery.Receipt{}, f.fail
	}
	if f.onSend != nil {
		f.mu.Unlock()
		f.onSend()
		f.mu.Lock()
	}
	if r, ok := f.seen[a+op]; ok {
		return r, nil
	}
	f.sent = append(f.sent, sentMsg{a, op, text, d})
	r := delivery.Receipt{State: f.state}
	if f.seen == nil {
		f.seen = map[string]delivery.Receipt{}
	}
	f.seen[a+op] = r
	return r, nil
}

func (f *fakeAgents) Withdraw(string, string) (delivery.Receipt, bool, error) {
	return delivery.Receipt{}, false, nil
}
func (f *fakeAgents) Promote(string, string) (delivery.Receipt, error) {
	return delivery.Receipt{}, nil
}

func structuredRig(t *testing.T) (*rig, *fakeAgents) {
	r := newRig(t)
	fa := &fakeAgents{live: map[string]bool{r.k(("bob")): true}, state: delivery.Sent}
	r.Agents = fa
	return r, fa
}

func TestTellNowWritesOnceToAStructuredSession(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	got, err := r.TellNow(r.DB, rid)
	r.must(err)
	if got != "sent" || len(fa.sent) != 1 || fa.sent[0].d != delivery.Now || !strings.Contains(fa.sent[0].text, "psst") {
		t.Fatalf("%q %+v", got, fa.sent)
	}
	if len(r.term.typed) != 0 {
		t.Fatal("typed at a terminal")
	}
	if again, _ := r.TellNow(r.DB, rid); again == "sent" || len(fa.sent) != 1 {
		t.Fatalf("a retry wrote again: %q %+v", again, fa.sent)
	}
}

func TestRefusedWriteWaitsForTellingRecords(t *testing.T) {
	for _, transaction := range []bool{false, true} {
		t.Run(map[bool]string{false: "database", true: "transaction"}[transaction], func(t *testing.T) {
			r, agents := structuredRig(t)
			rid := r.ask(r.k("alice"), r.k("bob"), "retry me", "say")
			finished := make(chan error, 1)
			started := make(chan struct{})
			agents.onSend = func() {
				go func() {
					close(started)
					const written = false
					finished <- r.SessionNotDelivered(r.k("bob"), requestOp(rid), "busy", written)
				}()
				<-started
				time.Sleep(50 * time.Millisecond)
			}
			var query db.Q = r.DB
			if transaction {
				tx, err := r.DB.Begin()
				r.must(err)
				query = tx
				defer func() { _ = tx.Rollback() }()
			}
			_, err := r.TellNow(query, rid)
			r.must(err)
			if transaction {
				r.must(query.(interface{ Commit() error }).Commit())
			}
			select {
			case err := <-finished:
				r.must(err)
			case <-time.After(5 * time.Second):
				t.Fatal("refusal did not settle")
			}
			row, err := db.GetRequest(r.DB, rid)
			r.must(err)
			cursor, err := db.Cursor(r.DB, ledgerKey(r.k("bob"), requestOp(rid)))
			r.must(err)
			if row.DeliveredAt.Valid || row.TypedAt.Valid || cursor != 0 {
				t.Fatalf("request %+v, ledger %d", row, cursor)
			}
		})
	}
}

func TestDurableSettlementWaitsForTheSendLedger(t *testing.T) {
	r, _ := structuredRig(t)
	agent, op := r.k("bob"), "pending"
	tx, err := r.DB.Begin()
	r.must(err)
	defer func() { _ = tx.Rollback() }()
	r.must(db.SetCursor(tx, ledgerKey(agent, op), sendWritten))
	result := make(chan error, 1)
	const written = true
	go func() { result <- r.SessionNotDeliveredDurable(agent, op, "replaced", written) }()
	var early error
	select {
	case early = <-result:
		if early == nil {
			t.Fatal("settlement accepted an uncommitted ledger")
		}
	case <-time.After(100 * time.Millisecond):
	}
	r.must(tx.Commit())
	if early == nil {
		select {
		case early = <-result:
		case <-time.After(5 * time.Second):
			t.Fatal("settlement did not finish after commit")
		}
	}
	if early != nil {
		r.must(r.SessionNotDeliveredDurable(agent, op, "replaced", written))
	}
	state, err := db.Cursor(r.DB, ledgerKey(agent, op))
	r.must(err)
	if state != sendUnknown {
		t.Fatalf("ledger = %d, want unknown", state)
	}
}

func TestDurableSettlementMayRepeatAfterAHeldMessageWasOwed(t *testing.T) {
	r, _ := structuredRig(t)
	agent, op := r.k("bob"), "held"
	r.must(db.SetCursor(r.DB, ledgerKey(agent, op), sendHeld))
	const written = false
	for range 2 {
		r.must(r.SessionNotDeliveredDurable(agent, op, "session ended", written))
	}
	state, err := db.Cursor(r.DB, ledgerKey(agent, op))
	r.must(err)
	if state != 0 {
		t.Fatalf("held ledger = %d, want cleared", state)
	}
}

func TestSendOnceNeverWritesAnOperationTwice(t *testing.T) {
	r, fa := structuredRig(t)
	for i := 0; i < 3; i++ {
		state, _ := r.sendOnce(r.DB, r.k(("bob")), "op1", "hi", delivery.Now)
		if state != Written {
			t.Fatal(state)
		}
	}
	if len(fa.sent) != 1 {
		t.Fatalf("%+v", fa.sent)
	}
}

func TestSendOnceNotSentWhenNoSessionOrWriteFails(t *testing.T) {
	r, fa := structuredRig(t)
	fa.live[r.k(("bob"))] = false
	if state, _ := r.sendOnce(r.DB, r.k(("bob")), "op1", "hi", delivery.Now); state != NotSent {
		t.Fatal(state)
	}
	fa.live[r.k(("bob"))] = true
	fa.fail = errors.New("session closed")
	if state, why := r.sendOnce(r.DB, r.k(("bob")), "op1", "hi", delivery.Now); state != NotSent || why != "session closed" {
		t.Fatal(state, why)
	}
	fa.fail = nil // a failed write left no ledger row: the same op may go out now
	if state, _ := r.sendOnce(r.DB, r.k(("bob")), "op1", "hi", delivery.Now); state != Written {
		t.Fatal(state)
	}
}

func TestFailedStructuredWriteLeavesTheMessageQueuedForRetry(t *testing.T) {
	r, sessions := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k("bob"), "see image", "say")
	sessions.fail = errors.New("attachment transfer failed")
	got, err := r.TellNow(r.DB, rid)
	r.must(err)
	if !strings.HasPrefix(got, "queued") || len(sessions.sent) != 0 {
		t.Fatalf("%q %+v", got, sessions.sent)
	}
	row, err := db.GetRequest(r.DB, rid)
	r.must(err)
	if row.DeliveredAt.Valid {
		t.Fatal("failed message was marked delivered")
	}
	sessions.fail = nil
	got, err = r.TellNow(r.DB, rid)
	r.must(err)
	if got != "sent" || len(sessions.sent) != 1 || !strings.Contains(sessions.sent[0].text, "see image") {
		t.Fatalf("%q %+v", got, sessions.sent)
	}
}

func TestAWrittenMessageThatLosesItsSessionIsUnknownAndTold(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	_, err := r.TellNow(r.DB, rid)
	r.must(err)
	r.must(r.ResumeSends(r.DB, r.k("bob"), nil))
	if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), requestOp(rid))); v != sendUnknown {
		t.Fatalf("ledger %d", v)
	}
	if state, _ := r.sendOnce(r.DB, r.k(("bob")), requestOp(rid), "psst", delivery.Now); state != Unknown || len(fa.sent) != 1 {
		t.Fatalf("an unknown message was written again: %v %+v", state, fa.sent)
	}
	var n int
	r.must(r.row("SELECT count(*) FROM requests WHERE target = 'alice' AND body LIKE '%may or may not%'").Scan(&n))
	if n != 1 {
		t.Fatalf("the sender was told %d times", n)
	}
}

func TestAHeldMessageThatLosesItsSessionIsOwedAgain(t *testing.T) {
	r, fa := structuredRig(t)
	fa.state = delivery.Queued
	if state, _ := r.sendOnce(r.DB, r.k(("bob")), "request:7", "hi", delivery.Queue); state != Held {
		t.Fatal(state)
	}
	r.must(r.ResumeSends(r.DB, r.k("bob"), nil))
	fa.state, fa.seen = delivery.Sent, nil // a new session knows nothing of the old one's operations
	if state, _ := r.sendOnce(r.DB, r.k(("bob")), "request:7", "hi", delivery.Queue); state != Written {
		t.Fatalf("never written, so it goes out again: %v", state)
	}
}

func TestRestartWatchesAStartedHeldWrite(t *testing.T) {
	r, _ := structuredRig(t)
	agent, op := r.k("bob"), "pending"
	r.must(db.SetCursor(r.DB, ledgerKey(agent, op), sendWritingHeld))
	watched := false
	r.must(r.ResumeSends(r.DB, agent, func(got string, _ time.Time) bool {
		watched = got == op
		return true
	}))
	state, err := db.Cursor(r.DB, ledgerKey(agent, op))
	r.must(err)
	if !watched || state != sendWritingHeld {
		t.Fatalf("started write was requeued: watched=%t state=%d", watched, state)
	}
	const written = true
	r.must(r.SessionNotDeliveredDurable(agent, op, "session replaced", written))
	state, err = db.Cursor(r.DB, ledgerKey(agent, op))
	r.must(err)
	if state != sendUnknown {
		t.Fatalf("started write settlement = %d, want unknown", state)
	}
}

func TestStartedHeldWriteIsNotMistakenForAReleasedMessage(t *testing.T) {
	r, _ := structuredRig(t)
	agent, op := r.k("bob"), "pending"
	r.must(db.SetCursor(r.DB, ledgerKey(agent, op), sendWritingHeld))
	called := false
	if err := r.WriteHeld(agent, op, func() error { called = true; return nil }); err == nil || called {
		t.Fatal("a started write was treated as finished", called, err)
	}
}

func TestAStoppedChatSessionOwesItsUnwrittenHeldMessageAgain(t *testing.T) {
	r, _ := structuredRig(t)
	agent := r.k("bob")
	rid := r.ask(r.k("alice"), agent, "waiting", "say")
	op := requestOp(rid)
	r.must(db.SetCursor(r.DB, ledgerKey(agent, op), sendHeld))
	const notWritten = false
	r.must(r.SessionNotDelivered(agent, op, "session ended while held", notWritten))
	state, err := db.Cursor(r.DB, ledgerKey(agent, op))
	r.must(err)
	if state != 0 {
		t.Fatal("an unwritten held operation was not made eligible again", state)
	}
	row, err := db.GetRequest(r.DB, rid)
	r.must(err)
	if row.DeliveredAt.Valid {
		t.Fatal("an unwritten held message was marked delivered")
	}
}

func TestSessionConfirmedLandsTheRequests(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k(("bob")), "do this", "ask")
	op := requestOp(rid)
	if state, _ := r.sendOnce(r.DB, r.k(("bob")), op, "do this", delivery.Queue); state != Written {
		t.Fatal(state)
	}
	r.must(r.SessionConfirmed(r.DB, r.k(("bob")), op))
	row, _ := db.GetRequest(r.DB, rid)
	if !row.LandedAt.Valid {
		t.Fatalf("%+v", row)
	}
	if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), op)); v != 0 {
		t.Fatalf("a landed message stays on the ledger: %d", v)
	}
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent || len(fa.sent) != 1 {
		t.Fatalf("a landed message was written again: %+v", fa.sent)
	}
}

func TestAMessageLeavesTheLedgerWhenEveryRequestItCarriedLandsOrIsClosed(t *testing.T) {
	r, _ := structuredRig(t)
	a, b := r.ask(r.k("alice"), r.k(("bob")), "one", "say"), r.ask(r.k("carol"), r.k(("bob")), "two", "say")
	op := requestOp(a, b)
	if state, _ := r.sendOnce(r.DB, r.k(("bob")), op, "one, two", delivery.Now); state != Written {
		t.Fatal(state)
	}
	r.must(db.MarkLanded(r.DB, a))
	if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), op)); v != sendWritten {
		t.Fatalf("one of two landed: the message is still out (%d)", v)
	}
	if ok, err := db.CloseIfQueued(r.DB, b, "withdrawn", ""); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), op)); v != 0 {
		t.Fatalf("both settled: the entry goes (%d)", v)
	}
	r.must(r.ResumeSends(r.DB, r.k("bob"), nil))
	var n int
	r.must(r.row("SELECT count(*) FROM requests WHERE body LIKE '%may or may not%'").Scan(&n))
	if n != 0 {
		t.Fatalf("%d senders told about a message whose fate was known", n)
	}
}

func TestDeliverQueuedHoldsATaskBehindTheRunningTurn(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("human"), r.k(("bob")), "ship it", "task")
	sent, err := r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if !sent || len(fa.sent) != 1 || fa.sent[0].d != delivery.Queue || fa.sent[0].op != requestOp(rid) {
		t.Fatalf("%v %+v", sent, fa.sent)
	}
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent && len(fa.sent) != 1 {
		t.Fatalf("a second tick wrote again: %+v", fa.sent)
	}
}

// A vendor that keeps no transcript lands what was typed at once, so a task still held behind a turn must not count as typed.
func TestAHeldTaskIsNotLandedUntilItIsWritten(t *testing.T) {
	r, fa := structuredRig(t)
	fa.state = delivery.Queued
	bob := r.k("bob")
	r.must(db.SetAccount(r.DB, bob, "acct", "recorded"))
	a, b := r.ask(r.k("human"), bob, "one", "task"), r.ask(r.k("human"), bob, "two", "task")
	_, err := r.DeliverQueued(r.DB, bob)
	r.must(err)
	r.must(r.LandingSweep(r.DB, bob))
	for _, rid := range []int64{a, b} {
		if row, _ := db.GetRequest(r.DB, rid); row.State != "queued" || row.LandedAt.Valid {
			t.Fatalf("landed before it was written: %+v", row)
		}
	}
	op := requestOp(a, b)
	if v, _ := db.Cursor(r.DB, ledgerKey(bob, op)); v != sendHeld {
		t.Fatalf("the held write lost its ledger entry: %d", v)
	}
	r.must(r.WriteHeld(bob, op, func() error { return nil }))
	r.must(r.LandingSweep(r.DB, bob))
	for _, rid := range []int64{a, b} {
		if row, _ := db.GetRequest(r.DB, rid); !row.LandedAt.Valid {
			t.Fatalf("written and not landed: %+v", row)
		}
	}
}

func TestAHeldTaskTheEchoConfirmsIsStampedTyped(t *testing.T) {
	r, fa := structuredRig(t)
	fa.state = delivery.Queued
	bob := r.k("bob")
	rid := r.ask(r.k("human"), bob, "one", "task")
	_, err := r.DeliverQueued(r.DB, bob)
	r.must(err)
	r.must(r.SessionConfirmed(r.DB, bob, requestOp(rid)))
	if row, _ := db.GetRequest(r.DB, rid); !row.TypedAt.Valid || !row.LandedAt.Valid {
		t.Fatalf("%+v", row)
	}
}

func TestARestartForgetsThatATaskHeldBehindTheHeadWasTold(t *testing.T) {
	r, fa := structuredRig(t)
	bob := r.k("bob")
	r.ask(r.k("human"), bob, "one", "task")
	_, err := r.DeliverQueued(r.DB, bob)
	r.must(err)
	fa.state = delivery.Queued
	rid := r.ask(r.k("human"), bob, "two", "task")
	_, err = r.DeliverQueued(r.DB, bob)
	r.must(err)
	if told, _ := db.ToldAhead(r.DB, bob, rid); !told {
		t.Fatalf("not held behind the head: %+v", fa.sent)
	}
	r.must(r.ResumeSends(r.DB, bob, nil))
	if told, _ := db.ToldAhead(r.DB, bob, rid); told {
		t.Fatal("a task that was never written still counts as told")
	}
}

func TestAHeldTaskIsToldAgainAfterADaemonRestart(t *testing.T) {
	r, fa := structuredRig(t)
	fa.state = delivery.Queued
	bob := r.k("bob")
	r.must(sessionstate.Terminal(r.DB, bob, "%bob", "/w/bob"))
	rid := r.ask(r.k("human"), bob, "one", "task")
	_, err := r.DeliverQueued(r.DB, bob)
	r.must(err)
	r.must(r.ResumeSends(r.DB, bob, nil))
	fa.state, fa.seen = delivery.Sent, nil // the new daemon's port holds nothing
	_, err = r.DeliverQueued(r.DB, bob)
	r.must(err)
	if len(fa.sent) != 2 || fa.sent[1].op != requestOp(rid) {
		t.Fatalf("the held task was not told again: %+v", fa.sent)
	}
}

func TestNoticesAndCancelsGoThroughTheSendPath(t *testing.T) {
	r, fa := structuredRig(t)
	if ok, _ := r.TypeNotice(r.DB, r.k(("bob")), "a line"); !ok {
		t.Fatal("notice not sent")
	}
	if ok, _ := r.TypeNotice(r.DB, r.k(("bob")), "a line"); !ok || len(fa.sent) != 2 {
		t.Fatalf("each notice is its own operation: %+v", fa.sent)
	}
	fa.live[r.k(("bob"))] = false
	if ok, _ := r.TypeNotice(r.DB, r.k(("bob")), "later"); ok {
		t.Fatal("sent with no session")
	}
}

func TestAnEchoThatLandsTheRequestDuringTheWriteIsStillSent(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k(("bob")), "hi", "say")
	fa.onSend = func() { r.must(r.SessionConfirmed(r.DB, r.k(("bob")), requestOp(rid))) } // landing it takes it off the ledger
	what, err := r.TellNow(r.DB, rid)
	r.must(err)
	if !strings.HasPrefix(what, "sent") {
		t.Fatalf("a delivered message read as not sent: %q", what)
	}
	if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), requestOp(rid))); v != 0 {
		t.Fatalf("ledger %d", v)
	}
}

func TestABatchWhoseEchoLandsItDuringTheWriteIsStillDelivered(t *testing.T) {
	r, fa := structuredRig(t)
	a, b := r.ask(r.k("human"), r.k(("bob")), "one", "task"), r.ask(r.k("human"), r.k(("bob")), "two", "task")
	fa.onSend = func() { r.must(r.SessionConfirmed(r.DB, r.k(("bob")), requestOp(a, b))) }
	sent, err := r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if !sent {
		t.Fatal("a delivered batch read as not sent")
	}
	for _, rid := range []int64{a, b} {
		if row, _ := db.GetRequest(r.DB, rid); !row.DeliveredAt.Valid || !row.LandedAt.Valid {
			t.Fatalf("#%d: %+v", rid, row)
		}
	}
}

func TestAnEchoDuringTheWriteIsNotOverwrittenToHeld(t *testing.T) {
	r, fa := structuredRig(t)
	fa.state = delivery.Queued
	fa.onSend = func() { r.must(r.SessionConfirmed(r.DB, r.k(("bob")), "request:7")) }
	state, _ := r.sendOnce(r.DB, r.k(("bob")), "request:7", "hi", delivery.Queue)
	if state != Confirmed {
		t.Fatalf("answered %v", state)
	}
	if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), "request:7")); v != sendConfirmed {
		t.Fatalf("ledger %d", v)
	}
	r.must(r.ResumeSends(r.DB, r.k("bob"), nil))
	if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), "request:7")); v != sendConfirmed {
		t.Fatalf("a lost session unsettled a confirmed message: %d", v)
	}
}

func TestOneStuckSessionDoesNotBlockAnotherAgentsSend(t *testing.T) {
	r, fa := structuredRig(t)
	fa.live[r.k(("alice"))] = true
	// entered is buffered: an unbuffered send behind a default is dropped whenever the write gets there before this test waits, and the
	// wait below then never ends.
	release, entered := make(chan struct{}), make(chan struct{}, 1)
	var first atomic.Bool // only bob's write waits; sync.Once would hold alice's behind it
	fa.onSend = func() {
		if first.CompareAndSwap(false, true) {
			entered <- struct{}{}
			<-release
		}
	}
	stuck := make(chan struct{})
	go func() { r.sendOnce(r.DB, r.k(("bob")), "op1", "stuck", delivery.Now); close(stuck) }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("bob's write never started")
	}
	done := make(chan struct{})
	go func() { r.sendOnce(r.DB, r.k(("alice")), "op2", "free", delivery.Now); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("alice waited behind bob's write")
	}
	close(release)
	<-stuck
}

func TestAnUnknownPendingOrNoticeOpIsRecordedAndNotWrittenAgain(t *testing.T) {
	r, fa := structuredRig(t)
	for _, op := range []string{"pending:3", "notice:4"} {
		r.sendOnce(r.DB, r.k(("bob")), op, "x", delivery.Now)
	}
	r.must(r.ResumeSends(r.DB, r.k("bob"), nil))
	for _, op := range []string{"pending:3", "notice:4"} {
		if state, _ := r.sendOnce(r.DB, r.k(("bob")), op, "x", delivery.Now); state != Unknown {
			t.Fatalf("%s: %v", op, state)
		}
	}
	if len(fa.sent) != 2 {
		t.Fatalf("%+v", fa.sent)
	}
}

func TestPushHereTellsALiveStructuredAgentThroughItsSessionAndStartsNothing(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	if got := r.PushHere(r.DB, r.k(("bob")), rid); !strings.Contains(r.named(got), "delivered to bob") || len(fa.sent) != 1 {
		t.Fatalf("%q %+v", got, fa.sent)
	}
	// A request that is not marked to go now is delivered from the queue, not by starting the agent that has a live session.
	r.ask(r.k("alice"), r.k(("bob")), "do the thing", "ask")
	r.PushHere(r.DB, r.k(("bob")), 0)
	if len(r.life.started) != 0 {
		t.Fatalf("started a live structured agent: %v", r.life.started)
	}
	fa.live[r.k(("bob"))] = false
	r.PushHere(r.DB, r.k(("bob")), 0)
	if len(r.life.started) != 1 {
		t.Fatalf("a structured agent with no session is started for the work: %v", r.life.started)
	}
}

func TestTheTickTellsAStructuredAgentWhatNobodyToldItAndFindsItsForgottenHead(t *testing.T) {
	r, fa := structuredRig(t)
	// bob is structured, live, and has no terminal: the gates that looked for one found nothing and told it nothing.
	r.must(sessiontest.Set(r.DB, r.k(("bob")), "IDLE", 0, ""))
	rid := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	if n := len(fa.sent); n != 0 {
		t.Fatalf("sent at once: %d", n)
	}
	r.must(r.TellUndelivered(r.DB, r.k(("bob"))))
	if len(fa.sent) != 1 || !strings.Contains(fa.sent[0].text, "psst") {
		t.Fatalf("a message nobody told a live structured agent was not told: %+v (request %d)", fa.sent, rid)
	}
	// With no live session it is the supervisor's own step to start it, not this one's.
	fa.live[r.k(("bob"))] = false
	r.ask(r.k("alice"), r.k(("bob")), "again", "say")
	r.must(r.TellUndelivered(r.DB, r.k(("bob"))))
	if len(fa.sent) != 1 {
		t.Fatalf("told a structured agent that has no session: %+v", fa.sent)
	}
	// A told task nobody answered is a forgotten head for a structured agent too.
	fa.live[r.k(("bob"))] = true
	head := r.task(r.k("bob"), r.k(("alice")), "the job")
	r.DeliverQueued(r.DB, r.k(("bob")))
	row, _ := db.GetAgentState(r.DB, r.k(("bob")))
	if f := r.forgottenResolve(r.DB, r.k(("bob")), row, r.clock); f == nil || f.Head.ID != head {
		t.Fatalf("%+v", f)
	}
}

func TestADeliveryActedOnSinceIsNotReportedWhenItsSessionEnds(t *testing.T) {
	r, _ := structuredRig(t)
	read := r.ask(r.k("alice"), r.k(("bob")), "read it", "say")
	settled := r.ask(r.k("carol"), r.k(("bob")), "settled since", "say")
	open := r.ask(r.k("dave"), r.k(("bob")), "never seen", "say")
	for _, rid := range []int64{read, settled, open} {
		_, err := r.TellNow(r.DB, rid)
		r.must(err)
	}
	_, _ = r.exec("UPDATE board_requests SET read_at = 1 WHERE id = ?", read)       // the agent ran hl read on it
	_, _ = r.exec("UPDATE board_requests SET state = 'done' WHERE id = ?", settled) // what a daemon start does to an old say
	r.must(r.ResumeSends(r.DB, r.k("bob"), nil))
	var told []string
	rows, _ := r.rows("SELECT target FROM requests WHERE body LIKE '%may or may not%' ORDER BY target")
	for rows.Next() {
		var to string
		rows.Scan(&to)
		told = append(told, to)
	}
	_ = rows.Err()
	rows.Close()
	if strings.Join(told, ",") != r.k(("dave")) {
		t.Fatalf("told %v: only the sender of the one nothing says arrived", told)
	}
	for _, rid := range []int64{read, settled} {
		if v, _ := db.Cursor(r.DB, ledgerKey(r.k("bob"), requestOp(rid))); v != 0 {
			t.Fatalf("#%d still on the ledger: %d", rid, v)
		}
	}
}
