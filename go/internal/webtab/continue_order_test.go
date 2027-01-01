package webtab

import (
	"testing"
	"time"
)

// The end of a hold reaches the app before the reply to the Continue that ended it, so a press back into the page cannot be undone by
// a late notice.
func TestTheHoldEndIsToldBeforeTheContinueReply(t *testing.T) {
	c := newCluster(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	c.openAsk(a, mini, "t1", 4100)
	c.tabs.Hooks.Continue = func(agent, _ string, _ uint64) error { c.tabs.Holder(agent, "", nil); return nil }
	for i := 0; i < 50; i++ {
		c.tabs.Holder(c.ann, "Sam", nil)
		mini.notice("webtab_holder")
		for len(mini.arrived) > 0 {
			<-mini.arrived
		}
		result(t, mini.call("webtab.continue", `"tab":"t1","request_id":"c"`))
		if first, second := <-mini.arrived, <-mini.arrived; first != "webtab_holder" || second != "reply" {
			t.Fatalf("round %d: the app heard %s then %s", i, first, second)
		}
		if n := mini.notice("webtab_holder"); n["name"] != nil {
			t.Fatalf("round %d: %v", i, n)
		}
	}
}

func TestDelayedHoldEndPrecedesContinueReply(t *testing.T) {
	c := newCluster(t)
	c.tabs.Answer = 20 * time.Millisecond
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	c.openAsk(a, mini, "t1", 4100)
	c.tabs.Holder(c.ann, "Sam", nil)
	mini.notice("webtab_holder")
	for len(mini.arrived) > 0 {
		<-mini.arrived
	}

	queued, release := make(chan struct{}), make(chan struct{})
	queues := make(chan *queue, 1)
	c.tabs.Hooks.Continue = func(agent, _ string, _ uint64) error {
		c.tabs.mu.Lock()
		conn := c.tabs.tabs["t1"].conn
		q := &queue{sending: true}
		c.tabs.outbox[conn] = q
		c.tabs.mu.Unlock()
		c.tabs.Holder(agent, "", nil)
		queues <- q
		go func() {
			<-release
			c.tabs.mu.Lock()
			body := q.items[0].body
			barrier := q.items[1].sent
			c.tabs.mu.Unlock()
			conn.SendRaw(body)
			c.tabs.mu.Lock()
			delete(c.tabs.outbox, conn)
			close(barrier)
			c.tabs.mu.Unlock()
		}()
		close(queued)
		return nil
	}
	continued := make(chan map[string]any, 1)
	go func() { continued <- mini.call("webtab.continue", `"tab":"t1","request_id":"c"`) }()
	<-queued
	q := <-queues
	deadline := time.Now().Add(2 * time.Second)
	for {
		c.tabs.mu.Lock()
		barrierQueued := len(q.items) >= 2
		c.tabs.mu.Unlock()
		if barrierQueued {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Continue did not queue a notice barrier")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-continued:
		close(release)
		t.Fatal("Continue replied while the release notice was delayed")
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	result(t, <-continued)
	if first, second := <-mini.arrived, <-mini.arrived; first != "webtab_holder" || second != "reply" {
		t.Fatalf("the app heard %s then %s", first, second)
	}
}
