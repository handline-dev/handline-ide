package sessionrpc

import (
	"bufio"
	"errors"
	"net"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// A member hires only on a machine of their own and once they added an account of their own; the owner hires anywhere. The agent a
// member hires is theirs.
func TestAMemberHiresOnTheirOwnMachineWithTheirOwnAccount(t *testing.T) {
	r, _, _ := createRig(t)
	annIn(t, r)
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"INSERT INTO nodes(id, joined_at, working, person) VALUES('kims', 1, 1, 2)"} {
		if _, err := r.e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2", Info: map[string]any{"kind": "device", "key": "p2", "device": "d2"}}}
	owner := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "person", Key: "p1", Info: map[string]any{"kind": "person", "key": "p1"}}}
	gate := func(err error) string {
		var e *rpc.Error
		if errors.As(err, &e) {
			g, _ := e.Data["gate"].(string)
			return g
		}
		return ""
	}
	if err := r.e.hireRefusal(owner, "kims"); err != nil {
		t.Fatalf("the owner: %v", err)
	}
	if err := r.e.hireRefusal(kim, ""); gate(err) != "role" {
		t.Fatalf("Kim on the master's machine: %v", err)
	}
	if err := r.e.hireRefusal(kim, "kims"); gate(err) != "state" {
		t.Fatalf("Kim with no account: %v", err)
	}
	if _, err := r.e.DB.Exec("INSERT INTO accounts(name, owner, created_at, folder) VALUES('kims', 'p2', 0, 'f2')"); err != nil {
		t.Fatal(err)
	}
	if err := r.e.hireRefusal(kim, "kims"); err != nil {
		t.Fatalf("Kim on her machine with her account: %v", err)
	}
	if _, err := r.e.create(kim, map[string]any{"workspace": "ann", "name": "k1", "request_id": rid("k1")}); gate(err) != "role" {
		t.Fatalf("Kim hires into a workspace on the master's machine: %v", err)
	}
	if _, err := r.e.DB.Exec("UPDATE workspaces SET machine = 'kims' WHERE name = 'ann'"); err != nil {
		t.Fatal(err)
	}
	kims := r.dialMember("p2")
	if got := result(t, kims.call("agent.create", map[string]any{"workspace": "ann", "name": "k1", "request_id": rid("k1")})); got["accepted"] != true {
		t.Fatalf("Kim hires into a workspace on her machine: %v", got)
	}
	var who string
	if err := r.e.DB.QueryRow("SELECT owner FROM agents WHERE name = 'k1'").Scan(&who); err != nil || who != "p2" {
		t.Fatalf("Kim's agent is kept for %q: %v", who, err)
	}
}

// memberNet pairs the token "t" as a device of person.
type memberNet struct{ person string }

func (memberNet) Know(token string) (bool, error) { return token == "t", nil }
func (n memberNet) Login(token, _ string, _ func()) (string, string, string, func(), bool, error) {
	return "d1", "laptop", n.person, func() {}, token == "t", nil
}
func (memberNet) Live(string) bool  { return true }
func (memberNet) Owner(string) bool { return false }

// dialMember is a connection from a paired device of person, gated on its agents' sessions as the daemon gates it.
func (r *rig) dialMember(person string) *conn {
	srv := rpc.NewServer(auth{}, "sha", 1, "local", func(string, ...any) {})
	srv.DB, srv.Names, srv.Net = r.e.DB, teamtest.DB(r.t, r.e.Home), memberNet{person}
	srv.SessionGate = func(caller, agent string) (string, error) { return requestref.SessionSeat(r.e.DB, caller, agent) }
	Register(srv, r.e)
	RegisterTyping(srv, r.e)
	cl, sv := net.Pipe()
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
	r.t.Cleanup(func() { cl.Close() })
	c := &conn{c: cl, r: bufio.NewReader(cl), t: r.t}
	result(r.t, c.call("hello", map[string]any{"client": "t/1", "protocol": 1, "token": "t"}))
	return c
}
