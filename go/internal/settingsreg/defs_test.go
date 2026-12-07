package settingsreg

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/screen"
	"github.com/handline/handline/go/scheduler/settings"
	"github.com/handline/handline/go/taskboard/handoff"
)

func TestEverySettingIsListedOnceWithAKnownScopeAndKind(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range Defs {
		if seen[d.Key] || d.Label == "" || d.Group == "" || len(d.Scopes) == 0 {
			t.Errorf("%s: twice, or no label, group or scope", d.Key)
		}
		seen[d.Key] = true
		for _, s := range d.Scopes {
			if !slices.Contains([]string{Cluster, Workspace, Agent, Device, Account}, s) {
				t.Errorf("%s: scope %s", d.Key, s)
			}
		}
		if !slices.Contains([]string{Bool, Int, Number, Choice, Text, List}, d.Kind) || (d.Kind == Choice) != (len(d.Choices) > 0) {
			t.Errorf("%s: kind %s with choices %v", d.Key, d.Kind, d.Choices)
		}
		if d.Widens == Raise && d.Kind != Choice && d.Kind != Int {
			t.Errorf("%s: raise needs choices", d.Key)
		}
	}
}

func TestWidensFrom(t *testing.T) {
	def := func(key string) Def {
		d, ok := Lookup(key)
		if !ok {
			t.Fatalf("no %s", key)
		}
		return d
	}
	cases := []struct {
		key       string
		old, next any
		want      bool
	}{
		{"block_screen_capture", true, false, true},
		{"block_screen_capture", false, true, false},
		{"block_screen_capture", true, nil, true},
		{"mode", "plan", "auto", true},
		{"mode", "auto", "plan", false},
		{"mode_max", "default", nil, true}, // no cap
		{"mode_max", nil, "plan", false},
		{"tools_deny", []any{"A", "B"}, []any{"A"}, true},
		{"tools_deny", []any{"A"}, []any{"A", "B"}, false},
		{"accounts", []any{"x"}, []any{"x", "y"}, true},
		{"accounts", []any{"x", "y"}, []any{"x"}, false},
		{"accounts", []any{"x"}, nil, true}, // no rule: every account
		{"accounts", nil, []any{"x"}, false},
		{"sandbox_allow", "2026-01-01 host a.org", "2026-01-01 host a.org\n2026-02-01 host b.org", true},
		{"sandbox_allow", "2026-01-01 host a.org\n2026-02-01 host b.org", "2026-02-01 host b.org", false},
		{"land_check", "hl land check", "", true},
		{"land_check", "hl land check", "true", true}, // any change of the guard
		{"tools_deny", []any{"Bash", "WebFetch"}, []any{"Bash", "Bash"}, true},
		{"browser", "off", "chrome", true},
		{"repo", "/a", "/b", true},
		{"model", "opus", "sonnet", false},
		{"context_k", int64(300), 500, false},
		{"on", false, true, true},
		{"on", true, false, false},
		{"cpu_limit_pct", int64(25), 50, true},
		{"cpu_limit_pct", int64(50), nil, true}, // no limit
		{"cpu_limit_pct", nil, 75, false},
		{"cpu_limit_pct", int64(75), 25, false},
		{"push_sound", true, false, true},
		{"push_sound", false, true, true},
		{"icon", "", "rocket", false},
		{"tint", nil, 3, false},
		{"session_mode", "chat", "terminal", false},
		{"paused", true, false, true},
		{"paused", false, true, false},
		{"label", "", "Work", false},
		{"plan_fee", nil, 20.5, false},
		{"review.screen", "every", "never", true},
		{"review.screen", "one_in_two", "one_in_five", true},
		{"review.daemon", "never", "every", false},
	}
	for _, c := range cases {
		if got := def(c.key).WidensFrom(c.old, c.next); got != c.want {
			t.Errorf("%s %v -> %v: %v, want %v", c.key, c.old, c.next, got, c.want)
		}
	}
}

func TestSame(t *testing.T) {
	if Same([]any{"a", "b"}, []any{"a", "a"}) || !Same(int64(3), 3.0) || !Same([]any{"a", "b"}, []string{"b", "a"}) || Same([]any{"a"}, []any{"a", "b"}) || Same(true, "true") {
		t.Fatal("same")
	}
}

func TestBadRefusesWhatAWorkspaceOrMachineRowDoesNotTake(t *testing.T) {
	cases := []struct {
		key string
		v   any
		bad bool
	}{
		{"icon", "rocket", false}, {"icon", "", false}, {"icon", "Rocket", true}, {"icon", "data:image/svg+xml;base64,AA==", true},
		{"tint", int64(0), false}, {"tint", 5.0, false}, {"tint", int64(6), true}, {"tint", int64(-1), true},
		{"session_mode", "terminal", false}, {"session_mode", "", true},
		{"cpu_limit_pct", int64(50), false}, {"cpu_limit_pct", int64(40), true}, {"cpu_limit_pct", int64(100), true},
	}
	for _, c := range cases {
		d, _ := Lookup(c.key)
		if got := d.Bad(c.v) != ""; got != c.bad {
			t.Errorf("%s %v: bad %v, want %v", c.key, c.v, got, c.bad)
		}
	}
}

// A cluster value is config.yaml's where it is one of the setting's values, else the setting's Default.
func TestAClusterValueIsConfigsElseTheDefault(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte("input_hold_idle_s: 0\nundo_s: 9\nkeep_awake: sometimes\npark_timeout_s: 120\nhandoff_prompt: \"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v := ClusterValues(home, nil)
	if v["input_hold_idle_s"] != int64(600) || v["undo_s"] != int64(9) || v["keep_awake"] != "off" || v["bg_grace_s"] != int64(300) {
		t.Fatalf("%v %v %v %v", v["input_hold_idle_s"], v["undo_s"], v["keep_awake"], v["bg_grace_s"])
	}
	if v["bg_notice_s"] != int64(120) || v["handoff_prompt"] != handoff.AskTemplate {
		t.Fatalf("a value that follows another, and a blank prompt: %v %q", v["bg_notice_s"], v["handoff_prompt"])
	}
	if n := ClusterInt(home, "input_hold_idle_s"); n != 600 {
		t.Fatalf("%d", n)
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
	want := []string{"model", "effort", settings.ReviewFlowKey, team.RuleReviewRequired, team.RuleSummaryRequired,
		screen.BlockKey, screen.ViaKey, settings.CompactAtTaskEndKey}
	if !slices.Equal(got, want) {
		t.Fatalf("surface = %v, want %v", got, want)
	}
}
