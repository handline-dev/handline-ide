package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/internal/homefiles"
)

func TestRunnerInstallsAndLinksCodexHooksInItsAccountsHome(t *testing.T) {
	accountsHome := t.TempDir()
	account := filepath.Join(accountsHome, "accounts", "existing")
	codexHome := filepath.Join(account, ".codex")
	if err := os.MkdirAll(codexHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(account, "vendor"), []byte("codex"), 0o644); err != nil {
		t.Fatal(err)
	}
	local := codex.Hooks{Host: agenthost.Host(accountsHome)}
	if err := local.Install("/standalone/hl"); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Home: t.TempDir(), AccountsHome: accountsHome, HL: "/runner/bin/hl", Log: t.Logf}
	for range 2 {
		if err := installAgentHooks(cfg); err != nil {
			t.Fatal(err)
		}
	}
	for f, hook := range map[string]string{
		filepath.Join(cfg.Home, "shared", ".codex", "hooks.json"): "'/runner/bin/hl' hook Stop",
		filepath.Join(codexHome, "hooks.json"):                    "'/standalone/hl' hook Stop",
	} {
		b, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(b), hook) {
			t.Fatalf("Codex hooks at %s: %s (%v)", f, b, err)
		}
	}
}

func TestRunnerLocalizesClaudeSettingsAtPublication(t *testing.T) {
	cfg := Config{Home: t.TempDir(), HL: "/runner bin/hl", Socket: "/runner.sock"}
	settings := []byte(`{"hooks":{"PermissionRequest":[{"hooks":[{"type":"command","command":"/master/bin/hl hook PermissionRequest","timeout":3660}]}],"Stop":[{"hooks":[{"type":"command","command":"'/bin/echo' && '/other/bin/hl' hook Stop"}]}]}}`)
	first := homefiles.File{Path: claudeSettings, Data: settings[:25], Size: int64(len(settings))}
	if err := applyAgentFiles(cfg, []homefiles.File{first}, nil); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(cfg.Home, claudeSettings)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("partial settings were published: %v", err)
	}
	last := homefiles.File{Path: claudeSettings, Data: settings[25:], Offset: 25, Size: int64(len(settings))}
	if err := applyAgentFiles(cfg, []homefiles.File{last}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"'/runner bin/hl' hook PermissionRequest", `"timeout": 3660`, "'/bin/echo' && '/other/bin/hl' hook Stop", cfg.Home, cfg.Socket} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("settings lack %q: %s", want, b)
		}
	}
	if strings.Contains(string(b), "/master/bin/hl") {
		t.Fatalf("master's hook remained: %s", b)
	}
}
