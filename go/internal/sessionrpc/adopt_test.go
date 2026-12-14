package sessionrpc

import (
	"bufio"
	"net"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// adoptRig is the rig with session.adopt served over procs: 4000 is ann's session, 4242 the caller (hl detach) in it, 4300 its child,
// 4400 someone else's. claude are the processes that run Claude Code.
func adoptRig(t *testing.T, claude ...int) (*rig, *sessiontoken.Tokens) {
	r := newRig(t)
	t.Setenv("HANDLINE_AGENT", "")
	procs := map[int]peer.Proc{4000: {PPid: 2, Start: "0.5"}, 4100: {PPid: 4000, Start: "0.7"}, 4242: {PPid: 4100, Start: "1.0"},
		4300: {PPid: 4242, Start: "2.0"}, 4400: {PPid: 1, Start: "3.0"}}
	tk := &sessiontoken.Tokens{Store: protected.New(r.e.Home),
		Lookup: func(pid int) (peer.Proc, bool) { p, ok := procs[pid]; return p, ok },
		Exe: func(pid int) string {
			if slices.Contains(claude, pid) {
				return "/bin/claude"
			}
			return "/bin/sh"
		}}
	if !tk.Record(r.ann, 4000) {
		t.Fatal("not recorded")
	}
	r.e.Jobs = tk
	return r, tk
}

// dialKeyed is dialFrom, its hello carrying key.
func (r *rig) dialKeyed(transport string, pid int, agent, key string) *conn {
	srv := rpc.NewServer(auth{agent}, "sha", 1, transport, func(string, ...any) {})
	srv.DB, srv.Names = r.e.DB, teamtest.DB(r.t, r.e.Home)
	Register(srv, r.e)
	cl, sv := net.Pipe()
	go func() { srv.Serve(rpc.NewLineTransport(sv), pid); sv.Close() }()
	r.t.Cleanup(func() { cl.Close() })
	c := &conn{c: cl, r: bufio.NewReader(cl), t: r.t}
	result(r.t, c.call("hello", map[string]any{"client": "t/1", "protocol": 1, "key": key}))
	return c
}

func TestAnAgentAdoptsItsOwnChildAsAJob(t *testing.T) {
	r, tk := adoptRig(t)
	res := result(t, r.dialFrom("local", 4242, r.ann).call("session.adopt", map[string]any{"pid": 4300}))
	if res["agent"] != r.ann || res["pid"] != float64(4300) {
		t.Fatalf("%v", res)
	}
	if kept, _ := tk.Store.Get(sessiontoken.JobsNS, r.ann); kept != "4300 2.0" {
		t.Fatalf("the job is kept as %q", kept)
	}
	if kept, _ := tk.Store.Get(sessiontoken.NS, r.ann); kept != "4000 0.5" {
		t.Fatalf("a job was kept as a session: %q", kept)
	}
}

func TestAdoptionIsRefusedToAStrangerARemoteCallerAndForAnotherProcess(t *testing.T) {
	r, tk := adoptRig(t)
	child := map[string]any{"pid": 4300}
	if g := refused(r.dialFrom("local", 4242, "").call("session.adopt", child)); g != "role" {
		t.Errorf("anonymous: gate %q", g)
	}
	if g := refused(r.dialKeyed("local", 4242, "", "key").call("session.adopt", child)); g != "role" {
		t.Errorf("the founder: gate %q", g)
	}
	if g := refused(r.dialFrom("network", 4242, r.ann).call("session.adopt", child)); g != "role" {
		t.Errorf("remote: gate %q", g)
	}
	c := r.dialFrom("local", 4242, r.ann)
	for _, pid := range []int{4400, 4242, 9999} { // someone else's process, the caller itself, no process
		if g := refused(c.call("session.adopt", map[string]any{"pid": pid})); g != "state" {
			t.Errorf("pid %d: gate %q", pid, g)
		}
	}
	for _, pid := range []any{1, 0, -5, "4300", 4300.5} {
		if f := badField(c.call("session.adopt", map[string]any{"pid": pid})); f != "pid" {
			t.Errorf("pid %v: field %q", pid, f)
		}
	}
	if _, kept := tk.Store.Get(sessiontoken.JobsNS, r.ann); kept {
		t.Fatal("a refused adoption was recorded")
	}
}

// The caller's pid must still be the agent's process, and a Claude Code inside another inside the session is not the agent.
func TestAdoptionIsRefusedToAReusedCallerPidAndANestedClaude(t *testing.T) {
	r, _ := adoptRig(t, 4000, 4100)
	child := map[string]any{"pid": 4300}
	if g := refused(r.dialFrom("local", 4242, r.ann).call("session.adopt", child)); g != "role" {
		t.Errorf("nested: gate %q", g)
	}
	r, tk := adoptRig(t)
	if g := refused(r.dialFrom("local", 4400, r.ann).call("session.adopt", child)); g != "role" {
		t.Errorf("a pid that is no longer the agent's: gate %q", g)
	}
	if _, kept := tk.Store.Get(sessiontoken.JobsNS, r.ann); kept {
		t.Fatal("a refused adoption was recorded")
	}
}
