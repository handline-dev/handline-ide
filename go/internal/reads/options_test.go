package reads

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// agent.options names, for each workspace, the plain name agent.create gives an agent made there with none typed.
func TestAgentOptionsSaysEachWorkspacesDefaultName(t *testing.T) {
	e := testEnv(t)
	for _, q := range []storetest.Stmt{
		storetest.Q("INSERT INTO workspaces(name, folder, created_at) VALUES('shop', '/x', 0)"),
		storetest.Q("INSERT INTO workspaces(name, folder, created_at) VALUES('blog', '/y', 0)"),
		storetest.Q("INSERT INTO agents(workspace, name, owner, created_at) VALUES(1, ?, 'p1', 0)", names.Plain[0])} {
		if _, err := e.DB.Exec(string(q.Text), q.Args...); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.agentOptions(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := got.(map[string]any)["default_names"].(map[string]any)
	if d["w1"] != names.Plain[1] || d["w2"] != names.Plain[0] || len(d) != 2 {
		t.Fatalf("%v", d)
	}
}

// agent.options gives each family the version its newest call ran, and leaves out a family never run.
func TestAgentOptionsGivesModelVersions(t *testing.T) {
	e := testEnv(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO p_7031.token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking) VALUES('a', 's', 'r1', 1, 'claude-opus-5-1', '', 0, 0, 0, 0, 0)",
		"INSERT INTO p_7031.token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking) VALUES('a', 's', 'r2', 2, 'claude-opus-5-5', '', 0, 0, 0, 0, 0)",
		"INSERT INTO p_7031.token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking) VALUES('a', 's', 'r3', 3, 'claude-haiku-4-5-20251001', '', 0, 0, 0, 0, 0)",
	} {
		if _, err := e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.agentOptions(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	v := got.(map[string]any)["model_versions"].(map[string]any)
	if v["opus"] != "5.5" || v["haiku"] != "4.5" || len(v) != 2 {
		t.Fatalf("%v", v)
	}
}

// agent.options lists each tool's models (claude's families when no account holds claude's own list), and with an agent the tools it may
// move to.
func TestAgentOptionsGivesEachToolsModelsAndTheAgentsTools(t *testing.T) {
	e := testEnv(t)
	teamtest.Seed(t, e.Home, "shop/ann")
	e.Tools = func(agent string) []string { return []string{"claude", "codex"} }
	got, err := e.agentOptions(nil, map[string]any{"agent": paths.ListAgents(e.Home)[0]})
	if err != nil {
		t.Fatal(err)
	}
	o := got.(map[string]any)
	models := o["tool_models"].([]any)
	first := models[0].(map[string]any)
	if len(models) != len(team.ClaudeFamilies) || first["tool"] != "claude" || first["tool_title"] != "Claude Code" || first["id"] != "fable" || first["short"] != true {
		t.Fatalf("tool_models %v", models)
	}
	if tools := o["tools"].([]any); len(tools) != 2 || tools[1] != "codex" {
		t.Fatalf("tools %v", tools)
	}
	if mm := o["move_models"].([]any); len(mm) != 0 {
		t.Fatalf("a model of a tool that lists none: %v", mm)
	}
	teamtest.Set(t, e.Home, "shop/ann", "vendor", "codex", "model", "gpt-5", "effort", "high")
	got, _ = e.agentOptions(nil, map[string]any{"agent": paths.ListAgents(e.Home)[0]})
	if mm := got.(map[string]any)["move_models"].([]any); len(mm) != 1 || fmt.Sprint(mm[0]) != "map[effort:high model:fable tool:claude]" {
		t.Fatalf("the model a move to Claude Code starts on: %v", mm)
	}
	if got, _ := e.agentOptions(nil, nil); got.(map[string]any)["tools"] != nil {
		t.Fatal("tools with no agent named")
	}
}
