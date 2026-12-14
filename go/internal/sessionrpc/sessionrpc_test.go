package sessionrpc

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

type auth struct{ agent string }

func (a auth) AgentOf(int) string         { return a.agent }
func (a auth) FounderKeyOK(k string) bool { return k == "key" }

type controls struct {
	calls []string
	ok    bool
	said  string
	hold  chan struct{} // when set, Start waits until it is closed
	// entered, when set, is told each Start as it begins.
	entered chan struct{}
}

func (c *controls) rec(name string, args ...any) (bool, string, error) {
	parts := []string{name}
	for _, a := range args {
		parts = append(parts, fmt.Sprint(a))
	}
	c.calls = append(c.calls, strings.Join(parts, " "))
	return c.ok, c.said, nil
}
func (c *controls) Start(cl Call, a, repo, base string) (bool, string, error) {
	if c.entered != nil {
		c.entered <- struct{}{}
	}
	if c.hold != nil {
		<-c.hold
	}
	return c.rec("start", a, repo, base, cl.Person)
}
func (c *controls) Wake(_ Call, a string) (bool, string, error)          { return c.rec("wake", a) }
func (c *controls) Close(_ Call, a string, f bool) (bool, string, error) { return c.rec("close", a, f) }
func (c *controls) Restart(_ Call, a string, f, g bool) (bool, string, error) {
	return c.rec("restart", a, f, g)
}
func (c *controls) Park(_ Call, a string) (bool, string, error) { return c.rec("park", a) }
func (c *controls) Compact(cl Call, a string, _ func() error) (bool, string, error) {
	return c.rec("compact", a, cl.By)
}

type rig struct {
	e   *Env
	ctl *controls
	t   *testing.T
	ann string // the key of the agent ann
}

func newRig(t *testing.T) *rig {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HANDLINE_HOME", home)
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	r := &rig{t: t, ctl: &controls{ok: true, said: "done"}}
	r.e = &Env{DB: d, Home: home, Controls: r.ctl, Now: func() time.Time { return time.Unix(1_000_000, 0) }}
	teamtest.Seed(t, home, "ann")
	r.ann = teamtest.Key(t, home, "ann")
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated, terminal, worktree) VALUES(?, 'IDLE', 0, '%1', '/w')", r.ann); err != nil {
		t.Fatal(err)
	}
	return r
}

type conn struct {
	name string
	c    net.Conn
	r    *bufio.Reader
	id   int
	t    *testing.T
}

// dial is one connection to a server with the methods registered, as the founder, or as ann's own session.
func (r *rig) dial(agent bool) *conn {
	srv := rpc.NewServer(auth{agent: map[bool]string{true: r.ann}[agent]}, "sha", 1, "local", func(string, ...any) {})
	srv.DB, srv.Names = r.e.DB, teamtest.DB(r.t, r.e.Home)
	Register(srv, r.e)
	RegisterTyping(srv, r.e)
	cl, sv := net.Pipe()
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
	r.t.Cleanup(func() { cl.Close() })
	c := &conn{c: cl, r: bufio.NewReader(cl), t: r.t}
	hello := result(r.t, c.call("hello", map[string]any{"client": "t/1", "protocol": 1, "key": "key"}))
	c.name, _ = hello["caller"].(map[string]any)["name"].(string)
	return c
}

func (c *conn) call(method string, params map[string]any) map[string]any {
	c.t.Helper()
	c.id++
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	c.c.SetDeadline(time.Now().Add(5 * time.Second))
	c.c.Write(append(b, '\n'))
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		c.t.Fatalf("%s: no reply: %v", method, err)
	}
	var m map[string]any
	json.Unmarshal(line, &m)
	return m
}

func result(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	r, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("want a result, got %v", m)
	}
	return r
}

// refused is the gate of a refusal, "" for any other reply.
func refused(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	d, _ := e["data"].(map[string]any)
	g, _ := d["gate"].(string)
	return g
}

func badField(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	d, _ := e["data"].(map[string]any)
	f, _ := d["field"].(string)
	return f
}

func rid(n string) string { return "r-" + n }

// ---- session methods

func TestStartPassesTheRepoAndBaseAndAPersonIsNotHeldBack(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	if f := badField(c.call("session.start", map[string]any{"agent": "ann", "account": "a1", "request_id": rid("1")})); f != "account" {
		t.Fatalf("an account is refused, got field %q", f)
	}
	if f := badField(c.call("session.start", map[string]any{"agent": "ann", "repo": 5, "request_id": rid("2")})); f != "repo" {
		t.Fatalf("field %q", f)
	}
	got := result(t, c.call("session.start", map[string]any{"agent": "ann", "repo": "/r", "request_id": rid("3")}))
	if got["accepted"] != true || got["said"] != "done" || r.ctl.calls[0] != "start "+r.ann+" /r  true" { // no base: spawn reads the repo's default
		t.Fatalf("%v %v", got, r.ctl.calls)
	}
	again := result(t, c.call("session.start", map[string]any{"agent": "ann", "repo": "/r", "request_id": rid("3")}))
	if again["replayed"] != true || len(r.ctl.calls) != 1 {
		t.Fatalf("a retry replays and acts once: %v %v", again, r.ctl.calls)
	}
}

func TestARefusalNamesItsGateFromItsWords(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	for said, gate := range map[string]string{r.ann + ": " + TypingElsewhere + "; not starting twice": "terminal_lock", r.ann + ": no room": "state"} {
		r.ctl.ok, r.ctl.said = false, said
		if g := refused(c.call("session.park", map[string]any{"agent": "ann", "request_id": rid(said[:6] + gate)})); g != gate {
			t.Fatalf("%q: gate %q, want %q", said, g, gate)
		}
	}
	r.ctl.said = "late"
	m := c.call("session.wake", map[string]any{"agent": "ann", "request_id": rid("w2")})
	if msg := m["error"].(map[string]any)["message"]; msg != r.ann+": not woken - late" {
		t.Fatalf("%v", msg)
	}
}

func TestWakeOfAStalledAgentClearsTheStall(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	if _, err := r.e.DB.Exec("UPDATE agent_state SET state = 'STALLED', failures = 3 WHERE agent = ?", r.ann); err != nil {
		t.Fatal(err)
	}
	got := result(t, c.call("session.wake", map[string]any{"agent": "ann", "request_id": rid("1")}))
	if got["said"] != r.ann+": STALLED -> QUEUED" || len(r.ctl.calls) != 0 {
		t.Fatalf("%v %v", got, r.ctl.calls)
	}
	row, _ := db.GetAgentState(r.e.DB, r.ann)
	if row.State != "QUEUED" || row.Failures != 0 {
		t.Fatalf("%+v", row)
	}
}

func TestRestartTakesFlagsAndNoNeedlessLock(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	h := lock.TakeTerminal(r.e.Home, r.ann) // a terminal held by a typist does not stop a structured lifecycle verb
	defer h.Release()
	if badField(c.call("session.restart", map[string]any{"agent": "ann", "fresh": "yes", "request_id": rid("2")})) != "fresh" {
		t.Fatal("fresh is a flag")
	}
	result(t, c.call("session.restart", map[string]any{"agent": "ann", "fresh": true, "force": true, "request_id": rid("3")}))
	if r.ctl.calls[0] != "restart "+r.ann+" true true" {
		t.Fatalf("%v", r.ctl.calls)
	}
}

func TestCompactPassesTheCallerAndNoNeedlessLock(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	h := lock.TakeTerminal(r.e.Home, r.ann) // the handoff types later, under its own lock
	defer h.Release()
	r.ctl.said = "it hands off"
	got := result(t, c.call("session.compact", map[string]any{"agent": "ann", "request_id": rid("1")}))
	if got["said"] != "it hands off" || len(r.ctl.calls) != 1 || !strings.HasPrefix(r.ctl.calls[0], "compact "+r.ann+" ") {
		t.Fatalf("%v %v", got, r.ctl.calls)
	}
	r.ctl.ok, r.ctl.said = false, "it is mid-handoff"
	if g := refused(c.call("session.compact", map[string]any{"agent": "ann", "request_id": rid("2")})); g != "state" {
		t.Fatalf("gate %q", g)
	}
}

func TestStopTakesAModeAndKillIsForAMemberAndAbove(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	if badField(c.call("session.stop", map[string]any{"agent": "ann", "mode": "halt", "request_id": rid("1")})) != "mode" {
		t.Fatal("mode")
	}
	if badField(c.call("session.stop", map[string]any{"agent": "ann", "mode": "exit", "fresh": true, "request_id": rid("2")})) != "fresh" {
		t.Fatal("fresh is for close only")
	}
	result(t, c.call("session.stop", map[string]any{"agent": "ann", "mode": "close", "fresh": true, "request_id": rid("3")}))
	result(t, c.call("session.stop", map[string]any{"agent": "ann", "mode": "exit", "request_id": rid("3b")}))
	if strings.Join(r.ctl.calls, ";") != "close "+r.ann+" true;close "+r.ann+" false" {
		t.Fatalf("exit and close both close the session: %v", r.ctl.calls)
	}
	if g := refused(r.dial(true).call("session.stop", map[string]any{"agent": "ann", "mode": "kill", "request_id": rid("4")})); g != "role" {
		t.Fatalf("an agent session may not kill: %q", g)
	}
	if g := refused(c.call("session.stop", map[string]any{"agent": "ann", "mode": "kill", "request_id": rid("5")})); g != "state" {
		t.Fatalf("a kill ended a structured session's process group, and no agent has one: %q", g)
	}
}

// An agent acts for its owner: on another person's agent the six agent-callable session verbs reach that person's seat of it, as they do
// for that person, and on an agent of its own owner they act on the agent.
func TestAnAgentActsAsItsOwnerOnAnotherPersonsAgent(t *testing.T) {
	r := newRig(t)
	if _, err := r.e.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"ann/kims", "ann/kimhelper", "ann/annhelper"} {
		owner := map[bool]string{true: "p2", false: "p1"}[strings.HasPrefix(n, "ann/kim")]
		teamtest.Set(t, r.e.Home, n, "owner", owner)
		if _, err := r.e.DB.Exec("INSERT INTO agent_state(agent, state, updated, terminal, worktree) VALUES(?, 'IDLE', 0, '', '/w')",
			teamtest.Key(t, r.e.Home, n)); err != nil {
			t.Fatal(err)
		}
	}
	as := func(name string) *conn {
		srv := rpc.NewServer(auth{agent: teamtest.Key(t, r.e.Home, name)}, "sha", 1, "local", func(string, ...any) {})
		srv.DB, srv.Names = r.e.DB, teamtest.DB(t, r.e.Home)
		srv.SessionGate = func(caller, agent string) (string, error) { return requestref.SessionSeat(r.e.DB, caller, agent) }
		Register(srv, r.e)
		cl, sv := net.Pipe()
		go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
		t.Cleanup(func() { cl.Close() })
		c := &conn{c: cl, r: bufio.NewReader(cl), t: t}
		result(t, c.call("hello", map[string]any{"client": "t/1", "protocol": 1, "key": "key"}))
		return c
	}
	verbs := []struct {
		method string
		params map[string]any
	}{
		{"session.start", map[string]any{"repo": "/r"}}, {"session.wake", nil}, {"session.restart", nil},
		{"session.compact", nil}, {"session.park", nil}, {"session.stop", map[string]any{"mode": "close"}},
	}
	n := 0
	call := func(c *conn, method string, extra map[string]any, agent string) map[string]any {
		n++
		p := map[string]any{"agent": agent, "request_id": rid(fmt.Sprint(n))}
		for k, v := range extra {
			p[k] = v
		}
		return c.call(method, p)
	}
	kimhelper, annhelper := as("ann/kimhelper"), as("ann/annhelper")
	for _, v := range verbs {
		if g := refused(call(kimhelper, v.method, v.params, "ann")); g == "owner" || g == "role" {
			t.Errorf("%s by kim's agent on ann: gate %q, want it to reach Kim's seat", v.method, g)
		}
		if m := call(kimhelper, v.method, v.params, "ann/kims"); m["error"] != nil {
			t.Errorf("%s by kim's agent on kim's: %v", v.method, m["error"])
		}
		if m := call(annhelper, v.method, v.params, "ann"); m["error"] != nil {
			t.Errorf("%s by the founder's agent on ann: %v", v.method, m["error"])
		}
	}
	if _, seat, err := team.FindSeat(r.e.DB, r.ann, "p2"); err != nil || seat == "" || seat == r.ann {
		t.Fatalf("kim's agent acting on ann made no seat of Kim's: %q %v", seat, err)
	}
}

func TestInterruptIsRecordedOnceAndNotServedWithoutATerminalToPressEscAt(t *testing.T) {
	r := newRig(t)
	var pressed []string
	r.e.InterruptTerminal = func(_ *rpc.Conn, a string) error { pressed = append(pressed, a); return nil }
	c := r.dial(false)
	got := result(t, c.call("session.interrupt", map[string]any{"agent": "ann", "request_id": rid("1")}))
	again := result(t, c.call("session.interrupt", map[string]any{"agent": "ann", "request_id": rid("1")}))
	if got["said"] != r.ann+": interrupted" || again["replayed"] != true || len(pressed) != 1 {
		t.Fatalf("%v %v %v", got, again, pressed)
	}
	r.e.InterruptTerminal = nil
	if r.dialHas(r.dial(false), "session.interrupt") {
		t.Fatal("with no terminal to press Esc at the method is not served")
	}
}

func TestWhatTheDesignDroppedIsNotServed(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	for _, m := range []string{"session.input", "session.keys", "session.type", "agent.create"} {
		if r.dialHas(c, m) {
			t.Fatalf("%s is served", m)
		}
	}
}

func (r *rig) dialHas(c *conn, method string) bool {
	m := c.call(method, map[string]any{"agent": "ann", "request_id": rid("x" + method)})
	e, _ := m["error"].(map[string]any)
	return e == nil || e["code"] != float64(-32601)
}

func cursorNames(t *testing.T, d interface {
	Query(string, ...any) (*sql.Rows, error)
}) string {
	t.Helper()
	rows, err := d.Query("SELECT name FROM cursors WHERE name LIKE 'dialog_%' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		names = append(names, n)
	}
	return strings.Join(names, ",")
}

// seedStall puts ann (by its key, ann) in state with its counters up, and dialog marks for it and for bob.
func seedStall(t *testing.T, d *sql.DB, ann, state string) {
	t.Helper()
	for _, q := range [][]any{
		{"UPDATE agent_state SET state = ?, detail = 'x', failures = 3 WHERE agent = ?", state, ann},
		{"INSERT INTO cursors(name, row_id, updated) VALUES(?, 5, 5), (?, 6, 6), ('dialog_since:bob', 7, 7)", "dialog_since:" + ann, "dialog_title:" + ann},
	} {
		if _, err := d.Exec(q[0].(string), q[1:]...); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWakeOfAStalledAgentDropsItsDialogMarkAndNobodyElses(t *testing.T) {
	r := newRig(t)
	seedStall(t, r.e.DB, r.ann, "STALLED")
	result(t, r.dial(false).call("session.wake", map[string]any{"agent": "ann", "request_id": rid("1")}))
	if got := cursorNames(t, r.e.DB); got != "dialog_since:bob" {
		t.Fatalf("cursors left: %s", got)
	}
}

func TestUnstallOfAnAgentThatIsNotStalledLeavesItsDialogMark(t *testing.T) {
	r := newRig(t)
	seedStall(t, r.e.DB, r.ann, "RUNNING")
	cleared, said, err := r.e.Unstall(r.ann)
	if err != nil || cleared || said != addr.Ref(r.ann)+": not STALLED (RUNNING)" {
		t.Fatalf("%v %q %v", cleared, said, err)
	}
	if got, want := cursorNames(t, r.e.DB), "dialog_since:"+r.ann+",dialog_since:bob,dialog_title:"+r.ann; got != want {
		t.Fatalf("cursors: %s", got)
	}
}

// Unstall leaves the agent queued with the human's word as detail, its three failure counters at 0 and its own dialog marks gone.
func TestUnstallLeavesTheAgentQueuedWithItsCountersAndDialogMarksCleared(t *testing.T) {
	r := newRig(t)
	seedStall(t, r.e.DB, r.ann, "STALLED")
	var refreshed []string
	r.e.RefreshView = func(agent string) { refreshed = append(refreshed, agent) }
	cleared, said, err := r.e.Unstall(r.ann)
	if err != nil || !cleared || said != r.ann+": STALLED -> QUEUED" {
		t.Fatalf("%v %q %v", cleared, said, err)
	}
	if len(refreshed) != 1 || refreshed[0] != r.ann {
		t.Fatalf("its view (the card) is stored again at once: %v", refreshed)
	}
	var state, detail string
	var failed int
	q := "SELECT state, detail, failures FROM agent_state WHERE agent = ?"
	if err := r.e.DB.QueryRow(q, r.ann).Scan(&state, &detail, &failed); err != nil {
		t.Fatal(err)
	}
	if state != "QUEUED" || detail != "cleared by a human" || failed != 0 {
		t.Fatalf("%s %q %d", state, detail, failed)
	}
	if got := cursorNames(t, r.e.DB); got != "dialog_since:bob" {
		t.Fatalf("cursors: %s", got)
	}
}

func (a auth) SessionsReadable() error { return nil }

func TestAgentUnstallClearsAStallForTheFounderAndRefusesAnAgentThatIsNotStalled(t *testing.T) {
	r := newRig(t)
	c := r.dial(false)
	seedStall(t, r.e.DB, r.ann, "RUNNING")
	m := c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u1")})
	if refused(m) != "state" || m["error"].(map[string]any)["message"] != addr.Ref(r.ann)+": not STALLED (RUNNING)" {
		t.Fatalf("%v", m)
	}
	r.e.DB.Exec("UPDATE agent_state SET state = 'STALLED' WHERE agent = ?", r.ann)
	got := result(t, c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u2")}))
	row, _ := db.GetAgentState(r.e.DB, r.ann)
	if got["said"] != r.ann+": STALLED -> QUEUED" || row.State != "QUEUED" || row.Failures != 0 || cursorNames(t, r.e.DB) != "dialog_since:bob" {
		t.Fatalf("%v %+v %s", got, row, cursorNames(t, r.e.DB))
	}
	if m := c.call("agent.unstall", map[string]any{"agent": "nobody", "request_id": rid("u3")}); m["error"].(map[string]any)["data"].(map[string]any)["code"] != "not_found" {
		t.Fatalf("%v", m)
	}
	if m := r.dial(true).call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u4")}); refused(m) != "role" {
		t.Fatalf("an agent's session cleared a stall: %v", m)
	}
}

func TestAgentMoveIsAPersonsCallAndPassesTheAccountAndWhoAsked(t *testing.T) {
	r := newRig(t)
	var got []string
	r.e.Move = func(call Call, agent, account string) (bool, string, error) {
		got = append(got, fmt.Sprint(agent, " ", account, " ", call.Person))
		return account != "full", agent + " moved a -> " + account, nil
	}
	c := r.dial(false)
	res := result(t, c.call("agent.move", map[string]any{"agent": "ann", "account": "b", "request_id": rid("m1")}))
	if res["said"] != r.ann+" moved a -> b" || len(got) != 1 || got[0] != r.ann+" b true" {
		t.Fatalf("%v %v", res, got)
	}
	if m := c.call("agent.move", map[string]any{"agent": "ann", "account": "full", "request_id": rid("m2")}); refused(m) != "state" {
		t.Fatalf("a refusal: %v", m)
	}
	if m := c.call("agent.move", map[string]any{"agent": "ann", "request_id": rid("m3")}); badField(m) != "account" {
		t.Fatalf("%v", m)
	}
	if m := c.call("agent.move", map[string]any{"agent": "nobody", "account": "b", "request_id": rid("m4")}); m["error"].(map[string]any)["data"].(map[string]any)["code"] != "not_found" {
		t.Fatalf("%v", m)
	}
	if m := r.dial(true).call("agent.move", map[string]any{"agent": "ann", "account": "b", "request_id": rid("m5")}); refused(m) != "role" || len(got) != 2 {
		t.Fatalf("an agent's session moved an agent: %v %v", m, got)
	}
}

func TestAgentMoveNowStopsTheTurnThroughTheInterrupt(t *testing.T) {
	r := newRig(t)
	var stopped []string
	r.e.MoveNow = func(_ Call, agent, account string, stop func() error) (bool, string, error) {
		if account == "full" {
			return false, agent + " refused", nil
		}
		return true, agent + " -> " + account + ": " + fmt.Sprint(stop()), nil
	}
	r.e.CancelMove = func(_ Call, agent string) (bool, string, error) { return false, agent + " has no move waiting", nil }
	r.e.InterruptTerminal = func(_ *rpc.Conn, agent string) error {
		stopped = append(stopped, agent)
		return errors.New("typing elsewhere")
	}
	c := r.dial(false)
	res := result(t, c.call("agent.move_now", map[string]any{"agent": "ann", "account": "b", "request_id": rid("n1")}))
	if len(stopped) != 1 || stopped[0] != r.ann || res["said"] != r.ann+" -> b: typing elsewhere" {
		t.Fatalf("%v %v", res, stopped)
	}
	if m := c.call("agent.move_now", map[string]any{"agent": "ann", "account": "full", "request_id": rid("n3")}); refused(m) != "state" {
		t.Fatalf("%v", m)
	}
	if m := c.call("agent.move_cancel", map[string]any{"agent": "ann", "request_id": rid("n4")}); refused(m) != "state" {
		t.Fatalf("%v", m)
	}
}

func TestAgentSwitchNowIsAPersonsCallAndPassesTheAccount(t *testing.T) {
	r := newRig(t)
	var got []string
	r.e.SwitchNow = func(call Call, agent, account string) (bool, string, error) {
		got = append(got, fmt.Sprint(agent, " ", account, " ", call.Person))
		return account != "walled", agent + " moved a -> " + account, nil
	}
	c := r.dial(false)
	res := result(t, c.call("agent.switch_now", map[string]any{"agent": "ann", "account": "b", "request_id": rid("s1")}))
	if res["said"] != r.ann+" moved a -> b" || len(got) != 1 || got[0] != r.ann+" b true" {
		t.Fatalf("%v %v", res, got)
	}
	if m := c.call("agent.switch_now", map[string]any{"agent": "ann", "account": "walled", "request_id": rid("s2")}); refused(m) != "state" {
		t.Fatalf("a refusal: %v", m)
	}
	result(t, c.call("agent.switch_now", map[string]any{"agent": "ann", "request_id": rid("s3")}))
	if got[2] != r.ann+"  true" {
		t.Fatalf("no account leaves the choice to the daemon: %v", got)
	}
	if m := r.dial(true).call("agent.switch_now", map[string]any{"agent": "ann", "account": "b", "request_id": rid("s4")}); refused(m) != "role" || len(got) != 3 {
		t.Fatalf("an agent's session switched an agent: %v %v", m, got)
	}
}
