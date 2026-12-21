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
	env := []string{"CLAUDE_CONFIG_DIR=" + filepath.Join(home, "accounts", "test", ".claude"), "TEST=value"}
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
}

func writeClaudeLaunchFixture(t *testing.T, path, value string) {
	t.Helper()
	testfiles.Write(t, filepath.Dir(path), map[string]string{filepath.Base(path): value})
}
