package sessionrpc

import (
	"bufio"
	"errors"
	"net"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

// dialAs is a connection of process pid on transport.
func (r *rig) dialAs(transport string, pid int) *conn { return r.dialFrom(transport, pid, "") }

// dialFrom is dialAs from inside agent's session ("" for none).
func (r *rig) dialFrom(transport string, pid int, agent string) *conn {
	srv := rpc.NewServer(auth{agent}, "sha", 1, transport, func(string, ...any) {})
	srv.DB, srv.Names = r.e.DB, teamtest.DB(r.t, r.e.Home)
	Register(srv, r.e)
	cl, sv := net.Pipe()
	go func() { srv.Serve(rpc.NewLineTransport(sv), pid); sv.Close() }()
	r.t.Cleanup(func() { cl.Close() })
	c := &conn{c: cl, r: bufio.NewReader(cl), t: r.t}
	result(r.t, c.call("hello", map[string]any{"client": "t/1", "protocol": 1}))
	return c
}

// dialOwner is a connection of process pid on the local socket that said hello with the founder key.
func (r *rig) dialOwner(pid int) *conn {
	c := r.dialAs("local", pid)
	result(r.t, c.call("hello", map[string]any{"client": "t/1", "protocol": 1, "key": "key"}))
	return c
}

func TestALaunchIsPreparedForAProcessOnTheLocalSocketWithItsOwnPid(t *testing.T) {
	r := newRig(t)
	r.e.InOwnPane = func(agent, handle string, pid int) bool { return agent == r.ann && handle == "%3" && pid == 4242 }
	var got LaunchRequest
	r.e.Launch = func(req LaunchRequest) (LaunchResult, error) {
		got = req
		return LaunchResult{Argv: []string{"/bin/claude"}, Env: []string{"A=b"}, Warnings: []string{"careful"}}, nil
	}
	params := map[string]any{"agent": "ann", "extra": []any{"--resume", "s1"}, "force": true, "account": "main", "cwd": "/w",
		"env": map[string]any{"PATH": "/bin"}, "binary": "/bin/claude", "handle": "%3", "pid": 1}
	res := result(t, r.dialAs("local", 4242).call("session.launch_prepare", params))
	if got.Agent != r.ann || got.PID != 4242 || !got.Force || got.Cwd != "/w" || got.Env["PATH"] != "/bin" || len(got.Extra) != 2 || got.Handle != "%3" {
		t.Fatalf("request %+v", got)
	}
	if argv, _ := res["argv"].([]any); len(argv) != 1 || argv[0] != "/bin/claude" || res["warnings"].([]any)[0] != "careful" {
		t.Fatalf("result %v", res)
	}
}

func TestALaunchIsNotPreparedOffTheLocalSocketForAStrangerOrWithBadInput(t *testing.T) {
	r := newRig(t)
	r.e.Launch = func(LaunchRequest) (LaunchResult, error) { t.Error("prepared"); return LaunchResult{}, nil }
	ok := map[string]any{"agent": "ann", "cwd": "/w"}
	if g := refused(r.dialAs("network", 4242).call("session.launch_prepare", ok)); g != "role" {
		t.Errorf("network: gate %q", g)
	}
	if g := refused(r.dialFrom("local", 4242, teamtest.Key(t, r.e.Home, "ann")).call("session.launch_prepare", ok)); g != "role" {
		t.Errorf("from an agent's session: gate %q", g)
	}
	c := r.dialOwner(4242)
	if c.call("session.launch_prepare", map[string]any{"agent": "nobody", "cwd": "/w"})["error"] == nil {
		t.Error("an agent off the roster is served")
	}
	if f := badField(c.call("session.launch_prepare", map[string]any{"agent": "ann", "cwd": "w"})); f != "cwd" {
		t.Errorf("relative cwd: field %q", f)
	}
	if f := badField(c.call("session.launch_prepare", map[string]any{"agent": "ann", "cwd": "/w", "extra": "x"})); f != "extra" {
		t.Errorf("extra: field %q", f)
	}
}

// Without the founder key, a launch is prepared only for a process in the pane the daemon opened for the agent it names: here ann's is
// %3, whose tree holds process 4242, and bob's is %4.
func TestALaunchWithoutTheFounderKeyIsPreparedOnlyInThePaneOpenedForTheAgent(t *testing.T) {
	r := newRig(t)
	prepared := 0
	r.e.Launch = func(LaunchRequest) (LaunchResult, error) {
		prepared++
		return LaunchResult{Argv: []string{"/bin/claude"}, Env: []string{"SECRET=s"}}, nil
	}
	r.e.InOwnPane = func(agent, handle string, pid int) bool { return agent == r.ann && handle == "%3" && pid == 4242 }
	for why, c := range map[string]struct {
		pid    int
		handle any
	}{
		"no pane named":                  {4242, nil},
		"an empty pane":                  {4242, ""},
		"another agent's pane":           {4242, "%4"},
		"a process outside the pane":     {5151, "%3"},
		"a pane the daemon did not open": {4242, "%9"},
	} {
		params := map[string]any{"agent": "ann", "cwd": "/w"}
		if c.handle != nil {
			params["handle"] = c.handle
		}
		m := r.dialAs("local", c.pid).call("session.launch_prepare", params)
		if refused(m) != "role" || m["result"] != nil || prepared != 0 {
			t.Errorf("%s: %v, prepared %d", why, m, prepared)
		}
	}
	if res := result(t, r.dialAs("local", 4242).call("session.launch_prepare", map[string]any{"agent": "ann", "cwd": "/w", "handle": "%3"})); prepared != 1 || res["argv"] == nil {
		t.Fatalf("the pane's own launch: %v, prepared %d", res, prepared)
	}
	// The owner at a terminal launches by hand, in a pane of no agent's too.
	if res := result(t, r.dialOwner(5151).call("session.launch_prepare", map[string]any{"agent": "ann", "cwd": "/w"})); prepared != 2 || res["argv"] == nil {
		t.Fatalf("the owner's launch: %v, prepared %d", res, prepared)
	}
	r.e.InOwnPane = nil // no pane is known: only the owner is served
	if m := r.dialAs("local", 4242).call("session.launch_prepare", map[string]any{"agent": "ann", "cwd": "/w", "handle": "%3"}); refused(m) != "role" || prepared != 2 {
		t.Errorf("with no pane known: %v, prepared %d", m, prepared)
	}
}

func TestARefusedLaunchKeepsItsWords(t *testing.T) {
	r := newRig(t)
	r.e.InOwnPane = func(string, string, int) bool { return true }
	r.e.Launch = func(LaunchRequest) (LaunchResult, error) {
		return LaunchResult{}, &LaunchRefusal{Msg: "account 'a' is not logged in."}
	}
	m := r.dialAs("local", 4242).call("session.launch_prepare", map[string]any{"agent": "ann", "cwd": "/w"})
	if msg, _ := m["error"].(map[string]any)["message"].(string); msg != "account 'a' is not logged in." || refused(m) != "state" {
		t.Fatalf("%v", m)
	}
	r.e.Launch = func(LaunchRequest) (LaunchResult, error) { return LaunchResult{}, errors.New("boom") }
	if m := r.dialAs("local", 4242).call("session.launch_prepare", map[string]any{"agent": "ann", "cwd": "/w"}); m["error"] == nil || refused(m) != "" {
		t.Fatalf("%v", m)
	}
}
