package settingsreg

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/team"
)

func TestEverySettingIsListedOnceWithAKnownScopeAndKind(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range Defs {
		if seen[d.Key] || d.Label == "" || d.Group == "" || len(d.Scopes) == 0 {
			t.Errorf("%s: twice, or no label, group or scope", d.Key)
		}
		seen[d.Key] = true
		for _, s := range d.Scopes {
			if !slices.Contains([]string{Cluster, Workspace, Agent, Device, Account, Person}, s) {
				t.Errorf("%s: scope %s", d.Key, s)
			}
		}
		if !slices.Contains([]string{Bool, Int, Number, Choice, Text, List}, d.Kind) || (d.Kind == Choice) != (len(d.Choices) > 0) {
			t.Errorf("%s: kind %s with choices %v", d.Key, d.Kind, d.Choices)
		}
	}
}

func TestSame(t *testing.T) {
	if Same([]any{"a", "b"}, []any{"a", "a"}) || !Same(int64(3), 3.0) || !Same([]any{"a", "b"}, []string{"b", "a"}) || Same([]any{"a"}, []any{"a", "b"}) || Same(true, "true") {
		t.Fatal("same")
	}
}

// Check is the one value check of every store: a row's, config.yaml's, an agent's field, a kept rule, a variable and a Mac app's.
func TestCheckRefusesWhatTheSettingDoesNotTake(t *testing.T) {
	cases := []struct {
		key, scope string
		v          any
		bad        bool
	}{
		{"icon", Workspace, "rocket", false}, {"icon", Workspace, "", false}, {"icon", Workspace, "Rocket", true},
		{"icon", Workspace, "data:image/svg+xml;base64,AA==", true},
		{"tint", Workspace, int64(0), false}, {"tint", Workspace, 5.0, false}, {"tint", Workspace, int64(6), true}, {"tint", Workspace, int64(-1), true},
		{"session_mode", Workspace, "terminal", false}, {"session_mode", Workspace, "", true}, {"session_mode", Agent, "", false},
		{"cpu_limit_pct", Device, int64(50), false}, {"cpu_limit_pct", Device, int64(90), false}, {"cpu_limit_pct", Device, int64(40), true}, {"cpu_limit_pct", Device, int64(100), true},
		{"plan_fee", Account, 20.5, false}, {"plan_fee", Account, -1.0, true}, {"plan_fee", Account, "20", true},
		{"keep_awake", Cluster, "working", false}, {"keep_awake", Cluster, "sometimes", true}, {"keep_awake", Cluster, true, true},
		{"network_addresses", Cluster, []any{"a.example"}, false}, {"network_addresses", Cluster, []any{"a", "a"}, true},
		{"projects_folder", Cluster, "relative/path", true}, {"cluster_name", Cluster, " ", true}, {"cluster_name", Cluster, nil, true},
		{"model", Cluster, "-x", true}, {"model", Agent, "opus", false}, {"model", Agent, "", true},
		{"effort", Cluster, "huge", true}, {"effort", Agent, "huge", true}, {"effort", Agent, "high", false},
		{"context_k", Agent, int64(300), false}, {"context_k", Agent, int64(5), true}, {"context_k", Agent, int64(0), true}, {"context_k", Agent, int64(ContextKMax + 1), true},
		{"mode", Agent, nil, false}, {"mode", Agent, "yolo", true}, {"sandbox", Agent, "on", true},
		{team.RuleAgentCap, Workspace, int64(3), false}, {team.RuleAgentCap, Workspace, int64(-1), true},
		{team.RuleModeMax, Cluster, "", false}, {team.RuleModeMax, Cluster, "yolo", true}, {team.RuleReviewRequired, Workspace, "on", true},
		{team.RuleToolsDeny, Workspace, []any{"a,b"}, true},
		{"env.FOO", Agent, "a\x00b", true}, {"env.FOO", Agent, "ab", false},
		{UpdateChannelKey, Device, "beta", true}, {UpdateChannelKey, Device, "nightly", false},
		{AccountSplitKey, Person, "auto", false}, {AccountSplitKey, Person, "Manual", true}, {AccountSplitKey, Person, true, true},
	}
	for _, c := range cases {
		d, ok := Lookup(c.key)
		if !ok {
			t.Fatalf("no setting %s", c.key)
		}
		if _, why := d.Check(c.scope, c.v); (why != "") != c.bad {
			t.Errorf("%s at %s %#v: refused %q, want refused %v", c.key, c.scope, c.v, why, c.bad)
		}
	}
	d, _ := Lookup("projects_folder")
	if v, why := d.Check(Cluster, "/a/b/../c"); why != "" || v != "/a/c" {
		t.Fatalf("a folder is kept clean: %v %q", v, why)
	}
}

// Effect is what the tick does with a change: a rule told or kept to the next start, what a launch reads at the next start, the rest none.
func TestEffect(t *testing.T) {
	for key, want := range map[string]string{team.RuleReviewRequired: EffectTold, team.RuleToolsDeny: EffectNextSession,
		team.RuleModeMax: EffectNextSession, "model": EffectNextSession, "sandbox_allow": EffectNextSession, "env.FOO": EffectNextSession,
		"context_k": EffectNone, "keep_awake": EffectNone, "plan_fee": EffectNone} {
		d, _ := Lookup(key)
		if got := d.Effect(); got != want {
			t.Errorf("%s: effect %s, want %s", key, got, want)
		}
	}
}

// A cluster value is config.yaml's where it is one of the setting's values, else the setting's Default.
func TestAClusterValueIsConfigsElseTheDefault(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte("keep_awake: sometimes\ncompact_at_task_end: true\nusage_policy: fast\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v := ClusterValues(home, nil)
	if v["compact_at_task_end"] != true || v["usage_policy"] != "fast" || v["keep_awake"] != "off" {
		t.Fatalf("%v %v %v", v["compact_at_task_end"], v["usage_policy"], v["keep_awake"])
	}
}

// The owner's screens show the few settings an owner changes; the rest stay with hl and agents.
func TestSurfaceSettings(t *testing.T) {
	var got []string
	for _, d := range Defs {
		if d.Surface {
			got = append(got, d.Key)
		}
	}
	want := []string{"model", "effort", team.RuleReviewRequired, team.RuleSummaryRequired,
		"compact_at_task_end"}
	if !slices.Equal(got, want) {
		t.Fatalf("surface = %v, want %v", got, want)
	}
}

// An owner's comment approves a change of these only, none of which decides what a session may run, read or reach: a key joins them
// by a choice made here, and a new setting or an environment variable is not one.
func TestByCommentSettings(t *testing.T) {
	var got []string
	for _, d := range Defs {
		if d.ByComment() {
			got = append(got, d.Key)
		}
	}
	want := []string{"model", "effort", "context_k", "default_model_codex", "default_effort_codex", "compact_at_task_end", "icon", "tint", "look"}
	if !slices.Equal(got, want) || len(byComment) != len(want) {
		t.Fatalf("by comment = %v of %v, want %v", got, byComment, want)
	}
	for _, key := range []string{"env.PATH", "sandbox", "sandbox_allow", "mode", "browser", "repo", team.RuleModeMax, team.RuleToolsDeny} {
		if d, ok := Lookup(key); !ok || d.ByComment() {
			t.Errorf("%s: by comment", key)
		}
	}
}

// A new agent's effort and a launch's are held to the effort setting's own check: its words, and every effort it takes.
func TestEffortProblemIsTheEffortSettingsCheck(t *testing.T) {
	d, _ := Lookup("effort")
	for _, e := range append(slices.Clone(team.ValidEffort), "extreme", "") {
		_, want := d.Check(Agent, e)
		if got := EffortProblem(e); got != want || (got == "") != slices.Contains(team.ValidEffort, e) {
			t.Errorf("%q: %q, the setting's check says %q", e, got, want)
		}
	}
}
