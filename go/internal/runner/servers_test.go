package runner

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
)

// A heartbeat carries each session's agent's servers as the runner's tracker read them: a server its Bash started under its pane, not
// one of another agent's session here, and not one of a process another home's daemon owns under the same agent name.
func TestAHeartbeatCarriesItsAgentsServers(t *testing.T) {
	home := t.TempDir()
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	r.Close() // its own sampling stops: the fake tracker below is the only one
	r.sessions = map[string]session{"bob": {Handle: "%1", Pid: 5}, "carl": {Handle: "%2", Pid: 20}}
	rows := []procload.Raw{
		{PID: 5, PPID: 1, Start: 1, Cmd: "zsh"},
		{PID: 6, PPID: 5, Start: 1, Cmd: "claude"},
		{PID: 7, PPID: 6, Start: 2, Cmd: "zsh -c npm run dev"},
		{PID: 8, PPID: 7, Start: 2, Cmd: "node vite"},
		{PID: 9, PPID: 1, Start: 3, Cmd: "node other.js"},
		{PID: 20, PPID: 1, Start: 1, Cmd: "zsh"},
	}
	env := map[int]procload.ProcEnv{8: {Agent: "bob", Home: home}, 9: {Agent: "bob", Home: t.TempDir()}}
	r.procs = &procload.Tracker{Home: home, Panes: r.panes,
		PageProbe: func(procload.Server) bool { return true },
		Table:     func() ([]procload.Raw, error) { return rows, nil },
		EnvOf:     func(pid int) (procload.ProcEnv, bool) { e, ok := env[pid]; return e, ok },
		Machine:   func() (sysres.Machine, error) { return sysres.Machine{}, nil },
		Disk:      func(string) (int64, int64, error) { return 0, 0, nil },
		Listen: func() ([]procload.Listener, error) {
			return []procload.Listener{{PID: 8, Addr: "127.0.0.1", Port: 5173}, {PID: 9, Addr: "127.0.0.1", Port: 3001}}, nil
		}}
	if err := r.procs.Sample(1000); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r.Beat())
	var b Beat
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	got := map[string][]procload.Server{}
	for _, s := range b.Sessions {
		got[s.Agent] = s.Servers
	}
	want := procload.Server{PID: 8, Port: 5173, Addr: "127.0.0.1", Command: "node vite", Since: 2, Page: true}
	if len(got["bob"]) != 1 || got["bob"][0] != want {
		t.Fatalf("bob: %+v", got["bob"])
	}
	if len(got["carl"]) != 0 {
		t.Fatalf("carl: %+v", got["carl"])
	}
}

// runner.port.open opens only a port one of this home's agents listens on: another home's process under the same agent name is refused
// as no agent's server, after the sockets are read again.
func TestPortOpenRefusesAPortNoAgentServes(t *testing.T) {
	home := t.TempDir()
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	r.sessions = map[string]session{"bob": {Handle: "%1", Pid: 5}}
	rows := []procload.Raw{{PID: 5, PPID: 1, Start: 1, Cmd: "zsh"}, {PID: 9, PPID: 1, Start: 3, Cmd: "node other.js"}}
	r.procs = &procload.Tracker{Home: home, Panes: r.panes,
		Table:   func() ([]procload.Raw, error) { return rows, nil },
		EnvOf:   func(int) (procload.ProcEnv, bool) { return procload.ProcEnv{Agent: "bob", Home: t.TempDir()}, true },
		Machine: func() (sysres.Machine, error) { return sysres.Machine{}, nil },
		Disk:    func(string) (int64, int64, error) { return 0, 0, nil },
		Listen: func() ([]procload.Listener, error) {
			return []procload.Listener{{PID: 9, Addr: "127.0.0.1", Port: 3001}}, nil
		}}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for now := int64(1000); ; now += 20 {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
				_ = r.procs.Sample(now)
			}
		}
	}()
	_, err = r.portOpen(map[string]any{"id": "x", "port": json.Number("3001"), "machine": "Studio"}, r.dialDoor)
	var e *rpc.Error
	if !errors.As(err, &e) || e.Code != "not_found" || !strings.Contains(e.Message, "port 3001 on Studio") {
		t.Fatalf("another home's port: %v", err)
	}
	if _, err := r.portOpen(map[string]any{"port": json.Number("3001")}, r.dialDoor); err == nil {
		t.Fatal("no id was taken")
	}
	if _, err := r.portOpen(map[string]any{"id": "x", "port": json.Number("3001")}, r.dialDoor); err == nil ||
		!strings.Contains(err.Error(), "machine is the runner's own name") {
		t.Fatalf("a call naming no machine was served: %v", err)
	}
}

// runner.server.stop ends the agent's own listed server on a port and says so; a port it lists none on, or another agent's, is not_found.
func TestServerStopEndsOnlyTheAgentsServer(t *testing.T) {
	home := t.TempDir()
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	r.sessions = map[string]session{"bob": {Handle: "%1", Pid: 5}}
	rows := []procload.Raw{
		{PID: 5, PPID: 1, Start: 1, Cmd: "zsh"},
		{PID: 6, PPID: 5, Start: 1, Cmd: "claude"},
		{PID: 7, PPID: 6, Start: 2, Cmd: "zsh -c npm run dev"},
		{PID: 8, PPID: 7, Start: 2, Cmd: "node vite"},
	}
	var killed []int
	r.procs = &procload.Tracker{Home: home, Panes: r.panes, Kill: func(pid int) error { killed = append(killed, pid); return nil },
		PageProbe: func(procload.Server) bool { return true },
		Table:     func() ([]procload.Raw, error) { return rows, nil },
		EnvOf:     func(pid int) (procload.ProcEnv, bool) { return procload.ProcEnv{Agent: "bob", Home: home}, pid == 8 },
		Machine:   func() (sysres.Machine, error) { return sysres.Machine{}, nil },
		Disk:      func(string) (int64, int64, error) { return 0, 0, nil },
		Listen:    func() ([]procload.Listener, error) { return []procload.Listener{{PID: 8, Addr: "127.0.0.1", Port: 5173}}, nil }}
	if err := r.procs.Sample(1000); err != nil {
		t.Fatal(err)
	}
	if got, err := r.serve("runner.server.stop", map[string]any{"agent": "bob", "port": json.Number("5173")}); err != nil || len(killed) != 1 || killed[0] != 8 {
		t.Fatalf("got %v, %v; killed %v", got, err, killed)
	}
	for _, p := range []map[string]any{{"agent": "carl", "port": json.Number("5173")}, {"agent": "bob", "port": json.Number("80")}} {
		if _, err := r.serve("runner.server.stop", p); err == nil || !strings.Contains(err.Error(), "lists no server") {
			t.Fatalf("%v: %v", p, err)
		}
	}
}
