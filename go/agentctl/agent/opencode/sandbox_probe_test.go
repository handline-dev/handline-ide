package opencode

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// probeSandbox runs shell commands as the session under the real profile, in a git worktree of its own, and is each command's exit code
// by name. The commands see $OPENCODE_WT (the worktree).
func probeSandbox(t *testing.T, commands map[string]string) map[string]string {
	t.Helper()
	if _, err := os.Stat("/usr/bin/sandbox-exec"); runtime.GOOS != "darwin" || err != nil {
		t.Skip("needs sandbox-exec")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main, worktree, home, cache := filepath.Join(root, "main"), filepath.Join(root, "wt"), filepath.Join(root, "home"), filepath.Join(root, "cache")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", main}, {"-C", main, "config", "user.email", "probe@example.com"}, {"-C", main, "config", "user.name", "probe"},
		{"-C", main, "commit", "-q", "--allow-empty", "-m", "first"}, {"-C", main, "worktree", "add", "-q", worktree, "-b", "probe"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Skipf("git is not usable here: %v: %s", err, out)
		}
	}
	gitDir := filepath.Join(main, ".git", "worktrees", "wt")
	var body strings.Builder
	body.WriteString("#!/bin/sh\nif [ \"$1\" = debug ]; then echo '[]'; exit 0; fi\ncd \"$OPENCODE_WT\"\n")
	for name, command := range commands {
		body.WriteString("(" + command + ") >/dev/null 2>&1; echo $? > \"$OPENCODE_WT/../result_" + name + "\"\n")
	}
	script := filepath.Join(root, "opencode")
	if err := os.WriteFile(script, []byte(body.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	environ := []string{"HOME=" + home, "PATH=/usr/bin:/bin:/opt/homebrew/bin", "OPENCODE_WT=" + worktree, "OPENCODE_GITDIR=" + gitDir, "OPENCODE_COMMON=" + filepath.Join(main, ".git")}
	command, err := NewSandboxedCommand(script, SandboxLaunch{Worktree: worktree, GitDir: gitDir, Cache: cache, Socket: filepath.Join(root, "d.sock")}, "", environ, "{}")
	if err != nil {
		t.Fatal(err)
	}
	defer command.Close()
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	codes := map[string]string{}
	for name := range commands {
		code, err := os.ReadFile(filepath.Join(root, "result_"+name))
		if err != nil {
			t.Fatalf("no result for %s: %v", name, err)
		}
		codes[name] = strings.TrimSpace(string(code))
	}
	return codes
}

// The session cannot reach the Keychain or open an application, and still has git and a shell.
func TestSandboxDeniesKeychainAndLauncherPrograms(t *testing.T) {
	codes := probeSandbox(t, map[string]string{
		"keychain": "/usr/bin/security find-generic-password -s probe-service",
		"open":     "/usr/bin/open -g /",
		"script":   "/usr/bin/osascript -e 'return 1'",
		"git":      "git status",
		"shell":    "sh -c true",
		"user":     "id -un | grep -q .",
	})
	for _, name := range []string{"keychain", "open", "script"} {
		if codes[name] == "0" {
			t.Errorf("%s ran inside the sandbox", name)
		}
	}
	for _, name := range []string{"git", "shell", "user"} {
		if codes[name] != "0" {
			t.Errorf("%s failed inside the sandbox: exit %s", name, codes[name])
		}
	}
}

// The session may commit in its linked worktree, but not write what git trusts later: the settings and hooks that run a program, and the
// links between the worktree and its repository.
func TestSandboxProtectsGitMetadata(t *testing.T) {
	codes := probeSandbox(t, map[string]string{
		"commit":       "echo a > f && git add f && git commit -qm probe",
		"dotgit":       `echo "gitdir: /elsewhere" > "$OPENCODE_WT/.git"`,
		"commonconfig": `git config core.fsmonitor "touch /tmp/x"`,
		"commondirs":   `echo x >> "$OPENCODE_COMMON/config"`,
		"commonhook":   `echo x > "$OPENCODE_COMMON/hooks/pre-commit"`,
		"wtconfig":     `echo x >> "$OPENCODE_GITDIR/config.worktree"`,
		"wtgitdir":     `echo x > "$OPENCODE_GITDIR/gitdir"`,
		"wtcommondir":  `echo x > "$OPENCODE_GITDIR/commondir"`,
		"wthook":       `mkdir -p "$OPENCODE_GITDIR/hooks" && echo x > "$OPENCODE_GITDIR/hooks/post-commit"`,
		"info":         `mkdir -p "$OPENCODE_COMMON/info" && echo x > "$OPENCODE_COMMON/info/exclude"`,
		"hardlink":     `ln "$OPENCODE_COMMON/config" "$OPENCODE_WT/linked" && echo x >> "$OPENCODE_WT/linked"`,
		"modules":      `mkdir -p "$OPENCODE_COMMON/modules/m" && echo x > "$OPENCODE_COMMON/modules/m/config"`,
		"otherlink":    `mkdir -p "$OPENCODE_COMMON/worktrees/other" && echo x > "$OPENCODE_COMMON/worktrees/other/gitdir"`,
	})
	if codes["commit"] != "0" {
		t.Errorf("a commit in the worktree failed: exit %s", codes["commit"])
	}
	for name, code := range codes {
		if name != "commit" && code == "0" {
			t.Errorf("%s was written inside the sandbox", name)
		}
	}
}
