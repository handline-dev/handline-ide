package team

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	_ "github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// toolsHome is a home with a claude account holding claude's model list and a codex account holding codex's.
func toolsHome(t *testing.T) string {
	t.Helper()
	home := newHome(t)
	a := Accounts{Home: home}
	write := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cdir, err := a.Add("main", "")
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(cdir, "cache", "model-catalog", "x-cc.json"), `{"fetchedAt":1,"catalog":{"config":{"models":[
	{"id":"claude-opus-5-5","section":"main","runtime":{"family":"opus","effort_levels":["low","medium","high","xhigh","max"],"default_effort":"medium"}},
	{"id":"claude-haiku-4-5-20251001","short_name":"Haiku","section":"overflow","runtime":{}}]}}}`)
	xdir, err := a.Add("cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(xdir, "models_cache.json"), `{"fetched_at":"2026-12-14T00:00:00Z","models":[
	{"slug":"gpt-6-luna","visibility":"list","priority":1,"default_reasoning_level":"high","supported_reasoning_levels":[{"effort":"low"},{"effort":"medium"},{"effort":"high"}]}]}`)
	return home
}

func TestAModelNamesItsToolFromEachToolsOwnList(t *testing.T) {
	models := ToolModels(toolsHome(t))
	for _, c := range []struct{ model, vendor, id string }{{"gpt-6-luna", "codex", "gpt-6-luna"}, {"opus", "claude", "claude-opus-5-5"},
		{"opus[1m]", "claude", "claude-opus-5-5"}, {"claude-haiku-4-5-20251001", "claude", "claude-haiku-4-5-20251001"},
		{"sonnet", "claude", "sonnet"}, {"claude-opus-4-1", "claude", "claude-opus-4-1"}} {
		if v, m, ok := ModelTool(models, "claude", c.model); !ok || v != c.vendor || m.ID != c.id {
			t.Errorf("%s: %s %s %v, want %s %s", c.model, v, m.ID, ok, c.vendor, c.id)
		}
	}
	if _, _, ok := ModelTool(models, "claude", "gpt-reserve"); ok {
		t.Error("a model no list offers named a tool")
	}
	// A tool whose list no account holds takes its CLI's own word, as before lists were read, but a claude id is Claude Code's.
	for model, want := range map[string]string{"gpt-5.5": "opencode", "claude-x": "claude"} {
		if v, _, ok := ModelTool(models, "opencode", model); !ok || v != want {
			t.Errorf("%s on a tool with no list: %s %v, want %s", model, v, ok, want)
		}
	}
	fallback := ToolModels(newHome(t))[DefaultVendor]
	if len(fallback) != len(ClaudeFamilies) || !fallback[0].Short || len(fallback[0].Efforts) != len(ValidEffort) {
		t.Fatalf("claude with no list held: %+v", fallback)
	}
}

func TestEffortIsKeptWhenTheModelTakesItElseTheToolsDefault(t *testing.T) {
	home := newHome(t)
	m := agent.Model{Efforts: []string{"low", "high"}, DefaultEffort: "high"}
	for _, c := range []struct {
		m          agent.Model
		effort, at string
	}{{m, "low", "low"}, {m, "max", "high"}, {agent.Model{}, "max", "max"},
		{agent.Model{Efforts: []string{"low", "medium"}, DefaultEffort: "low"}, "max", "medium"}} {
		if got := EffortFor(home, "codex", c.m, c.effort); got != c.at {
			t.Errorf("%v with %s: %s, want %s", c.m.Efforts, c.effort, got, c.at)
		}
	}
}

// An effort the model does not take is kept as it is, beside the one a session starts with.
func TestAnAgentsEffortIsTheOneItLaunchesWith(t *testing.T) {
	home := toolsHome(t)
	r := NewRoster(home)
	if _, err := r.Register("worker/lead", RegisterOpts{Vendor: strp("codex"), Model: strp("gpt-6-luna"), Effort: strp("high")}); err != nil {
		t.Fatal(err)
	}
	for kept, want := range map[string]string{"high": "high", "max": "medium"} {
		must(t, r.SetKeys("worker", []yamlcompat.Pair{{Key: "effort", Val: kept}}))
		form, err := r.SettingsOf(r.DB.(*sql.DB), "worker", "")
		if err != nil || form["effort_in_force"] != want || form["effort"] != kept {
			t.Errorf("kept %s: %s, want %s (%v)", kept, form["effort_in_force"], want, err)
		}
	}
}

func TestSettingAModelOfTheOtherToolMovesTheAgentToItInOneWrite(t *testing.T) {
	home := toolsHome(t)
	r := NewRoster(home)
	if _, err := r.Register("worker/lead", RegisterOpts{Effort: strp("max")}); err != nil {
		t.Fatal(err)
	}
	if why, err := r.SetField("worker", "model", "gpt-6-luna"); why != "" || err != nil {
		t.Fatalf("%q %v", why, err)
	}
	cfg, _ := NewRoster(home).Read("worker")
	if v, m, e := Parts(cfg); v != "codex" || m != "gpt-6-luna" || e != "medium" {
		t.Fatalf("on codex: %s %s %s", v, m, e)
	}
	if why, _ := r.SetField("worker", "model", "llama-9"); why != "model 'llama-9' is not one Claude Code or Codex offers" {
		t.Fatalf("a model of no tool: %q", why)
	}
	if cfg["account"] != "cx" {
		t.Fatalf("pinned to the tool's one account, as a new agent of it is: %v", cfg["account"])
	}
	if why, _ := r.SetField("worker", "effort", "max"); why != "gpt-6-luna takes effort low, medium, high" {
		t.Fatalf("an effort the model does not take: %q", why)
	}
	if why, err := r.SetField("worker", "model", "opus"); why != "" || err != nil {
		t.Fatalf("%q %v", why, err)
	}
	cfg, _ = NewRoster(home).Read("worker")
	if v, m, e := Parts(cfg); v != "claude" || m != "opus" || e != "medium" || cfg["account"] != nil {
		t.Fatalf("back on claude, its codex pin gone: %s %s %s %v", v, m, e, cfg["account"])
	}
}

func TestALoggedInCodexAccountWithNoModelListGetsOne(t *testing.T) {
	bin, err := filepath.Abs("testdata/codexbin")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := newHome(t)
	a := Accounts{Home: home}
	in, err := a.Add("cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.Add("cy", "codex")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if len(ToolModels(home)["codex"]) != 0 {
		t.Fatal("codex offered models before any list was held")
	}
	var failed []string
	FetchModelLists(home, LoggedInNames(home, nil), nil, func(f string, args ...any) { failed = append(failed, f) })
	if got := ToolModels(home)["codex"]; len(failed) != 0 || len(got) != 1 || got[0].ID != "gpt-6-luna" {
		t.Fatalf("codex models %+v, failures %q", got, failed)
	}
	if _, err := os.Stat(filepath.Join(out, "models_cache.json")); err == nil {
		t.Fatal("an account that is not logged in was fetched for")
	}
}

// A daemon's close waits for the loop, which reads the board, but not for the CLI's run.
func TestKeepingTheModelListsEndsAtStopWithACLIStillRunning(t *testing.T) {
	bin, err := filepath.Abs("testdata/slowcodexbin")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := newHome(t)
	dir, err := Accounts{Home: home}.Add("cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	login := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(login, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(login) }) // ends the CLI
	stop, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		KeepModelLists(home, func() []string { return []string{"cx"} }, stop, t.Logf)
	}()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the CLI was never run")
		}
	}
	close(stop)
	select {
	case <-ended:
	case <-time.After(10 * time.Second): // the CLI's own limit is 30 s
		t.Fatal("the loop waits on the CLI's run")
	}
}
