package rpc

import (
	"bufio"
	"errors"
	"net"
	"testing"
)

func deviceOf(person, role string) Caller {
	return Caller{Kind: "device", Key: person, Person: person, Role: role, Info: map[string]any{"kind": "device", "key": person, "device": "d1", "name": "phone"}}
}

// A method of the contract that lists its callers is refused to every other role before its handler runs: an agent-only one to a
// member's device, an owner's device and the owner at the terminal, though each is above the method's role. The agent itself, and its
// call forwarded from a runner (AgentCaller), go through.
func TestAMethodsCallersAreTheOnlyRolesThatReachItsHandler(t *testing.T) {
	srv := NewServer(fakeAuth{key: "k"}, "abc1234", 7, "local", func(string, ...any) {})
	ran := 0
	handler := func(*Conn, map[string]any) (any, error) { ran++; return map[string]any{}, nil }
	for _, name := range []string{"screen.control", "land.check"} {
		if sp, _ := Spec(name); len(sp.Callers) != 1 || sp.Callers[0] != "agent" {
			t.Fatalf("%s is no longer agent-only in the contract: %v", name, sp.Callers)
		}
		srv.Register(name, Method{Read: true, Handler: handler})
	}
	srv.Register("t.people", Method{Role: "agent", Callers: []string{"member", "owner"}, Handler: handler})
	srv.Register("t.anyone", Method{Role: "agent", Handler: handler})
	owner := Caller{Kind: "person", Key: "p1", Role: "owner", Info: map[string]any{"kind": "person", "key": "p1", "name": "founder"}}
	for _, c := range []struct {
		about  string
		caller Caller
		method string
		ok     bool
	}{
		{"a member's device", deviceOf("p2", "member"), "screen.control", false},
		{"an owner's device", deviceOf("p1", "owner"), "screen.control", false},
		{"the owner at the terminal", owner, "screen.control", false},
		{"a member's device", deviceOf("p2", "member"), "land.check", false},
		{"the agent", srv.AgentCaller("bob"), "screen.control", true},
		{"the agent", srv.AgentCaller("bob"), "land.check", true},
		{"an agent", srv.AgentCaller("bob"), "t.people", false},
		{"a member's device", deviceOf("p2", "member"), "t.people", true},
		{"the owner", owner, "t.people", true},
		{"a member's device", deviceOf("p2", "member"), "t.anyone", true},
		{"an agent", srv.AgentCaller("bob"), "t.anyone", true},
	} {
		before := ran
		_, err := srv.Dispatch(c.caller, "t", "", c.method, map[string]any{"agent": "alice"})
		if c.ok {
			if err != nil || ran != before+1 {
				t.Errorf("%s calls %s: %v, ran %d times", c.about, c.method, err, ran-before)
			}
			continue
		}
		var e *Error
		if !errors.As(err, &e) || e.Code != "refused" || e.Data["gate"] != "role" || ran != before {
			t.Errorf("%s calls %s: %v, ran %d times; want it refused at gate role, unrun", c.about, c.method, err, ran-before)
		}
	}
}

// hello tells each caller what it may call, so an app asks for nothing it would be refused.
func TestHelloSaysAMethodIsNotAllowedToACallerItDoesNotList(t *testing.T) {
	for _, c := range []struct {
		auth fakeAuth
		want bool
	}{{fakeAuth{key: "k"}, false}, {fakeAuth{agent: "bob"}, true}} {
		srv := NewServer(c.auth, "abc1234", 7, "local", func(string, ...any) {})
		srv.Register("screen.control", Method{Read: true, Handler: func(*Conn, map[string]any) (any, error) { return map[string]any{}, nil }})
		cl, sv := net.Pipe()
		done := make(chan struct{})
		go func() { srv.Serve(NewLineTransport(sv), 0); sv.Close(); close(done) }()
		conn := &client{cl, bufio.NewReader(cl)}
		r := conn.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"k"}}`)["result"].(map[string]any)
		for _, m := range r["methods"].([]any) {
			if m := m.(map[string]any); m["name"] == "screen.control" && m["allowed"] != c.want {
				t.Errorf("role %v: screen.control allowed %v, want %v", r["role"], m["allowed"], c.want)
			}
		}
		_, refused := conn.raw(t, `{"jsonrpc":"2.0","id":2,"method":"screen.control","params":{}}`)["error"]
		if refused == c.want {
			t.Errorf("role %v: screen.control refused %v", r["role"], refused)
		}
		cl.Close()
		<-done
	}
}
