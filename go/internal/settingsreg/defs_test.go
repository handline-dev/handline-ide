package settingsreg

import (
	"slices"
	"testing"
)

func TestEverySettingIsListedOnceWithAKnownScopeAndKind(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range Defs {
		if seen[d.Key] || d.Label == "" || d.Group == "" || len(d.Scopes) == 0 {
			t.Errorf("%s: twice, or no label, group or scope", d.Key)
		}
		seen[d.Key] = true
		for _, s := range d.Scopes {
			if !slices.Contains([]string{Cluster, Workspace, Agent, Device}, s) {
				t.Errorf("%s: scope %s", d.Key, s)
			}
		}
		if !slices.Contains([]string{Bool, Int, Choice, Text, List}, d.Kind) || (d.Kind == Choice) != (len(d.Choices) > 0) {
			t.Errorf("%s: kind %s with choices %v", d.Key, d.Kind, d.Choices)
		}
		if d.Widens == Raise && d.Kind != Choice {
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
