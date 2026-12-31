package screenpipe

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

type auth struct{ agent string }

func (a auth) AgentOf(int) string         { return a.agent }
func (a auth) FounderKeyOK(k string) bool { return a.agent == "" && k == "founder" }
func (a auth) SessionsReadable() error    { return nil }

// fake is a source that sends what the test gives it.
type fake struct {
	mu                         sync.Mutex
	started, stopped, released int
	frame                      func(Frame)
	ended                      func()
	inputs                     []Input
	releaseErr                 error
	typedPw                    bool          // a password the holder typed is not submitted
	gate                       chan struct{} // when set, Start waits for it
}

func (f *fake) Start(frame func(Frame), ended func()) error {
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	f.started++
	f.frame, f.ended = frame, ended
	f.mu.Unlock()
	go frame(Frame{JPEG: []byte("first"), Width: 1280, Height: 657})
	return nil
}
func (f *fake) Typed() (bool, error) { f.mu.Lock(); defer f.mu.Unlock(); return f.typedPw, nil }
func (f *fake) Stop()                { f.mu.Lock(); f.stopped++; f.mu.Unlock() }
func (f *fake) Input(ev Input) error {
	f.mu.Lock()
	f.inputs = append(f.inputs, ev)
	f.mu.Unlock()
	return nil
}
func (f *fake) Release() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.releaseErr != nil {
		return f.releaseErr
	}
	f.released++
	return nil
}
func (f *fake) send(jpeg string) {
	f.mu.Lock()
	frame := f.frame
	f.mu.Unlock()
	frame(Frame{JPEG: []byte(jpeg), Width: 1280, Height: 657})
}
func (f *fake) counts() (int, int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started, f.stopped, f.released
}

// tabbed is the fake as the app's web tab.
type tabbed struct{ *fake }

func (tabbed) WebTab() {}

// openTab makes a1's browser the web tab while hub.WebTab names one, as the daemon's opener does.
func (w *world) openTab() {
	w.hub.Open = func(agent, source string) (Source, error) {
		if agent != "a1" {
			return nil, ErrNotOpen
		}
		if w.hub.WebTab("a1") != "" {
			return tabbed{w.src}, nil
		}
		return w.src, nil
	}
}

// world is a hub with one agent, a1, whose browser is the fake, and servers for the founder and for a1.
type world struct {
	hub            *Hub
	src            *fake
	founder, agent *rpc.Server
	told           []string
	mu             sync.Mutex
}

func newWorld(t *testing.T) *world {
	db, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	w := &world{src: &fake{}}
	w.hub = &Hub{Open: func(agent, source string) (Source, error) {
		if agent != "a1" {
			return nil, ErrNotOpen
		}
		return w.src, nil
	}, Tell: func(agent, text string) { w.mu.Lock(); w.told = append(w.told, agent+": "+text); w.mu.Unlock() },
		IdleGiveBack: func(string) time.Duration { return 0 }}
	for _, as := range []string{"", "a1"} {
		s := rpc.NewServer(auth{as}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = db
		w.hub.Register(s)
		if as == "" {
			w.founder = s
		} else {
			w.agent = s
		}
	}
	return w
}

func (w *world) heard() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string{}, w.told...)
}

// client is one open connection: replies by id, notices in order.
type client struct {
	t       *testing.T
	cl      net.Conn
	mu      sync.Mutex
	next    int
	replies map[int]map[string]any
	notices []map[string]any
	got     chan struct{}
}

func dial(t *testing.T, s *rpc.Server, key string) *client {
	t.Helper()
	return dialHello(t, s, `"client":"t","protocol":1,"key":"`+key+`"`)
}

// dialHello is dial with its own hello params.
func dialHello(t *testing.T, s *rpc.Server, hello string) *client {
	t.Helper()
	cl, sv := net.Pipe()
	go func() { s.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
	c := &client{t: t, cl: cl, next: 1, replies: map[int]map[string]any{}, got: make(chan struct{}, 1000)}
	t.Cleanup(func() { cl.Close() })
	go func() {
		rd := bufio.NewReader(cl)
		for {
			b, err := rd.ReadBytes('\n')
			if err != nil {
				return
			}
			var m map[string]any
			json.Unmarshal(b, &m)
			c.mu.Lock()
			if id, ok := m["id"].(float64); ok {
				c.replies[int(id)] = m
			} else {
				c.notices = append(c.notices, m)
			}
			c.mu.Unlock()
			c.got <- struct{}{}
		}
	}()
	c.call("hello", hello)
	return c
}

// giveBack ends c's hold of on, as a holder does: it stops watching; then it watches again.
func (c *client) giveBack(on string) {
	c.t.Helper()
	result(c.t, c.call("screen.detach", on))
	result(c.t, c.call("screen.attach", on))
}

// call sends method and waits for its reply.
func (c *client) call(method, params string) map[string]any {
	c.t.Helper()
	c.mu.Lock()
	id := c.next
	c.next++
	c.mu.Unlock()
	line := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s}}`+"\n", id, method, params)
	if _, err := c.cl.Write([]byte(line)); err != nil {
		c.t.Fatal(err)
	}
	deadline := time.After(10 * time.Second)
	for {
		c.mu.Lock()
		r := c.replies[id]
		c.mu.Unlock()
		if r != nil {
			return r
		}
		select {
		case <-c.got:
		case <-deadline:
			c.t.Fatalf("no reply to %s", method)
		}
	}
}

// notice waits for the first notice named method after the first skip of them.
func (c *client) notice(method string, skip int) map[string]any {
	c.t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		c.mu.Lock()
		seen := 0
		for _, n := range c.notices {
			if n["method"] == method {
				if seen == skip {
					c.mu.Unlock()
					p, _ := n["params"].(map[string]any)
					return p
				}
				seen++
			}
		}
		c.mu.Unlock()
		select {
		case <-c.got:
		case <-deadline:
			c.t.Fatalf("no %s notice (after %d)", method, skip)
		}
	}
}

func (c *client) count(method string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, x := range c.notices {
		if x["method"] == method {
			n++
		}
	}
	return n
}

func result(t *testing.T, r map[string]any) map[string]any {
	t.Helper()
	res, ok := r["result"].(map[string]any)
	if !ok {
		t.Fatalf("not accepted: %v", r["error"])
	}
	return res
}

func refusal(r map[string]any) string {
	e, _ := r["error"].(map[string]any)
	if e == nil {
		return ""
	}
	return fmt.Sprint(e["message"])
}

var rid = 0

func req() string { rid++; return fmt.Sprintf(`,"request_id":"r%d"`, rid) }

const page = `"agent":"a1","source":"browser"`

func TestAttachAnswersTheCurrentFrameAndASourceSendsOnlyWhileWatched(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	if e, _ := c.call("screen.attach", `"agent":"a2","source":"browser"`)["error"].(map[string]any); e == nil ||
		e["data"].(map[string]any)["what"] != "source" {
		t.Fatalf("an agent with no browser open: %v", e)
	}
	if w.hub.Watched("a1", "browser") {
		t.Fatal("watched before an attach")
	}
	snap := result(t, c.call("screen.attach", page))
	if !w.hub.Watched("a1", "browser") || w.hub.Watched("a1", "sim") {
		t.Fatal("an attach is a watch of its source alone")
	}
	frame, _ := snap["frame"].(map[string]any)
	if frame == nil || frame["data"] != "Zmlyc3Q=" || frame["width"] != float64(1280) || snap["seq"] != float64(1) {
		t.Fatalf("the attach's frame: %v", snap)
	}
	if h := snap["holder"].(map[string]any); h["kind"] != "agent" || h["name"] != "a1" {
		t.Errorf("holder = %v", h)
	}
	w.src.send("second")
	if n := c.notice("screen_frame", 0); n["seq"] != float64(2) || n["data"] != "c2Vjb25k" || n["agent"] != "a1" {
		t.Errorf("the next frame: %v", n)
	}
	other := dial(t, w.founder, "founder")
	result(t, other.call("screen.attach", page))
	if started, _, _ := w.src.counts(); started != 1 {
		t.Errorf("a second watcher started the source again: %d starts", started)
	}
	result(t, c.call("screen.detach", page))
	if _, stopped, _ := w.src.counts(); stopped != 0 {
		t.Error("the source stopped while someone still watched it")
	}
	other.cl.Close() // a hang-up is a detach
	stopsOnce(t, w.src, "the source kept sending with nobody watching")
	if w.hub.Watched("a1", "browser") {
		t.Error("watched with nobody watching")
	}
	result(t, c.call("screen.attach", page))
	if started, _, _ := w.src.counts(); started != 2 {
		t.Errorf("a watcher after nobody did started nothing: %d starts", started)
	}
}

func TestInputIsRefusedUnlessTheCallerHoldsTheSource(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	click := `,"event":{"kind":"mouse","action":"down","x":10,"y":20,"button":"left"}`
	if got := refusal(c.call("screen.take", page+req())); !strings.Contains(got, "attach") {
		t.Errorf("a take by a caller that does not watch: %q", got)
	}
	result(t, c.call("screen.attach", page))
	if got := refusal(c.call("screen.input", page+click+req())); !strings.Contains(got, "take it first") {
		t.Errorf("input with nobody holding: %q", got)
	}
	taken := result(t, c.call("screen.take", page+req()))
	if h := taken["holder"].(map[string]any); h["kind"] != "person" {
		t.Errorf("the taker's hold: %v", h)
	}
	if n := c.notice("screen_holder", 0); n["holder"].(map[string]any)["kind"] != "person" {
		t.Errorf("holder notice: %v", n)
	}
	result(t, c.call("screen.input", page+click+req()))
	w.src.mu.Lock()
	got := w.src.inputs
	w.src.mu.Unlock()
	if len(got) != 1 || got[0].Kind != "mouse" || got[0].Action != "down" || got[0].X != 10 || got[0].Button != "left" {
		t.Errorf("input reached the source as %+v", got)
	}
	w.hub.mu.Lock()
	w.hub.holds[key{"a1", "browser"}].name = "someone else"
	w.hub.mu.Unlock()
	if got := refusal(c.call("screen.input", page+click+req())); got != "someone else has the page" {
		t.Errorf("input while another holds it: %q", got)
	}
	if got := refusal(c.call("screen.input", page+`,"event":{"kind":"key","action":"down"}`+req())); got == "" {
		t.Error("a key with no key was taken")
	}
}

func TestEveryPageVerbIsRefusedWhileHeldAndGivingBackReleasesAndTellsTheAgentOnce(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	a := dial(t, w.agent, "")
	result(t, a.call("screen.act", `"source":"browser","kind":"open"`))
	result(t, c.call("screen.attach", page))
	c.giveBack(page) // nobody held it: nothing to say
	result(t, c.call("screen.take", page+req()))
	name := result(t, c.call("screen.take", page+req()))["holder"].(map[string]any)["name"].(string)
	for _, kind := range append(append([]string{}, acting...), reading...) {
		if got := refusal(a.call("screen.act", `"source":"browser","kind":"`+kind+`"`)); got != name+" has the page" {
			t.Errorf("%s while held: %q", kind, got)
		}
	}
	if got := w.heard(); len(got) != 0 {
		t.Fatalf("the agent was told %v before the give back", got)
	}
	c.giveBack(page)
	if _, _, released := w.src.counts(); released != 1 {
		t.Errorf("the give back released the source %d times", released)
	}
	if got := w.heard(); len(got) != 1 || got[0] != "a1: "+name+" gave the page back" {
		t.Errorf("the agent was told %v", got)
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	// A holder that stops watching gives it back, and an agent not refused meanwhile hears nothing.
	result(t, c.call("screen.take", page+req()))
	result(t, c.call("screen.detach", page))
	if _, _, released := w.src.counts(); released != 2 {
		t.Errorf("the holder's detach released %d times in all", released)
	}
	if got := w.heard(); len(got) != 1 {
		t.Errorf("an agent never refused was told %v", got)
	}
	if got := refusal(c.call("screen.act", `"source":"browser","kind":"read"`)); got == "" {
		t.Error("a person called the agent's own screen.act")
	}
}

func TestAnActionReachesWatchersWithItsBoxAndNeverTheText(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	a := dial(t, w.agent, "")
	result(t, c.call("screen.attach", page))
	result(t, a.call("screen.act", `"source":"browser","kind":"type"`)) // before the box: a check only
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	result(t, a.call("screen.act", `"source":"browser","kind":"type","text":"hunter2","box":{"x":1,"y":2,"width":30,"height":4}`))
	n := c.notice("screen_action", 0)
	box, _ := n["box"].(map[string]any)
	if n["act"] != "type" || box == nil || box["x"] != float64(1) || box["height"] != float64(4) || n["agent"] != "a1" {
		t.Errorf("the type action: %v", n)
	}
	raw, _ := json.Marshal(n)
	if strings.Contains(string(raw), "hunter2") || strings.Contains(string(raw), "text") {
		t.Errorf("the action carries what was typed: %s", raw)
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"open"`))
	if n := c.notice("screen_action", 1); n["act"] != "open" || n["box"] != nil {
		t.Errorf("open: %v", n)
	}
	if got := c.count("screen_action"); got != 2 {
		t.Errorf("%d actions sent; the check before the box and the read send none", got)
	}
	if got := refusal(a.call("screen.act", `"source":"browser","kind":"click","box":{"x":1}`)); got == "" {
		t.Error("a box with no size was taken")
	}
}

func TestASourceIsInUseUntilItsTimeAfterTheLastActionAndClosingIt(t *testing.T) {
	if DefaultInUse != 20*time.Second {
		t.Errorf("in use lasts %s", DefaultInUse)
	}
	w := newWorld(t)
	var mu sync.Mutex
	now := time.Unix(1000, 0)
	type arm struct {
		end     func()
		stopped bool
	}
	var arms []*arm // each end of the use armed, in order
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }
	w.hub.InUse = 200 * time.Millisecond
	w.hub.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	w.hub.After = func(d time.Duration, f func()) func() {
		if d != 200*time.Millisecond {
			t.Errorf("the end armed after %s", d)
		}
		mu.Lock()
		defer mu.Unlock()
		a := &arm{end: f}
		arms = append(arms, a)
		return func() { mu.Lock(); a.stopped = true; mu.Unlock() }
	}
	changes := make(chan string, 10)
	w.hub.Changed = func(agent string) { changes <- agent }
	told := func(why string) {
		t.Helper()
		select {
		case <-changes:
		case <-time.After(5 * time.Second):
			t.Fatalf("the view was not told: %s", why)
		}
	}
	a := dial(t, w.agent, "")
	if got := w.hub.Sources("a1"); len(got) != 0 {
		t.Fatalf("sources before any use: %v", got)
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"open"`))
	told("opened")
	told("in use")
	if got := fmt.Sprint(w.hub.Sources("a1")); got != "[map[in_use:true source:browser]]" {
		t.Errorf("after open: %s", got)
	}
	advance(100 * time.Millisecond)
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`)) // the time runs from the last action
	mu.Lock()
	if len(arms) != 2 || !arms[0].stopped || arms[1].stopped {
		t.Fatalf("arms after the second action: %d, the first stopped %v: the end runs from the last action", len(arms), len(arms) > 0 && arms[0].stopped)
	}
	end := arms[1].end
	mu.Unlock()
	advance(150 * time.Millisecond)
	if got := fmt.Sprint(w.hub.Sources("a1")); got != "[map[in_use:true source:browser]]" {
		t.Errorf("150 ms after the last action: %s", got)
	}
	advance(150 * time.Millisecond)
	if got := fmt.Sprint(w.hub.Sources("a1")); got != "[map[in_use:false source:browser]]" {
		t.Errorf("past its time: %s", got)
	}
	end()
	told("no longer in use")
	select {
	case <-changes:
		t.Error("the view was told more than opened, in use and no longer in use")
	default:
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"close"`))
	if got := w.hub.Sources("a1"); len(got) != 0 {
		t.Errorf("after close: %v", got)
	}
}

func TestAHoldWhosePasswordsCannotBeEmptiedStaysHeld(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	a := dial(t, w.agent, "")
	result(t, c.call("screen.attach", page))
	name := result(t, c.call("screen.take", page+req()))["holder"].(map[string]any)["name"].(string)
	w.src.mu.Lock()
	w.src.releaseErr = errors.New("the page did not answer")
	w.src.mu.Unlock()
	c.giveBack(page)
	if got := refusal(a.call("screen.act", `"source":"browser","kind":"eval"`)); got != name+" has the page" {
		t.Errorf("the agent after a failed give back: %q", got)
	}
	w.src.mu.Lock()
	w.src.releaseErr = nil
	w.src.mu.Unlock()
	c.giveBack(page)
	result(t, a.call("screen.act", `"source":"browser","kind":"eval"`))
}

func TestASourceThatEndsTellsItsWatchersAndIsClearedBeforeTheAgentGoesOn(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	a := dial(t, w.agent, "")
	result(t, c.call("screen.attach", page))
	name := result(t, c.call("screen.take", page+req()))["holder"].(map[string]any)["name"].(string)
	refusal(a.call("screen.act", `"source":"browser","kind":"read"`))
	w.src.mu.Lock()
	ended := w.src.ended
	w.src.mu.Unlock()
	ended()
	if n := c.notice("screen_ended", 0); n["agent"] != "a1" {
		t.Errorf("ended: %v", n)
	}
	if _, stopped, released := w.src.counts(); stopped < 1 || released != 1 {
		t.Errorf("after the end: %d stops, %d releases", stopped, released)
	}
	if got := w.heard(); len(got) != 1 || got[0] != "a1: "+name+" gave the page back" {
		t.Errorf("told %v", got)
	}
	if got := refusal(c.call("screen.take", page+req())); !strings.Contains(got, "attach") {
		t.Errorf("a take after the end: %q", got)
	}
}

func TestALeaveWhileTheSourceStartsStopsItOnceItHasStarted(t *testing.T) {
	w := newWorld(t)
	w.src.gate = make(chan struct{})
	conn, k := &rpc.Conn{}, key{"a1", "browser"}
	joined := make(chan error, 1)
	go func() { _, err := w.hub.join(conn, k, k.agent); joined <- err }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		w.hub.mu.Lock()
		ch := w.hub.chans[key{"a1", "browser"}]
		w.hub.mu.Unlock()
		if ch != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the attach made no channel")
		}
		time.Sleep(5 * time.Millisecond)
	}
	w.hub.leave(conn, k)
	close(w.src.gate)
	if err := <-joined; !errors.Is(err, ErrNotOpen) {
		t.Errorf("the attach left while it started: %v", err)
	}
	stopsOnce(t, w.src, "a source left while it started kept running")
}

// stopsOnce waits for f's first stop, failing with why after 5 s.
func stopsOnce(t *testing.T, f *fake, why string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for _, stopped, _ := f.counts(); stopped != 1; _, stopped, _ = f.counts() {
		if time.Now().After(deadline) {
			t.Fatal(why)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAnAttachToNoSourceLeavesNothingRunning(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	c.call("screen.attach", `"agent":"a2","source":"browser"`)
	before := runtime.NumGoroutine()
	for range 20 {
		c.call("screen.attach", `"agent":"a2","source":"browser"`)
	}
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before+2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before+2 {
		t.Errorf("20 attaches to no source left %d goroutines more", after-before)
	}
}

func TestADeviceIsHeldAndShownAsThePageIsUnderItsOwnWords(t *testing.T) {
	w := newWorld(t)
	const dev = `"agent":"a1","source":"sim"`
	c := dial(t, w.founder, "founder")
	a := dial(t, w.agent, "")
	result(t, c.call("screen.attach", dev))
	result(t, a.call("screen.act", `"source":"sim","kind":"tap"`)) // before the target is found: a check only
	result(t, a.call("screen.act", `"source":"sim","kind":"tap","box":{"x":100,"y":200,"width":0,"height":0}`))
	result(t, a.call("screen.act", `"source":"sim","kind":"type"`))
	if n := c.notice("screen_action", 0); n["act"] != "tap" || n["source"] != "sim" || n["box"].(map[string]any)["y"] != float64(200) {
		t.Errorf("the tap: %v", n)
	}
	if n := c.notice("screen_action", 1); n["act"] != "type" || n["box"] != nil {
		t.Errorf("a device's typing has no box and is shown: %v", n)
	}
	if got := c.count("screen_action"); got != 2 {
		t.Errorf("%d actions sent, want the boxed tap and the type", got)
	}
	result(t, c.call("screen.take", dev+req()))
	name := result(t, c.call("screen.take", dev+req()))["holder"].(map[string]any)["name"].(string)
	for _, kind := range []string{"tap", "swipe", "type", "button", "rotate", "launch", "install", "openurl", "stop", "uninstall", "close"} {
		if got := refusal(a.call("screen.act", `"source":"sim","kind":"`+kind+`"`)); got != name+" has the device" {
			t.Errorf("%s while held: %q", kind, got)
		}
	}
	result(t, c.call("screen.input", dev+`,"event":{"kind":"text","text":"hi"}`+req()))
	c.giveBack(dev)
	if got := w.heard(); len(got) != 1 || got[0] != "a1: "+name+" gave the device back" {
		t.Errorf("the agent was told %v", got)
	}
	result(t, a.call("screen.act", `"source":"sim","kind":"tap"`))
}

// A page's notices go out in the order they were given, off the caller, while one held up does not hold up another page's.
func TestNoticesGoOutInOrderPerPageAndASlowOneHoldsUpNoOther(t *testing.T) {
	var h Hub
	a, b := key{"a1", "sim"}, key{"a2", "browser"}
	hold := make(chan struct{})
	got := make(chan string, 10)
	h.inOrder(a, func() { <-hold; got <- "a0" })
	for _, n := range []string{"a1", "a2"} {
		h.inOrder(a, func() { got <- n })
	}
	h.inOrder(b, func() { got <- "b0" })
	select {
	case n := <-got:
		if n != "b0" {
			t.Fatalf("first out: %s, want the other page's", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a held-up page held up another page")
	}
	close(hold)
	for _, want := range []string{"a0", "a1", "a2"} {
		select {
		case n := <-got:
			if n != want {
				t.Fatalf("got %s, want %s", n, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no %s", want)
		}
	}
}

// The person's hold of the app's web tab is taken outside a watch: every verb is refused until it is given back, which releases the page
// and tells the refused agent once; each act on it, the reading ones too, is told to the tab as a look with its box; the view names the tab.
func TestAWebTabIsHeldOutsideAWatchAndToldWhereTheAgentLooks(t *testing.T) {
	w := newWorld(t)
	var looks []string
	w.hub.WebTab = func(agent string) string { return map[string]string{"a1": "t1"}[agent] }
	w.hub.Look = func(agent, kind string, box any) {
		w.mu.Lock()
		looks = append(looks, fmt.Sprintf("%s %s %v", agent, kind, box != nil))
		w.mu.Unlock()
	}
	a := dial(t, w.agent, "")
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	result(t, a.call("screen.act", `"source":"browser","kind":"click"`))
	result(t, a.call("screen.act", `"source":"browser","kind":"click","box":{"x":1,"y":2,"width":3,"height":4}`))
	if s := w.hub.Sources("a1"); len(s) != 1 || s[0].(map[string]any)["web_tab"] != "t1" || s[0].(map[string]any)["machine"] != nil {
		t.Fatalf("the view: %v", s)
	}
	w.hub.WebTabOn = func(string) string { return "air" }
	if s := w.hub.Sources("a1"); s[0].(map[string]any)["machine"] != "air" {
		t.Fatalf("the view names the tab's machine: %v", s)
	}
	w.hub.HoldTab("a1", "Ron", 0) // local-ref-ok: a made-up holder
	if got := refusal(a.call("screen.act", `"source":"browser","kind":"wait"`)); got != "Ron has the page" {
		t.Fatalf("while held: %q", got)
	}
	if w.hub.HeldTab("a1") != "Ron" {
		t.Fatal("not held")
	}
	if err := w.hub.GiveBackTab("a1", 0, w.src.Release); err != nil {
		t.Fatal(err)
	}
	if _, _, released := w.src.counts(); released != 1 {
		t.Errorf("released %d times", released)
	}
	if got := w.heard(); len(got) != 1 || got[0] != "a1: Ron gave the page back" {
		t.Errorf("told %v", got)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if strings.Join(looks, "|") != "a1 read false|a1 click true" {
		t.Errorf("looks %v", looks)
	}
}

// The hold of the web tab is not the hold of the agent's own browser: a give-back of either leaves the other, and the agent stays refused.
func TestAWebTabsHoldAndTheOwnBrowsersEndApart(t *testing.T) {
	w := newWorld(t)
	a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	result(t, p.call("screen.attach", `"agent":"a1","source":"browser"`))
	result(t, p.call("screen.take", page+req()))
	w.hub.HoldTab("a1", "Ron", 0) // local-ref-ok: a made-up holder
	if err := w.hub.GiveBackTab("a1", 0, nil); err != nil {
		t.Fatal(err)
	}
	if got := refusal(a.call("screen.act", `"source":"browser","kind":"read"`)); got == "" {
		t.Fatal("the tab's end gave the own browser back")
	}
	w.hub.HoldTab("a1", "Ron", 0) // local-ref-ok: a made-up holder
	result(t, p.call("screen.detach", `"agent":"a1","source":"browser"`))
	if _, _, released := w.src.counts(); released != 1 {
		t.Errorf("the own browser was released %d times", released)
	}
	if got := refusal(a.call("screen.act", `"source":"browser","kind":"read"`)); got != "Ron has the page" {
		t.Fatalf("the watch's end gave the tab back: %q", got)
	}
}

// An agent's browser that is the app's web tab has one holder wherever it is taken: a Take over in a watch holds the tab, as the person's
// click in the app does, and the app is told; a hold taken in the app is given back by the same person from a watch, and another's is
// not; input reaches the page only while the caller holds it; the holder's leaving the watch gives back only a hold taken in one.
func TestAWebTabHasOneHolderInTheAppAndInAWatch(t *testing.T) {
	w := newWorld(t)
	var told []string
	w.hub.WebTab = func(agent string) string { return map[string]string{"a1": "t1"}[agent] }
	w.hub.TabHolder = func(agent, name string, _ *View) { w.mu.Lock(); told = append(told, agent+":"+name); w.mu.Unlock() }
	w.openTab()
	toldNow := func() string { w.mu.Lock(); defer w.mu.Unlock(); return strings.Join(told, "|") }
	a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
	click := `,"event":{"kind":"mouse","action":"down","x":10,"y":20,"button":"left"}`
	result(t, p.call("screen.attach", page))
	if got := refusal(p.call("screen.input", page+click+req())); !strings.Contains(got, "take it first") {
		t.Fatalf("input before a take: %q", got)
	}
	result(t, p.call("screen.take", page+req()))
	w.hub.mu.Lock()
	hd := w.hub.holds[webTab("a1")]
	own := w.hub.holds[key{"a1", "browser"}]
	w.hub.mu.Unlock()
	if hd == nil || own != nil {
		t.Fatalf("a take in a watch held the tab %v, the own browser %v", hd, own)
	}
	me := hd.name
	if got := toldNow(); got != "a1:"+me {
		t.Fatalf("the app was told %q", got)
	}
	if got := refusal(a.call("screen.act", `"source":"browser","kind":"read"`)); got == "" {
		t.Fatal("the agent read a page taken in a watch")
	}
	result(t, p.call("screen.input", page+click+req()))
	p.giveBack(page)
	if _, _, released := w.src.counts(); released != 1 {
		t.Errorf("released %d times", released)
	}
	if got := toldNow(); got != "a1:"+me+"|a1:" {
		t.Fatalf("the app was told %q", got)
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))

	w.hub.HoldTab("a1", me, 0) // the same person's click in the app
	if got := refusal(p.call("screen.input", page+click+req())); got != "" {
		t.Fatalf("the holder's input from a watch: %q", got)
	}
	if err := w.hub.GiveBackTab("a1", 0, nil); err != nil {
		t.Fatal(err)
	}
	w.hub.HoldTab("a1", "Someone", 0)
	if got := refusal(p.call("screen.input", page+click+req())); got != "Someone has the page" {
		t.Fatalf("input while another holds the tab: %q", got)
	}
	result(t, p.call("screen.detach", page))
	if w.hub.HeldTab("a1") != "Someone" {
		t.Fatal("leaving the watch gave back a hold taken in the app")
	}
	if err := w.hub.GiveBackTab("a1", 0, nil); err != nil {
		t.Fatal(err)
	}
	result(t, p.call("screen.attach", page))
	result(t, p.call("screen.take", page+req()))
	result(t, p.call("screen.detach", page))
	if who := w.hub.HeldTab("a1"); who != "" {
		t.Fatalf("leaving the watch kept its own take: %q", who)
	}
	w.src.mu.Lock()
	n := len(w.src.inputs)
	w.src.mu.Unlock()
	if n != 2 {
		t.Errorf("%d inputs reached the page, want the holder's 2", n)
	}
}

// A tab taken in a watch and then let go of still goes back when the watch is left; a watch whose source is no longer what the agent
// drives ends, and with it a tab hold taken in it.
func TestATakenTabLetGoOfIsGivenBackAndAWatchFollowsTheAgentsBrowser(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	tab := "t1"
	w.hub.WebTab = func(agent string) string { mu.Lock(); defer mu.Unlock(); return map[string]string{"a1": tab}[agent] }
	setTab := func(s string) { mu.Lock(); tab = s; mu.Unlock() }
	w.openTab()
	a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
	result(t, p.call("screen.attach", page))
	result(t, p.call("screen.take", page+req()))
	setTab("") // let go of without the hub's word
	result(t, p.call("screen.detach", page))
	if who := w.hub.HeldTab("a1"); who != "" {
		t.Fatalf("still held by %q", who)
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))

	setTab("t1")
	result(t, p.call("screen.attach", page))
	setTab("")
	w.hub.Follow("a1") // its watch began on the tab
	p.notice("screen_ended", 0)
	result(t, p.call("screen.attach", page))
	w.hub.Follow("a1")
	if p.count("screen_ended") != 1 {
		t.Fatal("a watch of what the agent still drives ended")
	}
	result(t, p.call("screen.detach", page))
	setTab("t1")
	result(t, p.call("screen.attach", page))
	result(t, p.call("screen.take", page+req()))
	setTab("")
	w.hub.Follow("a1")
	p.notice("screen_ended", 1)
	if who := w.hub.HeldTab("a1"); who != "" {
		t.Fatalf("the tab taken in the watch that ended is still held by %q", who)
	}
}

// A watch of the agent's web tab marks no own browser open, and its end closes none: the browser is in the screens while the tab is the
// agent's or its own browser was opened.
func TestAWebTabWatchLeavesTheOwnBrowserAsItWas(t *testing.T) {
	for _, ownRuns := range []bool{false, true} {
		w := newWorld(t)
		var mu sync.Mutex
		tab := "t1"
		w.hub.WebTab = func(agent string) string { mu.Lock(); defer mu.Unlock(); return map[string]string{"a1": tab}[agent] }
		w.openTab()
		a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
		if ownRuns {
			mu.Lock()
			tab = ""
			mu.Unlock()
			result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
			mu.Lock()
			tab = "t1"
			mu.Unlock()
		}
		result(t, p.call("screen.attach", page))
		mu.Lock()
		tab = ""
		mu.Unlock()
		w.hub.Follow("a1")
		p.notice("screen_ended", 0)
		if got, want := len(w.hub.Sources("a1")), map[bool]int{false: 0, true: 1}[ownRuns]; got != want {
			t.Fatalf("own browser running %v: %d screens after the tab watch ended, want %d", ownRuns, got, want)
		}
	}
}

// failedTab is a web tab whose watch cannot start: the app serves none now.
type failedTab struct{ *fake }

func (failedTab) WebTab()                         {}
func (failedTab) Start(func(Frame), func()) error { return ErrNotOpen }

// The agent's own browser stays in its screens when its watch moves to a web tab the agent took, or a watch of that tab cannot start.
func TestTheOwnBrowserStaysOpenAcrossItsWebTab(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	tab := ""
	w.hub.WebTab = func(agent string) string { mu.Lock(); defer mu.Unlock(); return map[string]string{"a1": tab}[agent] }
	setTab := func(s string) { mu.Lock(); tab = s; mu.Unlock() }
	w.openTab()
	a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	result(t, p.call("screen.attach", page))
	setTab("t1")
	w.hub.Follow("a1")
	p.notice("screen_ended", 0)
	w.hub.Open = func(string, string) (Source, error) { return failedTab{w.src}, nil }
	if m := p.call("screen.attach", page); m["error"] == nil {
		t.Fatalf("a tab watch that cannot start: %v", m)
	}
	setTab("")
	if got := w.hub.Sources("a1"); len(got) != 1 {
		t.Fatalf("own browser's screens after the tab: %v", got)
	}
}

// A take of the agent's web tab carries the holder's view to the app with the hold, a take again follows a turned screen, a half size or
// one out of bounds is refused, another source ignores the view, and the holder going away ends the hold as it ends one without a view.
func TestATakeCarriesTheHoldersViewAndItsEndGivesTheTabBack(t *testing.T) {
	w := newWorld(t)
	var told []string
	w.hub.WebTab = func(agent string) string { return map[string]string{"a1": "t1"}[agent] }
	w.hub.TabHolder = func(agent, name string, view *View) {
		w.mu.Lock()
		defer w.mu.Unlock()
		if view == nil {
			told = append(told, agent+":"+name+":none")
			return
		}
		told = append(told, fmt.Sprintf("%s:%s:%dx%d:%v", agent, name, view.Width, view.Height, view.Touch))
	}
	w.openTab()
	toldNow := func() []string { w.mu.Lock(); defer w.mu.Unlock(); return append([]string(nil), told...) }
	p := dial(t, w.founder, "founder")
	result(t, p.call("screen.attach", page))
	for _, bad := range []string{`"width":390`, `"height":844`, `"width":50,"height":844`, `"width":390,"height":9000`, `"width":390.5,"height":844`} {
		if got := refusal(p.call("screen.take", page+","+bad+req())); got == "" {
			t.Errorf("a take with %s was accepted", bad)
		}
	}
	if len(toldNow()) != 0 {
		t.Fatalf("a refused take told the app: %v", toldNow())
	}
	result(t, p.call("screen.take", page+`,"width":390,"height":844,"touch":true`+req()))
	me := w.hub.HeldTab("a1")
	if got := toldNow(); len(got) != 1 || got[0] != "a1:"+me+":390x844:true" {
		t.Fatalf("the app was told %v", got)
	}
	result(t, p.call("screen.take", page+`,"width":844,"height":390,"touch":true`+req())) // the phone turned
	if got := toldNow(); len(got) != 2 || got[1] != "a1:"+me+":844x390:true" {
		t.Fatalf("a take at a turned screen told %v", got)
	}
	p.cl.Close() // the device goes away
	deadline := time.Now().Add(5 * time.Second)
	for len(toldNow()) < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := toldNow(); len(got) != 3 || got[2] != "a1::none" {
		t.Fatalf("the hold's end told %v", got)
	}
	if w.hub.HeldTab("a1") != "" {
		t.Fatal("the tab stays held after its holder went away")
	}
	// a person's take with no view in a watch lays out nothing
	q := dial(t, w.founder, "founder")
	result(t, q.call("screen.attach", page))
	result(t, q.call("screen.take", page+req()))
	if got := toldNow(); got[len(got)-1] != "a1:"+w.hub.HeldTab("a1")+":none" {
		t.Fatalf("a take without a view told %v", got)
	}
}

// A person who takes the page again before the end of their hold of the tab the agent left has run holds the new tab past that end.
func TestATakeAfterTheAgentChangedTabsOutlivesTheLeftTabsEnd(t *testing.T) {
	w := newWorld(t)
	tab := uint64(1)
	w.hub.WebTab = func(string) string { return "t1" }
	w.hub.TabUse = func(string) uint64 { w.mu.Lock(); defer w.mu.Unlock(); return tab }
	w.openTab()
	p := dial(t, w.founder, "founder")
	result(t, p.call("screen.attach", page))
	result(t, p.call("screen.take", page+req()))
	w.mu.Lock()
	tab = 2
	w.mu.Unlock()
	result(t, p.call("screen.take", page+req()))
	w.hub.GiveBackLeftTab("a1")
	if w.hub.HeldTab("a1") == "" {
		t.Fatal("the left tab's end gave back the take of the new one")
	}
}
