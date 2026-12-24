package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/hlclient"
)

const tabEndpoint = "http://127.0.0.1:1/0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a"

// open takes the app's web tab when the daemon gives one, and the agent's own browser, saying why, when it does not.
func TestBrowserOpenTakesTheAppsWebTabElseItsOwnBrowser(t *testing.T) {
	if e, why := pickWebTab(map[string]any{"tab": "t1", "endpoint": tabEndpoint}, nil); e != tabEndpoint || why != "" {
		t.Fatalf("given a tab: %q %q", e, why)
	}
	for _, c := range []struct {
		res  map[string]any
		err  error
		want string
	}{
		{nil, &hlclient.RPCError{Code: "refused", Message: "no app serves web tabs"}, "no app serves web tabs"},
		{nil, errors.New("the daemon is not running"), "the daemon is not running"},
		{map[string]any{}, nil, "the daemon gave no web tab"},
	} {
		if e, why := pickWebTab(c.res, c.err); e != "" || why != c.want {
			t.Errorf("%v %v: %q %q", c.res, c.err, e, why)
		}
	}
	r := newRig(t)
	calls := r.daemon(map[string]string{"webtab.open": `{"tab":"t1","endpoint":"` + tabEndpoint + `"}`})
	for _, args := range [][]string{{"open", "https://example.com/"}, {"open", "https://example.com/", "--show"}} {
		if out, errs, code := r.run(asAgent, append([]string{"browser"}, args...)...); code != 1 || out != "in the app's web tab, beside your chat\n" || errs == "" {
			t.Fatalf("%v on a web tab: %d %q %q", args, code, out, errs)
		}
	}
	if got := sent(calls())[0]; got != `webtab.open {"url":"https://example.com/"}` { // the address picks the session its page is in
		t.Fatalf("open sent %s", got)
	}
}

// With no web tab, open --show reaches the agent's own Chrome shown; open --own skips the web tab for its own headless one.
func TestBrowserOpenShowAndOwnReachTheAgentsOwnChrome(t *testing.T) {
	for _, c := range []struct {
		args       []string
		shown      bool
		asked, not string
	}{
		{[]string{"open", "https://example.com/", "--show"}, true, "webtab.open", "webtab.release"},
		{[]string{"open", "https://example.com/", "--own"}, false, "webtab.mine", "webtab.open"},
	} {
		r := newRig(t)
		aBrowserRuns(t, r.home, "a.one")
		state := filepath.Join(browser.AgentDir(r.home, "a.one"), "state.json")
		var b map[string]any
		raw, _ := os.ReadFile(state)
		_ = json.Unmarshal(raw, &b)
		b["show"] = c.shown // the running one is the kind asked for, so no other Chrome is started: the verb reaches it
		raw, _ = json.Marshal(b)
		if err := os.WriteFile(state, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		calls := r.daemon(map[string]string{"webtab.open": "error[refused]:no app serves web tabs", "screen.act": "error[input_holder]:p1 has the page"})
		_, errs, code := r.run(asAgent, append([]string{"browser"}, c.args...)...)
		s := strings.Join(sent(calls()), " ")
		if code != 1 || errs != "hl browser open: p1 has the page\n" || !strings.Contains(s, c.asked) || strings.Contains(s, c.not) {
			t.Errorf("%v: %d %q, sent %s", c.args, code, errs, s)
		}
	}
	r := newRig(t)
	r.daemon(nil)
	if _, errs, code := r.run(asAgent, "browser", "open", "https://example.com/", "--own", "--show"); code != 2 || !strings.Contains(errs, "--own is headless") {
		t.Errorf("--own --show: %d %q", code, errs)
	}
}

// close lets go of the web tab the agent drives, and leaves its own browser alone; tab lists the app's tabs, its own marked.
func TestBrowserCloseAndTabWorkOnTheAppsWebTabs(t *testing.T) {
	r := newRig(t)
	list := `{"served":true,"tabs":[{"tab":"t1","url":"https://a/","title":"A","user":"a.one","opened_by":"a.one"},` +
		`{"tab":"t2","url":"https://b/","title":"B","user":"a.two","opened_by":null}]}`
	calls := r.daemon(map[string]string{"webtab.mine": `{"tab":"t1","endpoint":"` + tabEndpoint + `"}`, "webtab.list": list,
		"webtab.use": "error[state]:a.two is using this tab"})
	out, errs, code := r.run(asAgent, "browser", "close")
	if code != 0 || !strings.Contains(out, "let go of the web tab") || errs != "" {
		t.Fatalf("close: %d %q %q", code, out, errs)
	}
	if s := strings.Join(sent(calls()), " "); !strings.Contains(s, "webtab.release") {
		t.Errorf("close sent %s", s)
	}
	out, errs, code = r.run(asAgent, "browser", "tab")
	if code != 0 || out != "* 1  A  https://a/\n  2  B  https://b/  (a.two is using it)\n" {
		t.Fatalf("tab: %d %q %q", code, out, errs)
	}
	if _, errs, code = r.run(asAgent, "browser", "tab", "2"); code != 1 || !strings.Contains(errs, "a.two is using this tab") {
		t.Fatalf("tab 2: %d %q", code, errs)
	}
	if _, errs, code = r.run(asAgent, "browser", "dialog", "accept"); code != 1 || !strings.Contains(errs, "web tab has no such control") {
		t.Fatalf("dialog: %d %q", code, errs)
	}
}

// A person has the web tab: every verb says so, close too, and none falls back to the agent's own browser.
func TestBrowserSaysWhoHasTheWebTab(t *testing.T) {
	r := newRig(t)
	no := "error[input_holder]:Ron has the page"
	r.daemon(map[string]string{"webtab.mine": no, "webtab.open": no})
	for _, args := range [][]string{{"read"}, {"eval", "1"}, {"open", "https://example.com/"}, {"open", "https://example.com/", "--show"}, {"close"}} {
		out, errs, code := r.run(asAgent, append([]string{"browser"}, args...)...)
		if code != 1 || out != "" || !strings.Contains(errs, "Ron has the page") {
			t.Errorf("%v: %d %q %q", args, code, out, errs)
		}
	}
}

// After the person closed the agent's web tab, a verb that needs the page says so and goes to no browser; tab still lists.
func TestBrowserSaysThePersonClosedTheWebTab(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"webtab.mine": "error[web_tab_closed]:the person closed your web tab", "webtab.list": `{"served":true,"tabs":[]}`})
	for _, args := range [][]string{{"read"}, {"click", "1"}} {
		out, errs, code := r.run(asAgent, append([]string{"browser"}, args...)...)
		if code != 1 || out != "" || !strings.Contains(errs, "the person closed your web tab") {
			t.Errorf("%v: %d %q %q", args, code, out, errs)
		}
	}
	if _, errs, code := r.run(asAgent, "browser", "tab"); code != 0 {
		t.Errorf("tab: %d %q", code, errs)
	}
}

// The page's Mac is gone: a verb says which and goes to no browser of its own. A page a person moved refuses a verb that acts on what was
// read before, once, and the tabs say which Mac each is on.
func TestBrowserSaysWhereThePageIs(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"webtab.mine": "error[web_tab_away]:Air, where your page is, does not answer"})
	if out, errs, code := r.run(asAgent, "browser", "read"); code != 1 || out != "" || !strings.Contains(errs, "Air, where your page is") {
		t.Errorf("away: %d %q %q", code, out, errs)
	}
	r = newRig(t)
	r.daemon(map[string]string{"webtab.mine": `{"tab":"t1","endpoint":"` + tabEndpoint + `","machine":"Air","moved":"Air"}`,
		"webtab.list": `{"served":true,"tabs":[{"tab":"t1","url":"https://a/","title":"A","user":"a.one","opened_by":null,"machine":"Air"}]}`})
	if _, errs, code := r.run(asAgent, "browser", "click", "e12"); code != 1 || !strings.Contains(errs, "your page moved to Air") {
		t.Errorf("click after a move: %d %q", code, errs)
	}
	if out, _, code := r.run(asAgent, "browser", "tab"); code != 0 || !strings.Contains(out, "your page moved to Air") || !strings.Contains(out, "https://a/  on Air") {
		t.Errorf("tab after a move: %d %q", code, out)
	}
}

// A web tab the owner stopped the agent using, and a screen it stopped, are told plainly and go to no browser of the agent's own; login
// waits for the person and says whether they are done or it still waits.
func TestBrowserSaysTheOwnerStoppedItAndWaitsForALogin(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"webtab.mine": "error[stopped]:the owner stopped your use of this tab"})
	if out, errs, code := r.run(asAgent, "browser", "read"); code != 1 || out != "" || !strings.Contains(errs, "the owner stopped your use of this tab") {
		t.Errorf("a stopped tab: %d %q %q", code, out, errs)
	}
	r = newRig(t)
	r.daemon(map[string]string{"screen.need": `{"accepted":true,"done":true}`})
	if out, _, code := r.run(asAgent, "browser", "login", "sign in"); code != 0 || !strings.Contains(out, "the person is done") {
		t.Errorf("login done: %d %q", code, out)
	}
	r = newRig(t)
	r.daemon(map[string]string{"screen.need": `{"accepted":true,"done":false}`})
	if out, _, code := r.run(asAgent, "browser", "login", "sign in"); code != 0 || !strings.Contains(out, "still waiting") {
		t.Errorf("login waits: %d %q", code, out)
	}
	r = newRig(t)
	r.daemon(map[string]string{"screen.need": "error[stopped]:the owner stopped your use of this tab"})
	if _, errs, code := r.run(asAgent, "browser", "login", "sign in"); code != 1 || !strings.Contains(errs, "the owner stopped your use of this tab") {
		t.Errorf("login stopped: %d %q", code, errs)
	}
}
