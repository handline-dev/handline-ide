package reads

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// prAgent is an agent whose worktree is a git repo with the given origin ("" for none).
func prAgent(t *testing.T, e *Env, name, origin string) {
	t.Helper()
	addAgent(t, e, name, "")
	dir := t.TempDir()
	run := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	if origin != "" {
		run("remote", "add", "origin", origin)
	}
	if _, err := e.DB.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'idle', 1, ?)", teamtest.Key(t, e.Home, name), dir); err != nil {
		t.Fatal(err)
	}
}

func TestAgentGetNamesTheRepoOfItsWorktree(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	prAgent(t, e, "w", "git@github.com:o/r.git")
	got, err := e.agentGet(nil, map[string]any{"agent": teamtest.Key(t, e.Home, "w")})
	if err != nil {
		t.Fatal(err)
	}
	if wt := got.(map[string]any)["worktree"].(map[string]any); wt["repo"] != "o/r" {
		t.Fatalf("%v", wt)
	}
}

func TestAWorktreeRecordedAsRepoIdAndPathStillNamesItsRepo(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	prAgent(t, e, "w", "https://github.com/o/r.git")
	var path string
	e.DB.QueryRow("SELECT worktree FROM agent_state WHERE agent = 'w'").Scan(&path)
	e.DB.Exec("UPDATE agent_state SET worktree = ? WHERE agent = 'w'", "repo-1::"+path)
	got, err := e.agentGet(nil, map[string]any{"agent": teamtest.Key(t, e.Home, "w")})
	if err != nil {
		t.Fatal(err)
	}
	if wt := got.(map[string]any)["worktree"].(map[string]any); wt["repo"] != "o/r" {
		t.Fatalf("%v", wt)
	}
}

func TestAgentGetCarriesTheSettingsOfItsAgentFile(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "w", "")
	teamtest.Set(t, e.Home, "w", "model", "opus", "effort", "low", "repo", "handline")
	w := teamtest.Key(t, e.Home, "w")
	got, err := e.agentGet(nil, map[string]any{"agent": w})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := got.(map[string]any)["settings"].(map[string]string)
	if s["model"] != "opus" || s["effort"] != "low" || s["repo"] != "handline" {
		t.Fatalf("%v", s)
	}
	if _, has := s["session_account"]; has {
		t.Fatalf("a key outside the contract: %v", s)
	}
}

// An effort kept from before its model's list named it: the row says the one a session starts with, as the settings do. A client marks a
// change as waiting for the next start while the two differ.
func TestAnAgentsRowAndItsSettingsGiveOneEffort(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	dir, err := (team.Accounts{Home: e.Home}).Add("main", "")
	if err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "cache", "model-catalog", "x-cc.json")
	if err := os.MkdirAll(filepath.Dir(list), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(list, []byte(`{"fetchedAt":1,"catalog":{"config":{"models":[
	{"id":"claude-opus-4-6","section":"main","runtime":{"family":"opus","effort_levels":["low","medium","high","max"],"default_effort":"high"}}]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	addAgent(t, e, "w", "")
	teamtest.Set(t, e.Home, "w", "model", "claude-opus-4-6", "effort", "xhigh")
	w := teamtest.Key(t, e.Home, "w")
	if _, err := e.DB.Exec(`INSERT INTO agent_view(agent, view, updated) VALUES(?, '{"model":"claude-opus-4-6","effort":"xhigh"}', 1)
		ON CONFLICT(agent) DO UPDATE SET view = excluded.view`, w); err != nil {
		t.Fatal(err)
	}
	got, err := e.agentGet(nil, map[string]any{"agent": w})
	if err != nil {
		t.Fatal(err)
	}
	d := got.(map[string]any)
	if s := d["settings"].(map[string]string); d["effort"] != "medium" || s["effort"] != "medium" {
		t.Fatalf("row %v, settings %v, want medium", d["effort"], s["effort"])
	}
}
