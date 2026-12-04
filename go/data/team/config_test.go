package team

import "testing"

func TestTheFoundersSwitchTurnsTheSandboxOnWhereTheAgentSaysNothing(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	r := NewRoster(newHome(t))
	if err := r.Store.Put("switches", "sandbox_default", "on"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cfg  Config
		want bool
	}{{Config{}, true}, {Config{"sandbox": false}, false}, {Config{"sandbox": true}, true}, {Config{"sandbox": "no"}, true}} {
		if got := r.SandboxOn("worker", c.cfg); got != c.want {
			t.Fatalf("%v: on %v, want %v", c.cfg, got, c.want)
		}
	}
	if err := r.Store.Put("switches", "sandbox_default", "off"); err != nil {
		t.Fatal(err)
	}
	if r.SandboxOn("worker", Config{}) {
		t.Fatal("the switch off leaves the old default")
	}
}

func TestConfigReaders(t *testing.T) {
	if ContextTokensOf(Config{}) != ContextTokens || ContextTokensOf(Config{"context_tokens": int64(50000)}) != 50000 ||
		ContextTokensOf(Config{"context_tokens": true}) != ContextTokens || ContextTokensOf(Config{"context_tokens": int64(-1)}) != ContextTokens ||
		ContextTokensOf(Config{"context_tokens": "9"}) != ContextTokens {
		t.Error("context_tokens")
	}
	if ContextTokens != 300_000 {
		t.Errorf("the default context-handoff limit is 300,000 tokens, not %d", ContextTokens)
	}
	if v, m, e := Parts(Config{"model": int64(4), "effort": "", "vendor": nil}); v != "claude" || m != "4" || e != "medium" {
		t.Errorf("%s %s %s", v, m, e)
	}
	if Kind(Config{"vendor": "opencode", "effort": "xhigh"}) != "opencode xhi" || Kind(Config{"effort": "odd"}) != "sonnet odd" {
		t.Error("kind")
	}
	if got := MCPConfigArgs(Config{"mcp_config": `{"mcpServers": {}}`}); len(got) != 2 || got[1] != `{"mcpServers":{}}` {
		t.Errorf("%v", got)
	}
	if MCPConfigArgs(Config{"mcp_config": "garbage"}) != nil || MCPConfigArgs(Config{}) != nil {
		t.Error("a value that is not a config adds nothing")
	}
}

func TestMCPConfigTextIsOneLineOfASCIIJSONInOrder(t *testing.T) {
	got, err := MCPConfigText(`{"mcpServers": {"a": {"command": "x", "args": ["é", 1.5, true, null]}}, "other": 1}`)
	want := `{"mcpServers":{"a":{"command":"x","args":["\u00e9",1.5,true,null]}},"other":1}`
	if err != nil || got != want {
		t.Fatalf("%q\n%q %v", got, want, err)
	}
	for _, bad := range []string{`{"nope":1}`, `[1]`, `{"mcpServers": 1}`, `{`} {
		if _, err := MCPConfigText(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestBrowserConfig(t *testing.T) {
	cfg := Config{"mcp_config": `{"mcpServers":{"keep":{"command":"k"},"browser":{"command":"sh","args":["-c","x"]}}}`}
	if BrowserMode(cfg) != "custom" {
		t.Fatal(BrowserMode(cfg))
	}
	for _, mode := range []string{"off", "chrome"} {
		if got, _ := BrowserMCPConfig(cfg, mode); got != `{"mcpServers":{"keep":{"command":"k"}}}` {
			t.Fatalf("%s: %q", mode, got)
		}
	}
	if none, _ := BrowserMCPConfig(Config{}, "off"); none != "" {
		t.Fatalf("%q", none)
	}
	if _, err := BrowserMCPConfig(cfg, "custom"); err == nil {
		t.Fatal("a custom browser is not set here")
	}
	if BrowserMode(Config{"chrome": true}) != "chrome" || BrowserMode(Config{}) != "off" {
		t.Fatal("browser modes")
	}
}

// A remembering roster reads an agent's settings once and gives each caller its own copy; a missing agent stays missing.
func TestARememberingRosterReadsEachAgentOnce(t *testing.T) {
	home, d := keptHome(t)
	t.Setenv("HANDLINE_AGENT", "")
	_, err := NewRoster(home).Register("shop/ui", RegisterOpts{})
	must(t, err)
	key := "shop/ui"
	r := NewRoster(home).Remembering()
	first, err := r.Read(key)
	must(t, err)
	first["model"] = "changed by the caller"
	_, err = d.Exec("UPDATE agents SET model = 'opus' WHERE name = 'ui'")
	must(t, err)
	if again, _ := r.Read(key); again["model"] != "sonnet" {
		t.Errorf("read again: %v", again)
	}
	if fresh, _ := NewRoster(home).Read(key); fresh["model"] != "opus" {
		t.Errorf("a roster that does not remember: %v", fresh)
	}
	if _, err := r.Read("nobody"); err == nil {
		t.Error("a missing agent reads as missing")
	}
}
