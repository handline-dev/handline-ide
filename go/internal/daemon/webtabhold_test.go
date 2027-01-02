package daemon

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// The daemon joins the tabs to the screens: a person's click in the app pauses the agent, and the tab's end ends that pause.
func TestAPauseInAWebTabHoldsUntilTheTabGoes(t *testing.T) {
	t.Parallel()
	d, _ := startPort(t, func(cfg *Config) { cfg.Auth = fakeAuth{key: "k", agent: "alice"} })
	token, _ := pair(t, d, "viewer")
	app, agent := helloAs(t, d, token), pipeTo(t, d, "")
	call := func(method string, params map[string]any) {
		t.Helper()
		if reply := askCall(t, app, method, params); reply["result"] == nil {
			t.Fatalf("%s: %v", method, reply)
		}
	}
	set := func(open any, request, digit string) {
		t.Helper()
		params := map[string]any{"tab": "t1", "url": "u", "title": "", "request_id": request,
			"endpoint": "http://127.0.0.1:4100/" + strings.Repeat(digit, 64)}
		if open != nil {
			params["open"] = open
		}
		call("webtab.set", params)
	}
	call("webtab.serve", map[string]any{"request_id": "serve"})
	agent.say(`{"jsonrpc":"2.0","id":2,"method":"webtab.open","params":{"request_id":"open","url":"https://example.com"}}`)
	set(nextPageNotice(t, app, "webtab_open")["open"], "first", "a")
	nextPageNotice(t, app, "webtab_user")
	set(nil, "fresh", "b")
	if reply := agent.next(); reply["result"] == nil {
		t.Fatalf("open: %v", reply)
	}
	call("webtab.held", map[string]any{"tab": "t1", "request_id": "held"})
	if d.screens.HeldTab("alice") == "" {
		t.Fatal("the click paused nothing")
	}
	call("webtab.drop", map[string]any{"tab": "t1", "request_id": "drop"})
	if who := d.screens.HeldTab("alice"); who != "" {
		t.Fatalf("%q still holds a tab that is gone", who)
	}
}

func TestReplacedSessionCannotReleaseTheNewSessionsTab(t *testing.T) {
	d, _ := startPort(t, func(cfg *Config) { cfg.Auth = fakeAuth{key: "k", agent: "alice"} })
	token, _ := pair(t, d, "viewer")
	app, agent := helloAs(t, d, token), pipeTo(t, d, "")
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'alice','session_prepared','{"launch":"new"}')`); err != nil {
		t.Fatal(err)
	}
	d.nodes.Prepared("alice", "new")
	if reply := askCall(t, app, "webtab.serve", map[string]any{"request_id": "serve"}); reply["result"] == nil {
		t.Fatal(reply)
	}
	agent.say(`{"jsonrpc":"2.0","id":2,"method":"webtab.open","params":{"request_id":"open","url":"https://example.com"}}`)
	open := nextPageNotice(t, app, "webtab_open")["open"]
	set := func(request, digit string, opening any) {
		t.Helper()
		params := map[string]any{"tab": "t1", "url": "u", "title": "", "request_id": request,
			"endpoint": "http://127.0.0.1:4100/" + strings.Repeat(digit, 64)}
		if opening != nil {
			params["open"] = opening
		}
		if reply := askCall(t, app, "webtab.set", params); reply["result"] == nil {
			t.Fatal(reply)
		}
	}
	set("first", "a", open)
	nextPageNotice(t, app, "webtab_user")
	set("fresh", "b", nil)
	if reply := agent.next(); reply["result"] == nil {
		t.Fatal(reply)
	}
	d.hooks.TurnEnded("alice", db.TurnEnd{Kind: "SessionEnd", Launch: "old"})
	if _, _, ok := d.webtabs.Mine("alice"); !ok {
		t.Fatal("old session released the new tab")
	}
	d.nodes.Prepared("alice", "next")
	if _, _, ok := d.webtabs.Mine("alice"); ok {
		t.Fatal("new launch did not release the old tab")
	}
}
