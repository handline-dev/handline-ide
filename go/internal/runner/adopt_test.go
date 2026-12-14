package runner

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/authority"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// An agent's hl detach on a runner has its job adopted by the runner, in the runner's own home, with no master linked to forward it to;
// the runner's authority then knows the job, and what it starts, as the agent's once the caller has exited.
func TestAnAgentsJobOnARunnerIsAdoptedInTheRunnersHome(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "") // the protected store is written by no agent's process
	home := t.TempDir()
	procs := map[int]peer.Proc{4000: {PPid: 1, Start: "0.5"}, 4242: {PPid: 4000, Start: "1.0"}, 4300: {PPid: 4242, Start: "2.0"}}
	lookup := func(pid int) (peer.Proc, bool) { p, ok := procs[pid]; return p, ok }
	jobs := &sessiontoken.Tokens{Store: protected.New(home), Lookup: lookup, Exe: func(int) string { return "/bin/sh" }}
	auth := &authority.Store{Root: authority.Root(home), Lookup: lookup}
	if !jobs.Record("bob", 4000) {
		t.Fatal("not recorded")
	}
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Jobs: jobs, Auth: auth})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cl, sv := net.Pipe()
	defer cl.Close()
	go func() { r.Local().Serve(rpc.NewLineTransport(sv), 4242); sv.Close() }()
	rd := bufio.NewReader(cl)
	call := func(id int, method string, params map[string]any) map[string]any {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err := cl.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := cl.Write(append(b, '\n')); err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		line, err := rd.ReadBytes('\n')
		if err != nil {
			t.Fatalf("%s: no reply: %v", method, err)
		}
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatalf("%s: %s: %v", method, line, err)
		}
		return m
	}
	if m := call(1, "hello", map[string]any{"client": "hl/1", "protocol": 1}); m["error"] != nil {
		t.Fatalf("hello: %v", m)
	}
	if m := call(2, "session.adopt", map[string]any{"pid": 4300}); m["error"] != nil || m["result"].(map[string]any)["agent"] != "bob" {
		t.Fatalf("adopt: %v", m)
	}
	if kept, _ := protected.New(home).Get(sessiontoken.JobsNS, "bob"); kept != "4300 2.0" {
		t.Fatalf("the job is kept in the runner's home as %q", kept)
	}
	procs[4300], procs[4301] = peer.Proc{PPid: 1, Start: "2.0"}, peer.Proc{PPid: 4300, Start: "3.0"} // the caller exited
	if got := auth.AgentOf(4301); got != "bob" {
		t.Fatalf("the job's child is %q to the runner", got)
	}
}
