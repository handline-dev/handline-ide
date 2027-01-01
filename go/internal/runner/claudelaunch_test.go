package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/kit/testfiles"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestBorrowedClaudeLaunchMergesSettingsAndUsesEngineFiles(t *testing.T) {
	home, lender, project := t.TempDir(), t.TempDir(), t.TempDir()
	account := filepath.Join(lender, "account")
	settings := filepath.Join(home, claudeSettings)
	writeClaudeLaunchFixture(t, settings, `{"cleanupPeriodDays":3,"model":"shared","permissions":{"allow":["Read","Glob"]},"env":{"PROJECT_KEY":"shared","BASE":"kept","OVERRIDE":"shared"},"claudeMdExcludes":["existing"]}`)
	writeClaudeLaunchFixture(t, filepath.Join(home, "shared", ".claude", "CLAUDE.md"), "engine rules")
	writeClaudeLaunchFixture(t, filepath.Join(account, "settings.json"), `{"cleanupPeriodDays":365,"model":"borrowed"}`)
	config := filepath.Join(account, ".claude.json")
	writeClaudeLaunchFixture(t, config, `{"preserve":true,"projects":{}}`)
	writeClaudeLaunchFixture(t, filepath.Join(lender, "other-account", ".claude.json"), `{}`)
	writeClaudeLaunchFixture(t, filepath.Join(project, ".claude", "settings.local.json"), `{"model":"project","env":{"PROJECT_KEY":"project"}}`)
	argv := []any{"/bin/claude", "--add-dir", "sibling", "/another", "--settings", `{"permissions":{"allow":["Read","Grep"]},"env":{"OVERRIDE":"launch"}}`, "--", "--settings"}
	out := map[string]any{"argv": argv}
	runner := &Runner{cfg: Config{Home: home, AccountsHome: lender}}
	if err := runner.setupBorrowedClaude(out, []string{"CLAUDE_CONFIG_DIR=" + account}, "agents/example", project); err != nil {
		t.Fatal(err)
	}
	got := out["argv"].([]string)
	if !slices.Equal(got[:6], []string{"/bin/claude", "--setting-sources", "project,local", "--add-dir", filepath.Join(home, "shared"), "--settings"}) ||
		!slices.Equal(got[7:], []string{"--add-dir", "sibling", "/another", "--", "--settings"}) {
		t.Fatalf("unexpected launch switches: %q", got)
	}
	env := out["env"].([]string)
	for _, want := range []string{"CLAUDE_CONFIG_DIR=" + account, "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=1", "CLAUDE_CODE_PLUGIN_CACHE_DIR=" + filepath.Join(home, "plugins")} {
		if !slices.Contains(env, want) {
			t.Fatalf("missing %q", want)
		}
	}
	info, err := os.Stat(got[6])
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("settings permissions: %v, %v", info, err)
	}
	merged, err := readClaudeSettings(got[6])
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"cleanupPeriodDays": json.Number("365"),
		"permissions":       map[string]any{"allow": []any{"Read", "Glob", "Grep"}},
		"env":               map[string]any{"BASE": "kept", "OVERRIDE": "launch"},
		"claudeMdExcludes":  []any{"existing", filepath.Join(project, "sibling", "CLAUDE.md"), filepath.Join(project, "sibling", ".claude", "**"), "/another/CLAUDE.md", "/another/.claude/**"},
	}
	if !reflect.DeepEqual(merged, want) {
		t.Fatalf("merged settings: %#v, want %#v", merged, want)
	}
	accountConfig, err := readClaudeSettings(config)
	trustedProjects := map[string]any{filepath.Join(home, "shared"): map[string]any{"hasTrustDialogAccepted": true}}
	realShared, resolveErr := filepath.EvalSymlinks(filepath.Join(home, "shared"))
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	trustedProjects[realShared] = map[string]any{"hasTrustDialogAccepted": true}
	if err != nil || accountConfig["preserve"] != true || !reflect.DeepEqual(accountConfig["projects"], trustedProjects) {
		t.Fatal("the launch must trust only the engine folder and preserve other account values")
	}
	other, err := os.ReadFile(filepath.Join(lender, "other-account", ".claude.json"))
	if err != nil || string(other) != `{}` {
		t.Fatal("the launch changed another account")
	}
	writeClaudeLaunchFixture(t, filepath.Join(account, "settings.json"), `{}`)
	if err := runner.setupBorrowedClaude(map[string]any{"argv": argv}, []string{"CLAUDE_CONFIG_DIR=" + account}, "agents/example", project); err != nil {
		t.Fatal(err)
	}
	merged, err = readClaudeSettings(got[6])
	if _, exists := merged["cleanupPeriodDays"]; err != nil || exists {
		t.Fatalf("a borrowed account with no retention setting: %#v, %v", merged, err)
	}
}

func TestBorrowedClaudeDoesNotTrustASharedFolderLink(t *testing.T) {
	home, outside, account := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(home, "shared")); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(account, ".claude.json")
	writeClaudeLaunchFixture(t, config, `{}`)
	if err := trustBorrowedClaudeShared(home, account); err == nil {
		t.Fatal("an engine must keep trust inside its own home")
	}
	if data, err := os.ReadFile(config); err != nil || string(data) != `{}` {
		t.Fatal("trust was written for a linked folder")
	}
}

func TestBorrowedClaudeLaunchRefusesInvalidSyncedSettings(t *testing.T) {
	home := t.TempDir()
	writeClaudeLaunchFixture(t, filepath.Join(home, claudeSettings), `[]`)
	runner := &Runner{cfg: Config{Home: home, AccountsHome: t.TempDir()}}
	err := runner.setupBorrowedClaude(map[string]any{"argv": []any{"/bin/claude"}}, []string{"CLAUDE_CONFIG_DIR=/account"}, "agents/example", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "could not read the synced Claude settings") {
		t.Fatalf("invalid synced settings: %v", err)
	}
}

func TestBorrowedClaudeSettingsCannotWriteThroughAnAgentDirLink(t *testing.T) {
	home, lender := t.TempDir(), t.TempDir()
	if err := os.Symlink(lender, filepath.Join(home, "agents")); err != nil {
		t.Fatal(err)
	}
	if _, err := writeBorrowedClaudeSettings(home, "agents/example", map[string]any{}); err == nil {
		t.Fatal("settings write escaped the engine home")
	}
	entries, err := os.ReadDir(lender)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the borrowed folder was modified: %v, %v", entries, err)
	}
}

func TestClaudeLaunchWithItsOwnAccountKeepsTheMasterArgsAndEnv(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	runner, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if _, err := runner.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	argv := []string{"/bin/claude", "--settings", `{"model":"from-master"}`, "--", "prompt"}
	env := []string{"CLAUDE_CONFIG_DIR=" + filepath.Join(home, "accounts", "test", ".claude"), "TEST=value", "HANDLINE_LAUNCH=launch-identity"}
	m := &launchMaster{answers: make(chan []byte, 1), launch: map[string]any{
		"files": []any{}, "agent_dir": "agents/example", "argv": argv, "env": env, "trust": true,
	}}
	link := rpc.NewLink(m, nil)
	go func() { _ = link.Run(time.Minute) }()
	defer close(m.answers)
	result, err := runner.launch(link, "bob", nil)
	if err != nil {
		t.Fatal(err)
	}
	launch := result.(map[string]any)
	if !slices.Equal(homefiles.Strings(launch["argv"]), argv) || !slices.Equal(launch["env"].([]string), append(env, runnerHookBin+"="+runner.cfg.HL)) {
		t.Fatalf("the launch of a runner using its own account was changed")
	}
	runner.mu.Lock()
	stored := runner.sessions["bob"].Launch
	runner.mu.Unlock()
	if stored != "launch-identity" {
		t.Fatalf("launch identity = %q", stored)
	}
}

func writeClaudeLaunchFixture(t *testing.T, path, value string) {
	t.Helper()
	testfiles.Write(t, filepath.Dir(path), map[string]string{filepath.Base(path): value})
}

// A launch with the runner's own account links every shared item the account folder lacks, the settings with the hooks among them, and
// leaves an account's own real file alone.
func TestClaudeLaunchWithItsOwnAccountLinksTheSharedSettings(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	testfiles.Write(t, filepath.Join(home, "shared", ".claude"), map[string]string{"settings.json": `{"hooks":{}}`, "CLAUDE.md": "rules"})
	account := filepath.Join(home, "accounts", "test", ".claude")
	testfiles.Write(t, account, map[string]string{"CLAUDE.md": "its own rules"})
	runner, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if _, err := runner.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	m := &launchMaster{answers: make(chan []byte, 1), launch: map[string]any{
		"files": []any{}, "agent_dir": "agents/example", "argv": []string{"/bin/claude", "--", "prompt"},
		"env": []string{"CLAUDE_CONFIG_DIR=" + account}, "trust": true,
	}}
	link := rpc.NewLink(m, nil)
	go func() { _ = link.Run(time.Minute) }()
	defer close(m.answers)
	if _, err := runner.launch(link, "bob", nil); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(filepath.Join(account, "settings.json")); err != nil || target != filepath.Join(home, "shared", ".claude", "settings.json") {
		t.Fatalf("the account folder has no link to the shared settings: %q %v", target, err)
	}
	if b, _ := os.ReadFile(filepath.Join(account, "CLAUDE.md")); string(b) != "its own rules" {
		t.Fatalf("the account's own file was replaced: %q", b)
	}
}

// A Codex launch on a login lent from another home links the shared instructions into that account and nothing else: its hooks are the
// engine's to prepare.
func TestCodexLaunchWithALentAccountLinksOnlyTheInstructions(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home, lender := t.TempDir(), t.TempDir()
	testfiles.Write(t, filepath.Join(home, "shared", ".codex"), map[string]string{"AGENTS.md": "rules", "hooks.json": "{}"})
	account := filepath.Join(lender, "accounts", "test", ".codex")
	testfiles.Write(t, account, map[string]string{"config.toml": ""})
	runner, err := Start(Config{Home: home, AccountsHome: lender, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if _, err := runner.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "codex"}); err != nil {
		t.Fatal(err)
	}
	m := &launchMaster{answers: make(chan []byte, 1), launch: map[string]any{
		"files": []any{}, "agent_dir": "agents/example", "argv": []string{"/bin/codex", "prompt"},
		"env": []string{"CODEX_HOME=" + account}, "codex_mcp": "",
	}}
	link := rpc.NewLink(m, nil)
	go func() { _ = link.Run(time.Minute) }()
	defer close(m.answers)
	if _, err := runner.launch(link, "bob", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(account, "AGENTS.md")); err != nil {
		t.Fatalf("the instructions were not linked: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(account, "hooks.json")); err == nil {
		t.Fatal("the shared hooks were linked into a lent account")
	}
}
