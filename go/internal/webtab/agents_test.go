package webtab

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// peer is one connection to the tabs: its calls, and the notices the daemon sends it.
type peer struct {
	t       *testing.T
	cl      net.Conn
	mu      sync.Mutex
	n       int
	replies chan map[string]any
	notices chan map[string]any
	arrived chan string // "reply" or the method of a notice, in the order they came
}

// arrive records what came, dropping it when nobody reads the record.
func (p *peer) arrive(what string) {
	select {
	case p.arrived <- what:
	default:
	}
}

func dialPeer(t *testing.T, tabs *Tabs, s *rpc.Server, key string) *peer {
	tabs.Register(s)
	cl, sv := net.Pipe()
	go func() { s.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
	return peerOn(t, cl, `"client":"t","protocol":1,"key":"`+key+`"`)
}

// peerOn is the connection cl, its replies and notices read apart, after a hello with params hello.
func peerOn(t *testing.T, cl net.Conn, hello string) *peer {
	p := &peer{t: t, cl: cl, replies: make(chan map[string]any, 8), notices: make(chan map[string]any, 32), arrived: make(chan string, 64)}
	go func() {
		rd := bufio.NewReader(cl)
		for {
			b, err := rd.ReadBytes('\n')
			if err != nil {
				return
			}
			var m map[string]any
			if json.Unmarshal(b, &m) != nil {
				continue
			}
			if _, isReply := m["id"]; isReply {
				p.arrive("reply")
				p.replies <- m
			} else {
				p.arrive(fmt.Sprint(m["method"]))
				p.notices <- m
			}
		}
	}()
	t.Cleanup(func() { cl.Close() })
	p.call("hello", hello)
	return p
}

func (p *peer) call(method, params string) map[string]any {
	p.mu.Lock()
	p.n++
	line := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s}}`, p.n, method, params)
	p.mu.Unlock()
	if _, err := p.cl.Write([]byte(line + "\n")); err != nil {
		p.t.Fatal(err)
	}
	select {
	case m := <-p.replies:
		return m
	case <-time.After(10 * time.Second):
		p.t.Fatalf("%s: no reply", method)
		return nil
	}
}

// notice is the next notice, which must be method.
func (p *peer) notice(method string) map[string]any {
	p.t.Helper()
	select {
	case m := <-p.notices:
		if m["method"] != method {
			p.t.Fatalf("notice %v, want %s", m, method)
		}
		return m["params"].(map[string]any)
	case <-time.After(10 * time.Second):
		p.t.Fatalf("no %s notice", method)
		return nil
	}
}

func result(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	r, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("not answered: %v", m)
	}
	return r
}

func TestAgentsDriveTheAppsWebTabsOneAtATime(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann", "gp/bob")
	ann, bob := teamtest.Key(t, home, "gp/ann"), teamtest.Key(t, home, "gp/bob")
	tabs := New()
	var heldBy, gaveBack, unheld []string
	var logged strings.Builder
	var logMu sync.Mutex
	tabs.Hooks = Hooks{Hold: func(agent, name string, _ uint64) { heldBy = append(heldBy, agent+":"+name) },
		Continue: func(agent, endpoint string, _ uint64) error {
			gaveBack = append(gaveBack, agent+" "+endpoint)
			return nil
		},
		Unhold: func(agent string) { unheld = append(unheld, agent) }}
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(f string, a ...any) {
			logMu.Lock()
			fmt.Fprintf(&logged, f+"\n", a...)
			logMu.Unlock()
		})
		s.DB = d
		return s
	}
	asAgent := func(key string) *peer { return dialPeer(t, tabs, server(key), "agent") }
	a, b := dialPeer(t, tabs, server(ann), "founder"), asAgent(bob) // ann's process says the founder key: it is still ann
	endpoint := func(n int) string { return fmt.Sprintf("http://127.0.0.1:%d/%s", 4100+n, token) }

	if got := a.call("webtab.open", `"request_id":"o0"`); !strings.Contains(errText(got), "no app serves web tabs") {
		t.Fatalf("no app: %v", got)
	}
	w := dialPeer(t, tabs, server(""), "founder")
	result(t, w.call("webtab.serve", `"request_id":"s1"`))

	// ann asks: the app opens a tab for it, then serves it under a new token once told ann uses it, and ann gets that one
	opened := make(chan map[string]any, 1)
	go func() { opened <- a.call("webtab.open", `"request_id":"o1"`) }()
	ask := w.notice("webtab_open")
	if ask["agent"] != ann || ask["url"] != "about:blank" {
		t.Fatalf("open notice: %v", ask)
	}
	result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"about:blank","title":"","endpoint":%q,"open":%q,"request_id":"s2"`, endpoint(1), ask["open"])))
	if u := w.notice("webtab_user"); u["tab"] != "t1" || u["agent"] != ann {
		t.Fatalf("user notice: %v", u)
	}
	result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"about:blank","title":"","endpoint":%q,"request_id":"s3"`, endpoint(2))))
	if got := result(t, <-opened); got["tab"] != "t1" || got["endpoint"] != endpoint(2) {
		t.Fatalf("ann's open: %v", got)
	}
	if got := result(t, a.call("webtab.open", `"request_id":"o2"`)); got["tab"] != "t1" {
		t.Fatalf("a second open is the tab it has: %v", got)
	}

	// one agent per tab, and bob is given no endpoint of ann's
	if got := b.call("webtab.use", `"tab":"t1","request_id":"u1"`); !strings.Contains(errText(got), ann+" is using this tab") ||
		strings.Contains(fmt.Sprint(got), token[8:]) {
		t.Fatalf("bob on ann's tab: %v", got)
	}
	if got := result(t, b.call("webtab.mine", ``)); got["endpoint"] != nil {
		t.Fatalf("bob's own: %v", got)
	}
	list := result(t, b.call("webtab.list", ``))
	rows := list["tabs"].([]any)
	if list["served"] != true || len(rows) != 1 || rows[0].(map[string]any)["user"] != ann || strings.Contains(fmt.Sprint(list), token[8:]) {
		t.Fatalf("bob's list: %v", list)
	}

	// a tab the person opened: bob takes it and is given its new endpoint; letting go leaves it open
	result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t2","url":"https://example.com/","title":"Example","endpoint":%q,"request_id":"s4"`, endpoint(3))))
	used := make(chan map[string]any, 1)
	go func() { used <- b.call("webtab.use", `"tab":"t2","request_id":"u2"`) }()
	if u := w.notice("webtab_user"); u["tab"] != "t2" || u["agent"] != bob {
		t.Fatalf("user notice: %v", u)
	}
	result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t2","url":"https://example.com/","title":"Example","endpoint":%q,"request_id":"s5"`, endpoint(4))))
	if got := result(t, <-used); got["endpoint"] != endpoint(4) {
		t.Fatalf("bob's use: %v", got)
	}
	if got := b.call("webtab.close", `"tab":"t2","request_id":"c1"`); !strings.Contains(errText(got), "only a web tab opened for you") {
		t.Fatalf("bob closed the person's tab: %v", got)
	}
	result(t, b.call("webtab.release", `"request_id":"r1"`))
	if u := w.notice("webtab_user"); u["tab"] != "t2" || u["agent"] != nil {
		t.Fatalf("release notice: %v", u)
	}

	// the person's click pauses ann; only the app gives it back, and an agent cannot end its own pause
	for _, m := range []string{"webtab.held", "webtab.continue", "webtab.serve", "webtab.set", "webtab.drop"} {
		if got := a.call(m, `"tab":"t1","request_id":"x-`+m+`","url":"u","title":"","endpoint":"`+endpoint(9)+`"`); errText(got) == "" {
			t.Fatalf("an agent called %s: %v", m, got)
		}
	}
	result(t, w.call("webtab.held", `"tab":"t1","request_id":"h1"`))
	result(t, w.call("webtab.continue", `"tab":"t1","request_id":"h2"`))
	if len(heldBy) != 1 || !strings.HasPrefix(heldBy[0], ann+":") || len(gaveBack) != 1 || gaveBack[0] != ann+" "+endpoint(2) {
		t.Fatalf("held %v, given back %v", heldBy, gaveBack)
	}

	// where it looks goes to the app with the box, never text; letting go closes the tab opened for it
	tabs.Look(ann, "read", nil)
	if l := w.notice("webtab_look"); l["tab"] != "t1" || l["act"] != "read" || l["box"] != nil || len(l) != 3 {
		t.Fatalf("look: %v", l)
	}
	result(t, a.call("webtab.release", `"request_id":"r2"`))
	if u := w.notice("webtab_user"); u["tab"] != "t1" || u["agent"] != nil {
		t.Fatalf("release notice: %v", u)
	}
	if c := w.notice("webtab_close"); c["tab"] != "t1" {
		t.Fatalf("close notice: %v", c)
	}
	if len(unheld) != 2 || unheld[0] != bob || unheld[1] != ann { // leaving a tab ends any hold of it
		t.Fatalf("unheld %v", unheld)
	}

	logMu.Lock()
	defer logMu.Unlock()
	if strings.Contains(logged.String(), token) {
		t.Errorf("the token was logged: %s", logged.String())
	}
	for _, q := range []struct {
		text sqltext.SQL
		args []any
	}{{"SELECT COUNT(*) FROM events WHERE payload LIKE ? ESCAPE '\\'", []any{sqltext.LikeContains(token)}},
		{"SELECT COUNT(*) FROM rpc_replies WHERE params LIKE ? ESCAPE '\\' OR reply LIKE ? ESCAPE '\\'", []any{sqltext.LikeContains(token), sqltext.LikeContains(token)}}} {
		var n int
		if err := d.QueryRow(string(q.text), q.args...).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d %v", q.text, n, err)
		}
	}
}

func TestAnAgentOnARunnerOverTheRelayIsGivenNoWebTab(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	tabs := New()
	tabs.Hooks.Runner = func(string) (string, bool) { return "n1", false }
	s := rpc.NewServer(auth{teamtest.Key(t, home, "gp/ann")}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	s.DB = d
	a := dialPeer(t, tabs, s, "agent")
	if got := a.call("webtab.open", `"request_id":"o1"`); !strings.Contains(errText(got), "relay") {
		t.Fatalf("%v", got)
	}
}

// two agents asking for one free tab at once: one has it, the other is refused; one whose new endpoint never comes is no user of it, and
// a tab opened for an ask that gave up is closed.
func TestATabGoesToOneAgentAndAFailedTakeLeavesNothing(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann", "gp/bob")
	ann, bob := teamtest.Key(t, home, "gp/ann"), teamtest.Key(t, home, "gp/bob")
	tabs := New()
	tabs.Wait = 300 * time.Millisecond
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	a, b := dialPeer(t, tabs, server(ann), "agent"), dialPeer(t, tabs, server(bob), "agent")
	w := dialPeer(t, tabs, server(""), "founder")
	result(t, w.call("webtab.serve", `"request_id":"s1"`))
	result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"u","title":"","endpoint":"http://127.0.0.1:4101/%s","request_id":"s2"`, token)))
	got := make(chan map[string]any, 2)
	go func() { got <- a.call("webtab.use", `"tab":"t1","request_id":"u1"`) }()
	go func() { got <- b.call("webtab.use", `"tab":"t1","request_id":"u2"`) }()
	first, second := <-got, <-got
	refused := 0
	for _, m := range []map[string]any{first, second} {
		if strings.Contains(errText(m), "is using this tab") {
			refused++
		}
	}
	if refused != 1 {
		t.Fatalf("both or neither had it: %v %v", first, second)
	}
	w.notice("webtab_user") // the winner, whose new endpoint never came
	w.notice("webtab_user") // and let go again
	if tabs.Tab(ann) != "" || tabs.Tab(bob) != "" {
		t.Fatalf("a take that failed left a user: %q %q", tabs.Tab(ann), tabs.Tab(bob))
	}
	if got := a.call("webtab.open", `"request_id":"o1"`); !strings.Contains(errText(got), "did not open a web tab in time") {
		t.Fatalf("an open nobody answered: %v", got)
	}
	ask := w.notice("webtab_open")
	result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t9","url":"u","title":"","endpoint":"http://127.0.0.1:4102/%s","open":%q,"request_id":"s3"`, token, ask["open"])))
	if c := w.notice("webtab_close"); c["tab"] != "t9" {
		t.Fatalf("a late tab: %v", c)
	}
}

// while a person holds its page an agent is given no endpoint; an app that stops serving makes an open refuse at once.
func TestAHeldAgentGetsNoEndpointAndAnAppThatStopsServingOpensNoTab(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	held := "Ron"
	tabs.Hooks.Held = func(agent string) string {
		if agent == ann {
			return held
		}
		return ""
	}
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	a := dialPeer(t, tabs, server(ann), "agent")
	w := dialPeer(t, tabs, server(""), "founder")
	result(t, w.call("webtab.serve", `"request_id":"s1"`))
	for _, m := range []string{"webtab.mine", "webtab.open", "webtab.use", "webtab.release", "webtab.close"} {
		if got := a.call(m, `"tab":"t1","request_id":"x-`+m+`"`); !strings.Contains(errText(got), "Ron has the page") {
			t.Fatalf("%s while held: %v", m, got)
		}
	}
	held = ""
	result(t, w.call("webtab.serve", `"stop":true,"request_id":"s2"`))
	if got := a.call("webtab.open", `"request_id":"o1"`); !strings.Contains(errText(got), "no app serves web tabs") {
		t.Fatalf("open after the app stopped: %v", got)
	}
}

// A tab the person opened is emptied of what they typed into its password fields before an agent is given it; one the person takes
// while its endpoint is on the way stays the agent's, and no endpoint is given.
func TestAnAgentIsGivenATabEmptiedAndNoneTakenMeanwhile(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	var mu sync.Mutex
	held, fails := "", true
	var emptied []string
	tabs.Hooks = Hooks{
		Held: func(string) string { mu.Lock(); defer mu.Unlock(); return held },
		Hold: func(string, string, uint64) { mu.Lock(); held = "Ron"; mu.Unlock() }, // local-ref-ok: a made-up holder
		Continue: func(string, string, uint64) error {
			mu.Lock()
			held = ""
			mu.Unlock()
			tabs.Holder(ann, "", nil) // as the hub tells of a hold it ended
			return nil
		},
		Unhold: func(string) { mu.Lock(); held = ""; mu.Unlock() },
		Empty: func(endpoint string) error {
			mu.Lock()
			defer mu.Unlock()
			emptied = append(emptied, endpoint)
			if fails {
				return fmt.Errorf("no page")
			}
			return nil
		}}
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	a, w := dialPeer(t, tabs, server(ann), "agent"), dialPeer(t, tabs, server(""), "founder")
	n := 0
	serve := func() string {
		n++
		e := fmt.Sprintf("http://127.0.0.1:%d/%s", 4100+n, token)
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"u","title":"","endpoint":%q,"request_id":"s%d"`, e, n)))
		return e
	}
	result(t, w.call("webtab.serve", `"request_id":"s"`))
	serve()
	use := func(id string, before func()) (map[string]any, string) {
		got := make(chan map[string]any, 1)
		go func() { got <- a.call("webtab.use", `"tab":"t1","request_id":"`+id+`"`) }()
		if u := w.notice("webtab_user"); u["agent"] != ann {
			t.Fatalf("user: %v", u)
		}
		before()
		e := serve()
		return <-got, e
	}
	if got, _ := use("u1", func() {}); !strings.Contains(errText(got), "could not be emptied") || tabs.Tab(ann) != "" {
		t.Fatalf("not emptied: %v", got)
	}
	w.notice("webtab_user")
	mu.Lock()
	fails = false
	mu.Unlock()
	got, e := use("u2", func() { // meanwhile another command of the agent is given no endpoint
		other := dialPeer(t, tabs, server(ann), "agent")
		for i, m := range []string{"webtab.mine", "webtab.open", "webtab.use"} {
			if got := other.call(m, fmt.Sprintf(`"tab":"t1","request_id":"p%d"`, i)); !strings.Contains(errText(got), "still being given") {
				t.Fatalf("%s meanwhile: %v", m, got)
			}
		}
	})
	if result(t, got)["endpoint"] != e || emptied[len(emptied)-1] != e {
		t.Fatalf("given %v, emptied %v", got, emptied)
	}
	result(t, a.call("webtab.release", `"request_id":"r"`))
	w.notice("webtab_user")
	got, _ = use("u3", func() { result(t, w.call("webtab.held", `"tab":"t1","request_id":"h"`)) })
	if !strings.Contains(errText(got), "Ron has the page") || strings.Contains(fmt.Sprint(got), token[8:]) || tabs.Tab(ann) != "t1" {
		t.Fatalf("taken meanwhile: %v, ann's tab %q", got, tabs.Tab(ann))
	}
	if got := a.call("webtab.mine", ``); !strings.Contains(errText(got), "Ron has the page") {
		t.Fatalf("held: %v", got)
	}
	if tabs.Hooks.Held(ann) == "" || len(emptied) != 2 {
		t.Fatalf("held %v, emptied %v", tabs.Hooks.Held(ann), emptied)
	}

	// Continue gives it; a hold of the own browser that comes meanwhile lets go of the tab, which can be used again after it
	result(t, w.call("webtab.continue", `"tab":"t1","request_id":"c"`))
	w.notice("webtab_holder")
	if result(t, a.call("webtab.mine", ``))["tab"] != "t1" {
		t.Fatal("not given after Continue")
	}
	result(t, a.call("webtab.release", `"request_id":"r2"`))
	w.notice("webtab_user")
	got, _ = use("u4", func() { mu.Lock(); held = "Ron"; mu.Unlock() })
	if !strings.Contains(errText(got), "Ron has the page") || tabs.Tab(ann) != "" {
		t.Fatalf("a hold of the own browser: %v, ann's tab %q", got, tabs.Tab(ann))
	}
}
