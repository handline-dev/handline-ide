package relay

import (
	"strconv"
	"testing"
	"time"
)

// A peer that asks in a loop is answered its burst, then once a second; another peer is not held back by it.
func TestAPeerThatAsksInALoopIsAnsweredAtASteadyRate(t *testing.T) {
	var b replyBudget
	now := time.Unix(1000, 0)
	answered := func(peer string) int {
		n := 0
		for range 100 {
			if done, ok := b.take(peer, now); ok {
				done()
				n++
			}
		}
		return n
	}
	if got := answered("loud"); got != replyBurst {
		t.Fatalf("burst: %d answers", got)
	}
	if got := answered("quiet"); got != replyBurst {
		t.Fatalf("another peer: %d answers", got)
	}
	now = now.Add(3 * replyEvery)
	if got := answered("loud"); got != 3 {
		t.Fatalf("after 3 seconds: %d answers", got)
	}
	now = now.Add(time.Hour)
	if got := answered("loud"); got != replyBurst {
		t.Fatalf("the bucket does not hold more than its burst: %d", got)
	}
}

// The answers on their way to all peers are capped, and a finished one frees its place.
func TestAnswersInFlightToAllPeersAreCapped(t *testing.T) {
	var b replyBudget
	now := time.Unix(1000, 0)
	var dones []func()
	for i := range 2 * repliesInFlow {
		if done, ok := b.take("peer"+strconv.Itoa(i), now); ok {
			dones = append(dones, done)
		}
	}
	if len(dones) != repliesInFlow {
		t.Fatalf("%d in flight", len(dones))
	}
	dones[0]()
	if done, ok := b.take("another", now); !ok {
		t.Fatal("a place freed was not given")
	} else {
		done()
	}
}

// The peers remembered are bounded: when none is old enough to forget, a new peer waits, and once they are old they are forgotten.
func TestThePeersRememberedAreBounded(t *testing.T) {
	var b replyBudget
	now := time.Unix(1000, 0)
	for i := range repliesKept {
		done, ok := b.take("peer"+strconv.Itoa(i), now)
		if !ok {
			t.Fatalf("peer %d refused", i)
		}
		done()
	}
	if _, ok := b.take("one too many", now); ok {
		t.Fatal("a peer past the bound was answered")
	}
	if done, ok := b.take("one too many", now.Add(2*time.Minute)); !ok || len(b.peers) > repliesKept {
		t.Fatalf("old peers were not forgotten: ok %v, %d kept", ok, len(b.peers))
	} else {
		done()
	}
}
