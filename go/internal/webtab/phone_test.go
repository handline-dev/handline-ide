package webtab

import (
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/protocol/rpc"
)

// openAsk is ann's webtab.open answered by app, which opens the tab: the webtab_open it was asked and the result.
func (c *cluster) openAsk(a, app *peer, tab string, port int) (map[string]any, map[string]any) {
	c.t.Helper()
	opened := make(chan map[string]any, 1)
	go func() {
		opened <- a.call("webtab.open", fmt.Sprintf(`"url":"https://example.com/","request_id":"o-%s"`, tab))
	}()
	ask := app.notice("webtab_open")
	result(c.t, tell(c.t, app, tab, port, fmt.Sprintf(`,"open":%q`, ask["open"])))
	app.notice("webtab_user")
	result(c.t, tell(c.t, app, tab, port+1, ""))
	return ask, result(c.t, <-opened)
}

// A phone that says its view without serving is the device used last when it is newer than the app: the agent's new page is still made
// on the app, laid out at the phone's size, and the phone is told. An app used later, a phone on the relay and a phone whose view is not
// a size change nothing.
func TestAPageOpensAtTheSizeOfThePhoneUsedLast(t *testing.T) {
	c := newCluster(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"used":1000,"request_id":"m1"`))
	phone := c.device("studio", "10.0.0.1")
	for who, p := range map[string]*peer{"an agent": c.agent(), "the app on this machine": c.local(), "the relay": c.device("studio", rpc.RelayDoor), "another person's device": c.device("mia", "10.0.0.1")} {
		if got := p.call("webtab.view", `"width":390,"height":844,"touch":true,"used":9000,"request_id":"x1"`); errText(got) == "" {
			t.Errorf("%s said a view: %v", who, got)
		}
	}
	for _, bad := range []string{`"used":9000`, `"width":390,"used":9000`, `"width":10,"height":844,"used":9000`} {
		if got := phone.call("webtab.view", bad+`,"request_id":"x2"`); errText(got) == "" {
			t.Errorf("a view of %s was accepted", bad)
		}
	}
	result(t, phone.call("webtab.view", `"width":390,"height":844,"touch":true,"used":500,"request_id":"v0"`))
	ask, got := c.openAsk(a, mini, "t1", 4100)
	if ask["view"] != nil || got["tab"] != "t1" {
		t.Fatalf("a phone used before the app changed the page: %v %v", ask, got)
	}
	quiet(t, phone, "a phone used before the app")
	result(t, a.call("webtab.release", `"request_id":"r1"`))
	mini.notice("webtab_user")
	mini.notice("webtab_close")

	result(t, phone.call("webtab.view", `"width":390,"height":844,"touch":true,"used":2000,"request_id":"v1"`))
	ask, got = c.openAsk(a, mini, "t2", 4200)
	view, _ := ask["view"].(map[string]any)
	if view == nil || view["width"] != float64(390) || view["height"] != float64(844) || view["touch"] != true || got["tab"] != "t2" || got["machine"] != "Mac mini" {
		t.Fatalf("a page opened after the phone was used: %v %v", ask, got)
	}
	if n := phone.notice("webtab_page"); n["agent"] != c.ann || n["tab"] != "t2" {
		t.Fatalf("the phone was told %v", n)
	}
	result(t, a.call("webtab.release", `"request_id":"r2"`))
	mini.notice("webtab_user")
	mini.notice("webtab_close")

	result(t, mini.call("webtab.serve", `"used":3000,"request_id":"m2"`)) // the person went back to the Mac
	if ask, _ = c.openAsk(a, mini, "t3", 4300); ask["view"] != nil {
		t.Fatalf("a page opened after the app was used last carries a view: %v", ask)
	}
	quiet(t, phone, "the app used after the phone")
}

// A phone on the relay is never the one used last, and one whose connection ended no more.
func TestAPhoneOnTheRelayOrGoneIsNeverUsedLast(t *testing.T) {
	c := newCluster(t)
	mini := c.local()
	result(t, mini.call("webtab.serve", `"used":1000,"request_id":"m1"`))
	phone := c.device("studio", "10.0.0.1")
	result(t, phone.call("webtab.view", `"width":390,"height":844,"touch":true,"used":2000,"request_id":"v1"`))
	c.tabs.mu.Lock()
	for conn := range c.tabs.phones {
		conn.Door = rpc.RelayDoor // the door it came on is the relay
	}
	conn, _ := c.tabs.usedPhoneLocked(c.tabs.candidatesLocked())
	c.tabs.mu.Unlock()
	if conn != nil {
		t.Fatal("a phone on the relay was used last")
	}
	phone.cl.Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.tabs.mu.Lock()
		n := len(c.tabs.phones)
		c.tabs.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a phone that went away still counts")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The view of a holder reaches the app that told the tab with webtab_holder, again to a window that comes back while it is held, and
// not once the hold ends.
func TestTheHolderViewIsToldToTheApp(t *testing.T) {
	c := newCluster(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	c.openAsk(a, mini, "t1", 4100)
	c.tabs.Holder(c.ann, "Sam", &screenpipe.View{Width: 390, Height: 844, Touch: true})
	n := mini.notice("webtab_holder")
	if view, _ := n["view"].(map[string]any); n["name"] != "Sam" || view["width"] != float64(390) || view["height"] != float64(844) || view["touch"] != true {
		t.Fatalf("holder: %v", n)
	}
	result(t, mini.call("webtab.serve", `"request_id":"m2"`)) // a window that came back
	mini.notice("webtab_user")
	if n := mini.notice("webtab_holder"); n["view"] == nil || n["name"] != "Sam" {
		t.Fatalf("holder told again: %v", n)
	}
	c.tabs.Holder(c.ann, "Sam", nil) // taken again in the app
	if n := mini.notice("webtab_holder"); n["view"] != nil {
		t.Fatalf("a hold without a view: %v", n)
	}
	c.tabs.Holder(c.ann, "Sam", &screenpipe.View{Width: 390, Height: 844})
	mini.notice("webtab_holder")
	c.tabs.Holder(c.ann, "", nil)
	if n := mini.notice("webtab_holder"); n["name"] != nil || n["view"] != nil {
		t.Fatalf("the end of the hold: %v", n)
	}
}

// A connection that serves tabs, a relay one and a time far ahead are refused as a phone's view.
func TestAViewIsRefusedFromAServingAppAndForATimeAhead(t *testing.T) {
	c := newCluster(t)
	phone := c.device("studio", "10.0.0.1")
	if got := phone.call("webtab.view", `"width":390,"height":844,"used":99999999999999,"request_id":"v1"`); errText(got) == "" {
		t.Errorf("a time far ahead: %v", got)
	}
	result(t, phone.call("webtab.serve", `"request_id":"s1"`))
	if got := phone.call("webtab.view", `"width":390,"height":844,"used":1,"request_id":"v2"`); errText(got) == "" {
		t.Errorf("a serving app said a view: %v", got)
	}
}
