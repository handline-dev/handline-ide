package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
)

func TestLoadGetServesAgentsProcessesAndTheRestInTwoParts(t *testing.T) {
	t.Parallel()
	view := procload.View{At: 1000, Machine: sysres.Machine{Cores: 4, Load1: 2},
		Total: procload.Use{CPU: 130, RSS: 3 << 20, Processes: 3},
		Agents: []procload.AgentUse{{Agent: "a", Use: procload.Use{CPU: 120, RSS: 2 << 20, Processes: 2}, Env: 1, Tree: 1,
			Top: []procload.Proc{{PID: 5, PPID: 1, Agent: "a", Via: procload.ViaEnv, Cmd: "node dev", CPU: 100, RSS: 1 << 20, At: 1000}}}},
		Other:     procload.AgentUse{Use: procload.Use{CPU: 10, RSS: 1 << 20, Processes: 1}, Top: []procload.Proc{{PID: 9, Cmd: "x", At: 1000}}},
		Processes: []procload.Proc{{PID: 5, Agent: "a", Via: procload.ViaEnv, Cmd: "node dev", At: 1000, Gone: true}, {PID: 9, Cmd: "x", At: 1000}},
	}
	e := &Env{Load: func() (procload.View, bool) { return view, true }}
	got, err := e.loadGet(nil, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	out := got.(map[string]any)
	agents := out["agents"].([]any)
	a := agents[0].(map[string]any)
	if len(agents) != 1 || a["agent"] != "a" || a["found_by_env"] != 1 || a["found_by_tree"] != 1 || a["cpu_pct"] != 120.0 {
		t.Fatalf("%v", agents)
	}
	procs := out["processes"].([]any)
	first, last := procs[0].(map[string]any), procs[1].(map[string]any)
	if first["running"] != false || first["found_by"] != "env" || last["agent"] != nil || last["found_by"] != nil {
		t.Fatalf("%v", procs)
	}
	if out["total"].(map[string]any)["processes"] != 3 || out["machine"].(map[string]any)["load_per_core"] != 0.5 {
		t.Fatalf("%v", out)
	}
	if h, o := out["handline"].(map[string]any), out["other"].(map[string]any); h["processes"] != 0 || len(h["top"].([]any)) != 0 || o["cpu_pct"] != 10.0 ||
		o["top"].([]any)[0].(map[string]any)["pid"] != 9 {
		t.Fatalf("parts: %v %v", h, o)
	}
	if _, has := out["series"]; has {
		t.Error("a series without minutes")
	}
	only, _ := e.loadGet(nil, map[string]any{"agent": "nobody"})
	if len(only.(map[string]any)["agents"].([]any)) != 0 || len(only.(map[string]any)["processes"].([]any)) != 0 {
		t.Errorf("agent filter: %v", only)
	}
}

func TestLoadGetIsNullBeforeTheFirstSampleAndRefusesABadWindow(t *testing.T) {
	t.Parallel()
	for _, e := range []*Env{{}, {Load: func() (procload.View, bool) { return procload.View{}, false }}} {
		if got, err := e.loadGet(nil, map[string]any{}); got != nil || err != nil {
			t.Errorf("%v %v", got, err)
		}
	}
	e := &Env{}
	for _, p := range []map[string]any{{"minutes": float64(-1)}, {"minutes": float64(10081)}, {"minutes": "5"}, {"agent": 5.0}} {
		if _, err := e.loadGet(nil, p); err == nil {
			t.Errorf("%v accepted", p)
		}
	}
}

// A temp's processes show in the row of the agent it was hired from, so each agent is listed once.
func TestLoadGetCountsATempUnderItsAgent(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	addAgent(t, e, "temp", "")
	bob, temp := teamtest.Key(t, e.Home, "bob"), teamtest.Key(t, e.Home, "temp")
	run(t, e, "UPDATE agents SET hired_from = ? WHERE 'a' || id = ?", bob, temp)
	e.Load = func() (procload.View, bool) {
		return procload.View{Agents: []procload.AgentUse{
			{Agent: temp, Use: procload.Use{CPU: 300, RSS: 1, Processes: 4}, Env: 4, Top: []procload.Proc{{PID: 7, Agent: temp, CPU: 300}}},
			{Agent: "a99", Use: procload.Use{CPU: 200, Processes: 1}},
			{Agent: bob, Use: procload.Use{CPU: 50, RSS: 2, Processes: 2}, Tree: 2, Top: []procload.Proc{{PID: 8, Agent: bob, CPU: 50}}},
		}, Processes: []procload.Proc{{PID: 7, Agent: temp, CPU: 300}, {PID: 8, Agent: bob, CPU: 50}}}, true
	}
	got, err := e.loadGet(nil, map[string]any{"agent": bob})
	if err != nil {
		t.Fatal(err)
	}
	out := got.(map[string]any)
	agents := out["agents"].([]any)
	if len(agents) != 1 {
		t.Fatalf("%v", agents)
	}
	a := agents[0].(map[string]any)
	if a["cpu_pct"] != 350.0 || a["rss_bytes"] != int64(3) || a["processes"] != 6 || a["found_by_env"] != 4 || a["found_by_tree"] != 2 ||
		len(a["top"].([]any)) != 2 || a["top"].([]any)[0].(map[string]any)["agent"] != bob {
		t.Fatalf("%v", a)
	}
	if procs := out["processes"].([]any); len(procs) != 2 || procs[0].(map[string]any)["agent"] != bob {
		t.Fatalf("%v", procs)
	}
	byTemp, _ := e.loadGet(nil, map[string]any{"agent": temp})
	if rows := byTemp.(map[string]any)["agents"].([]any); len(rows) != 1 || rows[0].(map[string]any)["agent"] != bob {
		t.Fatalf("asked by the temp: %v", rows)
	}
	all, _ := e.loadGet(nil, map[string]any{})
	if rows := all.(map[string]any)["agents"].([]any); len(rows) != 2 || rows[0].(map[string]any)["agent"] != bob {
		t.Fatalf("each agent once, heaviest first: %v", rows)
	}
}
