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
					finished <- r.SessionNotDelivered(db.RequestOp(rid), written)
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
			if row.SendState() != db.SendWaiting {
				t.Fatalf("request %+v", row)
			}
		})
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

func TestSessionConfirmedLandsTheRequests(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k(("bob")), "do this", "ask")
	_, err := r.TellNow(r.DB, rid)
	r.must(err)
	r.must(r.SessionConfirmed(r.DB, r.k(("bob")), db.RequestOp(rid)))
	row, _ := db.GetRequest(r.DB, rid)
	if !row.LandedAt.Valid {
		t.Fatalf("%+v", row)
	}
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent || len(fa.sent) != 1 {
		t.Fatalf("a landed message was written again: %+v", fa.sent)
	}
}

func TestDeliverQueuedHoldsATaskBehindTheRunningTurn(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("human"), r.k(("bob")), "ship it", "task")
	sent, err := r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if !sent || len(fa.sent) != 1 || fa.sent[0].d != delivery.Queue || fa.sent[0].op != db.RequestOp(rid) {
		t.Fatalf("%v %+v", sent, fa.sent)
	}
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent && len(fa.sent) != 1 {
		t.Fatalf("a second tick wrote again: %+v", fa.sent)
	}
}

func TestAHeldTaskTheEchoConfirmsIsStampedTyped(t *testing.T) {
	r, fa := structuredRig(t)
	fa.state = delivery.Queued
	bob := r.k("bob")
	rid := r.ask(r.k("human"), bob, "one", "task")
	_, err := r.DeliverQueued(r.DB, bob)
	r.must(err)
	r.must(r.SessionConfirmed(r.DB, bob, db.RequestOp(rid)))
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
	if len(fa.sent) != 2 || fa.sent[1].op != db.RequestOp(rid)+"#2" {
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

func TestAnEchoDuringTheWriteIsNotTakenBackToHeld(t *testing.T) {
	r, fa := structuredRig(t)
	rid := r.ask(r.k("alice"), r.k(("bob")), "hi", "say")
	fa.state = delivery.Queued
	fa.onSend = func() { r.must(r.SessionConfirmed(r.DB, r.k(("bob")), db.RequestOp(rid))) }
	what, err := r.TellNow(r.DB, rid)
	r.must(err)
	if row, _ := db.GetRequest(r.DB, rid); row.SendState() != db.SendArrived {
		t.Fatalf("an answer after the echo took it back: %q, %+v", what, row)
	}
}

func TestABatchWhoseEchoLandsItDuringTheWriteIsStillDelivered(t *testing.T) {
	r, fa := structuredRig(t)
	a, b := r.ask(r.k("human"), r.k(("bob")), "one", "task"), r.ask(r.k("human"), r.k(("bob")), "two", "task")
	fa.onSend = func() { r.must(r.SessionConfirmed(r.DB, r.k(("bob")), db.RequestOp(a, b))) }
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
	go func() { _, _ = r.TypeNotice(r.DB, r.k("bob"), "stuck"); close(stuck) }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("bob's write never started")
	}
	done := make(chan struct{})
	go func() { _, _ = r.TypeNotice(r.DB, r.k("alice"), "free"); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("alice waited behind bob's write")
	}
	close(release)
	<-stuck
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
