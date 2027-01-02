package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// unforced is prepare's force left off.
const unforced = false

// toolVendors is pinVendors whose agent runs vendor.
type toolVendors struct {
	pinVendors
	vendor string
}

func (v toolVendors) AgentVendor(string) string { return v.vendor }

// A tool is one the agent may move to when an account of it is one it may run on, whatever its own tool: logged in, named by its
// workspace's accounts rule, not paused. Its own tool comes first.
func TestUsableToolsAreTheToolsWithAnAccountTheAgentMayRunOn(t *testing.T) {
	r, keys, set := keptRig(t)
	shop := keys["shop"]
	of := map[string]string{"a": "claude", "b": "codex", "c": "codex", "main": "claude"}
	r.l.Ports.Vendors = toolVendors{pinVendors{of: of}, "codex"}
	if got := r.l.UsableTools(shop); !slices.Equal(got, []string{"codex", "claude"}) {
		t.Fatalf("both tools, its own first: %v", got)
	}
	set("shop", team.RuleAccounts, []string{"a", "main"})
	if got := r.l.UsableTools(shop); !slices.Equal(got, []string{"claude"}) {
		t.Fatalf("the rule leaves out every codex account: %v", got)
	}
	set("shop", team.RuleAccounts, []string{"a", "b"})
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, by: map[string]AccountStatus{"b": {Exists: true, Paused: true}}}
	if got := r.l.UsableTools(shop); !slices.Equal(got, []string{"claude"}) {
		t.Fatalf("a paused account offers no tool: %v", got)
	}
	r.l.Ports.Accounts = fakeAccounts{false}
	if got := r.l.UsableTools(shop); len(got) != 0 {
		t.Fatalf("no account logged in: %v", got)
	}
}

// After a tool change the account the last session ran on is another tool's: it is left out, so the session is not resumed there and the
// launch places the agent on an account of its new tool.
func TestAToolChangeLeavesTheOldToolsAccountOut(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop := keys["shop"]
	r.l.Ports.Vendors = toolVendors{pinVendors{of: map[string]string{"a": "claude", "b": "codex", "c": "claude", "main": "claude"}}, "codex"}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	if from, to := r.l.ToolMoved(shop); from != "claude" || to != "codex" {
		t.Fatalf("moved: %q %q", from, to)
	}
	if got := r.l.ChooseAccount(shop, resumed, ""); got != "b" {
		t.Fatalf("the resume is not followed to the claude account: %q", got)
	}
	for _, acct := range []string{"b", "gone"} {
		r.l.Ports.CurrentAccount = func(db.Q, string) string { return acct }
		if from, to := r.l.ToolMoved(shop); from != "" || to != "" {
			t.Fatalf("on %s, its own tool's or one since removed: %q %q", acct, from, to)
		}
	}
}

// The tool is a launch part: a changed tool is a changed setting, named as the person reads it.
func TestTheToolIsALaunchPart(t *testing.T) {
	r := newLaunchRig(t)
	before, err := r.l.FingerprintParts("ann")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := r.l.LaunchRecord("ann")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetLaunchParts(r.l.Q, "ann", rec); err != nil {
		t.Fatal(err)
	}
	teamtest.Set(t, r.l.Home, "ann", "vendor", "codex", "model", "gpt-6-luna")
	after, err := r.l.FingerprintParts("ann")
	if err != nil {
		t.Fatal(err)
	}
	if before[ToolPart] == "" || before[ToolPart] == after[ToolPart] {
		t.Fatalf("tool part %q -> %q", before[ToolPart], after[ToolPart])
	}
	if got := r.l.WhatChanged("ann"); got != "tool changed on disk (claude -> codex), model changed on disk (m1 -> gpt-6-luna)" {
		t.Fatalf("what changed: %q", got)
	}
}

// A fresh start on a new tool leaves one tool_moved event, the chat's line for it, with who changed the model; a resume leaves none.
func TestAStartOnANewToolLeavesItsChatLine(t *testing.T) {
	r := newLaunchRig(t)
	if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.l.Ports.Vendors = toolVendors{pinVendors{of: map[string]string{"main": "claude", "old": "codex"}}, "claude"}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "old" }
	if err := db.SetMeta(r.l.Q, db.SettingsByMeta("ann"), "p1"); err != nil {
		t.Fatal(err)
	}
	if err := r.prepare("ann", nil, unforced, "", "main", "settings_applied", "p1"); err != nil {
		t.Fatal(err)
	}
	_, p, found, err := db.LastEvent(r.l.Q, "ann", team.ToolMovedKind)
	if err != nil || !found || p["from"] != "codex" || p["to"] != "claude" || p["by"] != "p1" {
		t.Fatalf("%v %v %v", found, p, err)
	}
}

// A model whose efforts the tool lists starts on one it takes, whatever effort the agent was left with; one it takes is kept.
func TestALaunchHandsTheModelAnEffortItTakes(t *testing.T) {
	for effort, want := range map[string][]string{"max": {"low", "medium", "high"}, "low": {"low"}} {
		r := newLaunchRig(t)
		if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, "main"), 0o755); err != nil {
			t.Fatal(err)
		}
		dir, err := team.AccountConfigDir(r.l.Home, "main")
		if err != nil {
			t.Fatal(err)
		}
		catalog := filepath.Join(dir, "cache", "model-catalog", "x-cc.json")
		if err := os.MkdirAll(filepath.Dir(catalog), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(catalog, []byte(`{"fetchedAt":1,"catalog":{"config":{"models":[{"id":"claude-opus-5-5","section":"main",`+
			`"runtime":{"family":"opus","effort_levels":["low","medium","high"],"default_effort":"medium"}}]}}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		teamtest.Set(t, r.l.Home, "ann", "model", "opus", "effort", effort)
		var got cli.LaunchArgs
		r.l.Ports.Vendors = argsVendors{fakeVendors{"claude"}, argsDriver{fakeDriver{vendor: "claude"}, &got}}
		if err := r.prepare("ann", nil, unforced, "", "main", "", ""); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(want, got.Effort) {
			t.Errorf("effort %s on a model taking low to high launched as %q, want one of %v", effort, got.Effort, want)
		}
	}
}

// A model set back by another of its names (the menu saves claude-opus-5-5 where the agent started on opus) is no change, so the
// running conversation is not restarted for it; another context or another model is.
func TestAModelByAnotherOfItsNamesIsNoChange(t *testing.T) {
	r := newLaunchRig(t)
	if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := team.AccountConfigDir(r.l.Home, "main")
	if err != nil {
		t.Fatal(err)
	}
	catalog := filepath.Join(dir, "cache", "model-catalog", "x-cc.json")
	if err := os.MkdirAll(filepath.Dir(catalog), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalog, []byte(`{"fetchedAt":1,"catalog":{"config":{"models":[{"id":"claude-opus-5-5","section":"main",`+
		`"runtime":{"family":"opus","effort_levels":["low","medium","high"],"default_effort":"medium"}}]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	teamtest.Set(t, r.l.Home, "ann", "vendor", "claude", "model", "opus")
	rec, err := r.l.LaunchRecord("ann")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetLaunchParts(r.l.Q, "ann", rec); err != nil {
		t.Fatal(err)
	}
	var launched string
	if err := json.Unmarshal(db.LaunchPartsOf(rec)["model"], &launched); err != nil {
		t.Fatal(err)
	}
	for model, same := range map[string]bool{"claude-opus-5-5": true, "opus": true, "claude-opus-5-5[1m]": false, "sonnet": false} {
		teamtest.Set(t, r.l.Home, "ann", "model", model)
		parts, err := r.l.PartsSince("ann")
		if err != nil {
			t.Fatal(err)
		}
		if (parts["model"] == launched) != same {
			t.Errorf("%s after a launch on opus: counted as the same model %v, want %v", model, !same, same)
		}
	}
	// A newer opus in the list moves the family on, but the session still runs the opus it launched on.
	if err := os.WriteFile(catalog, []byte(`{"fetchedAt":2,"catalog":{"config":{"models":[{"id":"claude-opus-6","section":"main",`+
		`"runtime":{"family":"opus"}},{"id":"claude-opus-5-5","section":"main","runtime":{"family":"opus"}}]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, m, _ := team.ModelTool(team.ToolModels(r.l.Home), "claude", "opus"); m.ID != "claude-opus-6" {
		t.Fatalf("opus is %s, want the newer claude-opus-6", m.ID)
	}
	teamtest.Set(t, r.l.Home, "ann", "model", "claude-opus-6")
	if parts, err := r.l.PartsSince("ann"); err != nil || parts["model"] == launched {
		t.Errorf("the newer opus after a launch on opus 5.5 counted as the same model (%v)", err)
	}
}

// A person's move that names a model is judged as the agent on that model, with nothing written: an account that refused that model is
// refused though it runs the agent's own, a model no tool of the account lists is refused, and another tool's account asks for its model.
func TestCanChooseModelJudgesTheAgentOnTheModelItWouldRun(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop := keys["shop"]
	if err := db.RefuseModel(r.l.Q, "a", "haiku", 1); err != nil {
		t.Fatal(err)
	}
	if v := r.l.CanChooseModel(shop, "a", "haiku", nil); v.OK || v.Why != "can't run Haiku without usage credits" {
		t.Fatalf("an account that refused the model: %+v", v)
	}
	if v := r.l.CanChooseModel(shop, "a", "", nil); !v.OK {
		t.Fatalf("the agent's own model there: %+v", v)
	}
	if v := r.l.CanChooseModel(shop, "b", "haiku", nil); !v.OK {
		t.Fatalf("one that runs it: %+v", v)
	}
	if v := r.l.CanChooseModel(shop, "b", "no-such-model", nil); v.OK || !strings.Contains(v.Why, "which does not run no-such-model") {
		t.Fatalf("a model no tool lists: %+v", v)
	}
	r.l.Ports.Vendors = pinVendors{of: map[string]string{"a": "claude", "b": "codex", "c": "claude", "main": "claude"}}
	if v := r.l.CanChooseModel(shop, "b", "", nil); v.OK || !strings.Contains(v.Why, "names the model to run there") {
		t.Fatalf("another tool's account with no model: %+v", v)
	}
	if v := r.l.CanChooseModel(shop, "b", "sonnet", nil); v.OK || !strings.Contains(v.Why, "which does not run sonnet") {
		t.Fatalf("a model of the agent's tool on another tool's account: %+v", v)
	}
}

func TestCanChooseModelUsesProjectedToolAndPin(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop := keys["shop"]
	r.l.Ports.Vendors = toolVendors{pinVendors{of: map[string]string{"a": "claude", "b": "codex", "c": "claude", "main": "claude"}}, "codex"}
	was := &RunsAs{Vendor: "claude", Model: "opus", Pin: "a"}
	if got := r.l.CanChooseModel(shop, "a", "", was); !got.OK {
		t.Fatalf("the restored tool and pinned account: %+v", got)
	}
	if got := r.l.CanChooseModel(shop, "b", "", was); got.OK || !strings.Contains(got.Why, "names the model") {
		t.Fatalf("the losing tool without a model: %+v", got)
	}
	for _, model := range []string{"", "haiku"} {
		if got := r.l.CanChooseModel(shop, "c", model, was); got.OK || !strings.Contains(got.Why, "pinned") {
			t.Fatalf("pin with model %q: %+v", model, got)
		}
	}
}
