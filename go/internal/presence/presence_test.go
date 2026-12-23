package presence

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// devices is a network gate whose token is the device id, each paired to the person in its map ("" for the owner's).
type devices map[string]string

func (d devices) Know(token string) (bool, error) { _, ok := d[token]; return ok, nil }
func (d devices) Login(token, _ string, _ func()) (string, string, string, func(), bool, error) {
	person, ok := d[token]
	return token, token, person, func() {}, ok, nil
}
func (devices) Live(string) bool  { return true }
func (devices) Owner(string) bool { return false }

type auth struct{ agent string }

func (a auth) AgentOf(int) string         { return a.agent }
func (a auth) FounderKeyOK(k string) bool { return a.agent == "" && k == "founder" }
func (a auth) SessionsReadable() error    { return nil }

type rig struct {
	t       *testing.T
	db      *sql.DB
	tr      *Tracker
	changed atomic.Int32
	member  string
}

func newRig(t *testing.T) *rig {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r := &rig{t: t, db: db, tr: New(), member: "p2"}
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '', 0), (6, 'lab', '', 0)"} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	r.tr.Changed = func() { r.changed.Add(1) }
	r.tr.Phone = func(device string) bool { return device == "phone" || device == "phone2" }
	return r
}

func (r *rig) server(transport string, a auth) *rpc.Server {
	s := rpc.NewServer(a, "x", 1, transport, r.t.Logf)
	s.DB = r.db
	s.Founder = func() string { return "p1" }
	if transport == "network" {
		s.Net = devices{"phone": "", "phone2": "", "mac": "", "mias-mac": r.member}
	}
	s.Wrap("hello", r.tr.Hello)
	r.tr.Register(s)
	return s
}

// open serves one connection that says hello with params, and is its call and its hang-up, which returns once the close is handled.
func (r *rig) open(s *rpc.Server, hello string) (call func(method, params string) map[string]any, hangUp func()) {
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { s.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
	rd := bufio.NewReader(cl)
	n := 0
	call = func(method, params string) map[string]any {
		n++
		if err := cl.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			r.t.Fatal(err)
		}
		line := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s}}`, n, method, params)
		if _, err := cl.Write([]byte(line + "\n")); err != nil {
			r.t.Fatal(err)
		}
		b, err := rd.ReadBytes('\n')
		if err != nil {
			r.t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			r.t.Fatalf("reply %s: %v", b, err)
		}
		return m
	}
	if m := call("hello", `"protocol":1,`+hello); m["error"] != nil {
		r.t.Fatalf("hello %s: %v", hello, m["error"])
	}
	return call, func() { cl.Close(); <-done }
}

var rid atomic.Int64

func report(call func(string, string) map[string]any, office string) map[string]any {
	return call("presence.office", fmt.Sprintf(`"workspace":%s,"request_id":"r%d"`, office, rid.Add(1)))
}

func refusal(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	d, _ := e["data"].(map[string]any)
	g, _ := d["gate"].(string)
	if g == "" && e != nil {
		g = fmt.Sprint(e["message"])
	}
	return g
}

// A person is here while any of their devices holds a connection, and their office is the one their newest report names.
func TestAPersonIsHereWhileAConnectionIsOpenAndTheirOfficeIsTheNewestReport(t *testing.T) {
	r := newRig(t)
	s := r.server("network", auth{})
	if got := r.tr.Of(r.member); got != (State{}) {
		t.Fatalf("no connection: %+v", got)
	}
	one, hangOne := r.open(s, `"client":"electron","token":"mias-mac"`)
	two, hangTwo := r.open(s, `"client":"electron","token":"mias-mac"`)
	if got := r.tr.Of(r.member); got != (State{Here: true}) || r.changed.Load() != 1 {
		t.Fatalf("two connections, no report: %+v, %d changes", got, r.changed.Load())
	}
	if m := report(one, `"w5"`); m["error"] != nil {
		t.Fatal(m)
	}
	report(two, `"w6"`)
	if got := r.tr.Of(r.member); got != (State{Here: true, Office: "w6"}) {
		t.Fatalf("the newest report is w6: %+v", got)
	}
	report(one, `"w5"`)
	if got := r.tr.Of(r.member); got.Office != "w5" {
		t.Fatalf("one reported again: %+v", got)
	}
	n := r.changed.Load()
	report(one, `"w5"`)
	if r.changed.Load() != n {
		t.Error("a report that moves nothing tells no change")
	}
	hangOne()
	if got := r.tr.Of(r.member); got != (State{Here: true, Office: "w6"}) {
		t.Fatalf("its report went with its connection: %+v", got)
	}
	if m := two("presence.office", `"request_id":"none"`); m["error"] == nil {
		t.Errorf("a report that names no workspace, not even null, is refused: %v", m)
	}
	if got := r.tr.Of(r.member); got.Office != "w6" {
		t.Fatalf("a refused report leaves the office: %+v", got)
	}
	if m := report(two, "null"); m["error"] != nil {
		t.Fatal(m)
	}
	if got := r.tr.Of(r.member); got != (State{Here: true}) {
		t.Fatalf("an app in no office: %+v", got)
	}
	hangTwo()
	if got := r.tr.Of(r.member); got != (State{}) {
		t.Fatalf("every connection closed: %+v", got)
	}
	if got := r.tr.Of("p1"); got.Here {
		t.Errorf("another person's connection is not the owner's: %+v", got)
	}
	_, hang := r.open(s, `"client":"electron","token":"mias-mac"`)
	defer hang()
	for _, bad := range []string{`"shop"`, `"a5"`, `5`} {
		call, h := r.open(s, `"client":"electron","token":"mias-mac"`)
		if refusal(report(call, bad)) == "" {
			t.Errorf("workspace %s is refused", bad)
		}
		h()
	}
	call, h := r.open(s, `"client":"electron","token":"mias-mac"`)
	defer h()
	if m := report(call, `"w9"`); m["error"] == nil {
		t.Errorf("a workspace that is not there is refused: %v", m)
	}
}

// With only phones connected and none reporting, a person is in "phone"; a phone that reports names its office, and a connection that is
// not a phone's leaves them in none.
func TestOnlyPhonesConnectedReadsPhone(t *testing.T) {
	r := newRig(t)
	s := r.server("network", auth{})
	phone, hangPhone := r.open(s, `"client":"ios","token":"phone"`)
	_, hangPhone2 := r.open(s, `"client":"ios","token":"phone2"`)
	if got := r.tr.Of("p1"); got != (State{Here: true, Office: Phone}) {
		t.Fatalf("phones only: %+v", got)
	}
	for _, daemon := range []string{"handlined-runner", "handlined-master", "handlined-runner-ask", "hl"} {
		_, h := r.open(s, `"client":"`+daemon+`","token":"mac"`)
		if got := r.tr.Of("p1"); got != (State{Here: true, Office: Phone}) {
			t.Errorf("a machine's %s on its token is no app open: %+v", daemon, got)
		}
		h()
	}
	_, hangMac := r.open(s, `"client":"electron","token":"mac"`)
	if got := r.tr.Of("p1"); got != (State{Here: true}) {
		t.Fatalf("a Mac beside the phones, no report: %+v", got)
	}
	hangMac()
	report(phone, `"w5"`)
	if got := r.tr.Of("p1"); got != (State{Here: true, Office: "w5"}) {
		t.Fatalf("a phone that reports: %+v", got)
	}
	hangPhone()
	if got := r.tr.Of("p1"); got != (State{Here: true, Office: Phone}) {
		t.Fatalf("the reporting phone gone: %+v", got)
	}
	hangPhone2()
	if got := r.tr.Of("p1"); got.Here {
		t.Fatalf("none left: %+v", got)
	}
}

// The owner's app on this machine's socket counts as the owner's connection; hl in a terminal and an agent do not, and neither may report.
func TestTheOwnersLocalAppCounts(t *testing.T) {
	r := newRig(t)
	owner := r.server("local", auth{})
	hl, hangHL := r.open(owner, `"client":"hl","key":"founder"`)
	defer hangHL()
	agent, hangAgent := r.open(r.server("local", auth{agent: "a7"}), `"client":"electron"`)
	defer hangAgent()
	stranger, hangStranger := r.open(owner, `"client":"electron"`)
	defer hangStranger()
	if got := r.tr.Of("p1"); got.Here {
		t.Fatalf("hl, an agent and a hello with no key: %+v", got)
	}
	for name, call := range map[string]func(string, string) map[string]any{"hl": hl, "agent": agent, "stranger": stranger} {
		if refusal(report(call, `"w5"`)) == "" {
			t.Errorf("%s may not report an office", name)
		}
	}
	app, hangApp := r.open(owner, `"client":"electron","key":"founder"`)
	if got := r.tr.Of("p1"); got != (State{Here: true}) {
		t.Fatalf("the owner's app: %+v", got)
	}
	report(app, `"w6"`)
	if got := r.tr.Of("p1"); got.Office != "w6" {
		t.Fatalf("the owner's app reports: %+v", got)
	}
	hangApp()
	if got := r.tr.Of("p1"); got.Here {
		t.Fatalf("the app closed: %+v", got)
	}
}

// A connection leaves nothing behind when it closes: one that proved a person only at a later hello, and one that never did.
func TestAClosedConnectionLeavesNothingWhicheverHelloProvedAPerson(t *testing.T) {
	r := newRig(t)
	s := r.server("local", auth{})
	left := func() int {
		r.tr.mu.Lock()
		defer r.tr.mu.Unlock()
		return len(r.tr.conns) + len(r.tr.hooked)
	}
	_, hangStranger := r.open(s, `"client":"electron"`)
	hangStranger()
	if n := left(); n != 0 {
		t.Errorf("a connection that proved no one leaves %d entries", n)
	}
	app, hangApp := r.open(s, `"client":"electron"`)
	if m := app("hello", `"protocol":1,"client":"electron","key":"founder"`); m["error"] != nil {
		t.Fatal(m)
	}
	if got := r.tr.Of("p1"); got != (State{Here: true}) {
		t.Fatalf("the second hello proves the owner: %+v", got)
	}
	hangApp()
	if got := r.tr.Of("p1"); got.Here || left() != 0 {
		t.Fatalf("the app closed: %+v, %d entries left", got, left())
	}
}
