package rpc

import (
	"bufio"
	"net"
	"testing"
)

// A Session method asks the server's gate with the caller and its agent param before it runs: the gate's refusal is the answer, and the
// seat it names is the agent the method acts on. A method that is not one is not asked about.
func TestASessionMethodIsGatedOnItsAgent(t *testing.T) {
	cl, sv := net.Pipe()
	srv := NewServer(fakeAuth{agent: "a9"}, "abc1234", 7, "local", func(string, ...any) {})
	var asked [][2]string
	srv.SessionGate = func(caller, agent string) (string, error) {
		asked = append(asked, [2]string{caller, agent})
		if agent == "a2" {
			return "", Refused("not yours", "owner", "")
		}
		return agent + "-seat", nil
	}
	ran := 0
	var got []any
	ok := func(_ *Conn, p map[string]any) (any, error) {
		ran++
		got = append(got, p["agent"])
		return map[string]any{}, nil
	}
	srv.Register("test.session", Method{Role: "agent", Session: true, Handler: ok})
	srv.Register("test.other", Method{Role: "agent", Handler: ok})
	done := make(chan struct{})
	go func() { srv.Serve(NewLineTransport(sv), 0); sv.Close(); close(done) }()
	c := &client{cl, bufio.NewReader(cl)}
	c.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"hl","protocol":1}}`)
	if _, code := errOf(t, c.raw(t, `{"jsonrpc":"2.0","id":2,"method":"test.session","params":{"agent":"a2"}}`)); code != "refused" {
		t.Fatalf("another's agent: %s", code)
	}
	if reply := c.raw(t, `{"jsonrpc":"2.0","id":3,"method":"test.session","params":{"agent":"a3"}}`); reply["error"] != nil {
		t.Fatalf("its own: %v", reply)
	}
	c.raw(t, `{"jsonrpc":"2.0","id":4,"method":"test.other","params":{"agent":"a2"}}`)
	cl.Close()
	<-done
	if ran != 2 || len(asked) != 2 || asked[0] != [2]string{"a9", "a2"} || asked[1][1] != "a3" {
		t.Fatalf("ran %d, asked %v", ran, asked)
	}
	if len(got) != 2 || got[0] != "a3-seat" || got[1] != "a2" {
		t.Fatalf("the methods acted on %v", got)
	}
}
