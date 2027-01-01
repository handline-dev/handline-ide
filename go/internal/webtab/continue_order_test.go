package webtab

import (
	"testing"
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
