package nodes

import (
	"testing"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
)

// A runner's pulls follow the copy by the minute, and bring each transaction only while a master waits for it to hold the last one.
func TestPullsBringEachTransactionOnlyWhileAHandoverWaits(t *testing.T) {
	c := &Copy{}
	if got := c.pulled("n1", 5); got != boardcopy.ByMinute {
		t.Fatalf("with no handover a pull follows %v", got)
	}
	stop := make(chan struct{})
	defer close(stop)
	done := make(chan bool, 1)
	go func() { done <- c.WaitHolds("n1", 10, stop) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.mu.Lock()
		waiting := c.holding["n1"] > 0
		c.mu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the handover never began waiting")
		}
		time.Sleep(time.Millisecond)
	}
	if got := c.pulled("n2", 5); got != boardcopy.ByMinute {
		t.Fatalf("another runner's pull follows %v while n1 is handed over to", got)
	}
	if got := c.pulled("n1", 9); got != boardcopy.EachTransaction {
		t.Fatalf("the runner handed over to follows %v", got)
	}
	c.pulled("n1", 10)
	if !<-done {
		t.Fatal("the wait did not end once the runner held the last change")
	}
	if got := c.pulled("n1", 10); got != boardcopy.ByMinute {
		t.Fatalf("after the handover a pull follows %v", got)
	}
}
