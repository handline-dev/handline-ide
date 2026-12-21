package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/livetest"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/internal/claudetrust"
)

func TestLiveBorrowedClaudeStartsSignedInWithOneHookAndSyncedSkill(t *testing.T) {
	account := livetest.Pick(t)
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	home, project := t.TempDir(), t.TempDir()
	name := filepath.Base(home) + fmt.Sprint(os.Getpid())
	if outcome, err := claudetrust.Grant(claudetrust.ConfigFile(account.ConfigDir), claudetrust.Keys(project)); err != nil ||
		(outcome != claudetrust.Granted && outcome != claudetrust.Unchanged) {
		t.Fatalf("could not trust the scratch project: %s, %v", outcome, err)
	}
	if outcome, err := claudetrust.Dismiss(claudetrust.ConfigFile(account.ConfigDir)); err != nil ||
		(outcome != claudetrust.Granted && outcome != claudetrust.Unchanged) {
		t.Fatalf("could not dismiss the standard first-run screens: %s, %v", outcome, err)
	}
	base := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "CLAUDECODE", "CLAUDE_CONFIG_DIR", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "TMUX", "TMUX_PANE":
			return true
		}
		return strings.HasPrefix(key, "HANDLINE_")
	})
	auth := exec.CommandContext(ctx, claude, "auth", "status")
	auth.Env = append(slices.Clone(base), "CLAUDE_CONFIG_DIR="+account.ConfigDir)
	status, err := auth.Output()
	var login struct {
		LoggedIn bool `json:"loggedIn"`
	}
	if err != nil || json.Unmarshal(status, &login) != nil || !login.LoggedIn {
		t.Fatal("the chosen Claude Code account does not report a live login")
	}
	marker := filepath.Join(home, "session-starts")
	settings := fmt.Sprintf(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":%q}]}]}}`, "echo start >> "+shellQuote(marker))
	writeClaudeLaunchFixture(t, filepath.Join(home, claudeSettings), settings)
	shared := filepath.Join(home, "shared", ".claude")
	writeClaudeLaunchFixture(t, filepath.Join(shared, "CLAUDE.md"), "Live borrowed-account test instructions.")
	writeClaudeLaunchFixture(t, filepath.Join(shared, "skills", "borrowed-launch-check", "SKILL.md"), "---\nname: borrowed-launch-check\ndescription: Verify the synced skill list.\n---\nReturn the word checked.\n")
	launch := map[string]any{"argv": []any{claude, "--settings", "{}"}}
	runner := &Runner{cfg: Config{Home: home, AccountsHome: account.Home}}
	if err := runner.setupBorrowedClaude(launch, []string{"CLAUDE_CONFIG_DIR=" + account.ConfigDir}, "agents/live", project); err != nil {
		t.Fatal(err)
	}
	tmuxCommand := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, tmux, append([]string{"-L", name}, args...)...)
		cmd.Env = base
		return cmd
	}
	t.Cleanup(func() { _ = exec.Command(tmux, "-L", name, "kill-server").Run() })
	start := append([]string{"new-session", "-d", "-s", "live", "-c", project, "-x", "160", "-y", "40", "/usr/bin/env"}, launch["env"].([]string)...)
	start = append(start, launch["argv"].([]string)...)
	if err := tmuxCommand(start...).Run(); err != nil {
		t.Fatal(err)
	}
	paneState := func() string {
		pane, err := tmuxCommand("capture-pane", "-pt", "live").Output()
		if err != nil {
			return "pane closed"
		}
		text := strings.ToLower(string(pane))
		var states []string
		if folder, shown := (claudecode.Screen{}).TrustScreen(strings.Split(string(pane), "\n")); shown {
			states = append(states, fmt.Sprintf("folder trust prompt (project=%t, shared=%t)", strings.Contains(folder, filepath.Base(project)), strings.Contains(folder, filepath.Base(home))))
		}
		for _, fragment := range []string{"welcome", "trust", "theme", "login", "unknown", "/skills", "permission", "your answer holds for this session", "starting claude code in this directory"} {
			if strings.Contains(text, fragment) {
				states = append(states, fragment)
			}
		}
		return strings.Join(states, ", ")
	}
	for deadline := time.Now().Add(25 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if data, _ := os.ReadFile(marker); len(data) != 0 {
			break
		}
	}
	if data, _ := os.ReadFile(marker); string(data) != "start\n" {
		t.Fatalf("expected one SessionStart before typing, got %d; pane signals: %s", strings.Count(string(data), "start\n"), paneState())
	}
	if err := tmuxCommand("send-keys", "-lt", "live", "/skills").Run(); err != nil {
		t.Fatal(err)
	}
	if err := tmuxCommand("send-keys", "-t", "live", "Enter").Run(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		pane, err := tmuxCommand("capture-pane", "-pt", "live").Output()
		if err == nil && strings.Contains(string(pane), "borrowed-launch-check") {
			if data, _ := os.ReadFile(marker); string(data) != "start\n" {
				t.Fatal("the synced SessionStart hook did not run exactly once")
			}
			t.Log("Claude reported a borrowed login, started without an onboarding prompt, ran SessionStart once, and listed the synced skill")
			return
		}
	}
	t.Fatalf("Claude did not show the synced skill in the scratch terminal; pane signals: %s", paneState())
}
