package runner

import (
	"encoding/json"
	"testing"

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
		Table:   func() ([]procload.Raw, error) { return rows, nil },
		EnvOf:   func(pid int) (procload.ProcEnv, bool) { e, ok := env[pid]; return e, ok },
		Machine: func() (sysres.Machine, error) { return sysres.Machine{}, nil },
		Disk:    func(string) (int64, int64, error) { return 0, 0, nil },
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
	want := procload.Server{PID: 8, Port: 5173, Addr: "127.0.0.1", Command: "node vite", Since: 2}
	if len(got["bob"]) != 1 || got["bob"][0] != want {
		t.Fatalf("bob: %+v", got["bob"])
	}
	if len(got["carl"]) != 0 {
		t.Fatalf("carl: %+v", got["carl"])
	}
}
