package supervisor

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/agentctl/peerport"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/kit/lock"
)

// fakeInbox is the peer inbox: it keeps what it was given and answers outcome.
type fakeInbox struct {
	mu       sync.Mutex
	texts    []string
	ids      []string // the message id each Deliver was given, as it begins
	outcome  peerinbox.Result
	gate     chan struct{} // when set, a Deliver waits for it to close
	entered  int
	sessions []int
	accepted []string
}

func (f *fakeInbox) Deliver(_ context.Context, session peerinbox.Session, text string, _ peerinbox.From, id string) peerinbox.Result {
	f.mu.Lock()
	f.entered++
	f.sessions = append(f.sessions, session.PID)
	f.ids = append(f.ids, id)
	f.mu.Unlock()
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texts = append(f.texts, text)
	if f.outcome.Kind == peerinbox.Delivered {
		f.accepted = append(f.accepted, text)
	}
	return f.outcome
}

func (f *fakeInbox) Type(_ context.Context, session peerinbox.Session, text string, typeIn func(string) error) peerinbox.Result {
	f.mu.Lock()
	f.entered++
	f.sessions = append(f.sessions, session.PID)
	f.mu.Unlock()
	if err := typeIn(text); err != nil {
		return peerinbox.Result{Kind: peerinbox.NotDelivered, Why: err.Error(), Written: !errors.Is(err, delivery.ErrNotWritten)}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texts = append(f.texts, "typed: "+text)
	if f.outcome.Kind == peerinbox.Delivered {
		f.accepted = append(f.accepted, text)
	}
	return f.outcome
}

func (f *fakeInbox) enteredCount() int { f.mu.Lock(); defer f.mu.Unlock(); return f.entered }

func (f *fakeInbox) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.texts) }

// peerRig is bob, a terminal agent delivered to through its peer inbox, under the real supervisor.
func peerRig(t *testing.T, outcome peerinbox.Result) (*rig, *fakeInbox) {
	r := newRig(t)
	// The agent_state row a running agent has: without it the session a request was told to is not kept, every tick reads the live
	// session as a new one, and the head is told again once its first telling has landed.
	if err := sessionstate.Terminal(r.DB, r.k(("bob")), "%bob", "/w/bob"); err != nil {
		t.Fatal(err)
	}
	in := &fakeInbox{outcome: outcome}
	var settled atomic.Int32
	// A delivery runs on its own goroutine and tells the database when it ends: the test does not end, and the database does not close,
	// before every delivery that began has told it.
	t.Cleanup(func() {
		for i := 0; i < 2000 && int(settled.Load()) < in.enteredCount(); i++ {
			time.Sleep(5 * time.Millisecond)
		}
	})
	r.Agents = &peerport.Port{
		Find:   func(string) (peerinbox.Session, error) { return peerinbox.Session{PID: 7}, nil },
		Sender: in,
		OnDelivered: func(a, op string) {
			defer settled.Add(1)
			if err := r.SessionConfirmed(r.DB, a, op); err != nil {
				t.Error(err)
			}
		},
		OnFailed: func(_, op, _ string, written bool) {
			defer settled.Add(1)
			if err := r.SessionNotDelivered(op, written); err != nil {
				t.Error(err)
			}
		},
	}
	return r, in
}

func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never happened")
}

func TestATerminalAgentIsToldThroughItsInboxAndTheTranscriptLandsIt(t *testing.T) {
	r, in := peerRig(t, peerinbox.Result{Kind: peerinbox.Delivered})
	rid := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	if got, err := r.TellNow(r.DB, rid); err != nil || got != "sent" {
		t.Fatalf("%q %v", got, err)
	}
	eventually(t, func() bool { row, _ := db.GetRequest(r.DB, rid); return row.LandedAt.Valid })
	if in.count() != 1 || len(r.term.typed) != 0 {
		t.Fatalf("inbox %d, typed %v: nothing is typed at a terminal", in.count(), r.term.typed)
	}
	if again, _ := r.TellNow(r.DB, rid); again == "sent" || in.count() != 1 {
		t.Fatalf("a retry wrote again: %q", again)
	}
}

func TestRefusedMessageIsOwedToTheNextSession(t *testing.T) {
	for _, founder := range []bool{false, true} {
		t.Run(map[bool]string{false: "agent", true: "founder"}[founder], func(t *testing.T) {
			r, inbox := peerRig(t, peerinbox.Result{Kind: peerinbox.NotDelivered, Why: "busy"})
			port := r.Agents.(*peerport.Port)
			var session atomic.Int32
			session.Store(7)
			port.Find = func(string) (peerinbox.Session, error) { return peerinbox.Session{PID: int(session.Load())}, nil }
			requester := r.k("alice")
			var terminal *lock.Hold
			if founder {
				requester = r.k("human")
				port.Typed = func(string, string) bool { return true }
				port.Typeable = func(string) string { return "" }
				terminal = lock.TakeTerminal(r.home, r.k("bob"))
				if terminal == nil {
					t.Fatal("could not hold the terminal")
				}
				defer terminal.Release()
				port.TypeIn = func(agent, _ string) error {
					held := lock.TakeTerminal(r.home, agent)
					if held == nil {
						return delivery.BeforeWrite(errors.New("busy"))
					}
					held.Release()
					return nil
				}
			}
			rid := r.ask(requester, r.k("bob"), "retry me", "say")
			_, err := r.TellNow(r.DB, rid)
			r.must(err)
			eventually(t, func() bool {
				row, _ := db.GetRequest(r.DB, rid)
				return inbox.enteredCount() == 1 && !row.DeliveredAt.Valid && !row.TypedAt.Valid
			})
			inbox.mu.Lock()
			inbox.outcome = peerinbox.Result{Kind: peerinbox.Delivered, Written: true}
			inbox.mu.Unlock()
			if terminal != nil {
				terminal.Release()
			}
			session.Store(8)
			r.must(sessionstate.Terminal(r.DB, r.k("bob"), "%new", "/w/bob"))
			_, err = r.TellNow(r.DB, rid)
			r.must(err)
			eventually(t, func() bool { row, _ := db.GetRequest(r.DB, rid); return row.LandedAt.Valid })
			_, _ = r.TellNow(r.DB, rid)
			if inbox.enteredCount() != 2 {
				t.Fatalf("attempts: %d", inbox.enteredCount())
			}
			inbox.mu.Lock()
			defer inbox.mu.Unlock()
			if len(inbox.sessions) != 2 || inbox.sessions[0] != 7 || inbox.sessions[1] != 8 || len(inbox.accepted) != 1 {
				t.Fatalf("sessions %v; accepted %v", inbox.sessions, inbox.accepted)
			}
		})
	}
}

func TestUndeliveredSweepTriesARefusedMessageOnce(t *testing.T) {
	r, inbox := peerRig(t, peerinbox.Result{Kind: peerinbox.NotDelivered, Why: "busy"})
	r.ask(r.k("alice"), r.k("bob"), "retry later", "say")
	r.must(r.TellUndelivered(r.DB, r.k("bob")))
	eventually(t, func() bool { return inbox.enteredCount() == 1 })
	time.Sleep(100 * time.Millisecond)
	if inbox.enteredCount() != 1 {
		t.Fatalf("one sweep made %d attempts", inbox.enteredCount())
	}
}

func TestATaskQueuedForATerminalAgentGoesThroughTheInboxOnce(t *testing.T) {
	r, in := peerRig(t, peerinbox.Result{Kind: peerinbox.Delivered})
	rid := r.ask(r.k("human"), r.k(("bob")), "ship it", "task")
	for i := 0; i < 2; i++ {
		if _, err := r.DeliverQueued(r.DB, r.k(("bob"))); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, func() bool { row, _ := db.GetRequest(r.DB, rid); return row.LandedAt.Valid })
	if in.count() != 1 {
		t.Fatalf("%d writes", in.count())
	}
}

func TestATerminalAgentWithNoInboxIsQueuedNotTold(t *testing.T) {
	r, in := peerRig(t, peerinbox.Result{Kind: peerinbox.Delivered})
	r.Agents.(*peerport.Port).Find = func(string) (peerinbox.Session, error) { return peerinbox.Session{}, peerinbox.ErrNoSession }
	rid := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	got, err := r.TellNow(r.DB, rid)
	if err != nil || got == "sent" || in.count() != 0 {
		t.Fatalf("%q %v %d", got, err, in.count())
	}
}

func TestAClosedTerminalAgentIsWokenForAMessageAtOnce(t *testing.T) {
	r, in := peerRig(t, peerinbox.Result{Kind: peerinbox.Delivered})
	r.Agents.(*peerport.Port).Find = func(string) (peerinbox.Session, error) { return peerinbox.Session{}, peerinbox.ErrNoSession }
	r.must(sessiontest.Close(r.DB, r.k(("bob")), ""))
	rid := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	if _, err := r.TellNow(r.DB, rid); err != nil || in.count() != 0 {
		t.Fatalf("%v %d", err, in.count())
	}
	if len(r.life.woke) != 1 || r.life.woke[0] != r.k(("bob")) {
		t.Fatalf("not left for the next tick: %q", r.life.woke)
	}
}
