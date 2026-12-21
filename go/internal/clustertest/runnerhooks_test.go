package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func TestARunnerUsesItsOwnHLForLaunchAndHooks(t *testing.T) {
	t.Parallel()
	root := skewRoot(t)
	runnerBin := filepath.Join(root, "runner bin")
	if err := os.Mkdir(runnerBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(Build(t), "handlined"), filepath.Join(runnerBin, "handlined")); err != nil {
		t.Fatal(err)
	}
	hl := filepath.Join(runnerBin, "hl")
	marker := filepath.Join(root, "runner-launch")
	wrapper := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = launch ] && touch '%s'\nexec '%s' \"$@\"\n", marker, filepath.Join(Build(t), "hl"))
	if err := os.WriteFile(hl, []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := writeSkewCLI(t, root, hl)
	c := Start(t, Opts{RunnerBin: runnerBin, Flags: []string{"-claude", stub}, Env: []string{"PATH=" + root + ":" + os.Getenv("PATH")}})
	r := c.Runners[0]
	masterSettings := filepath.Join(c.Master.Home, "shared", ".claude", "settings.json")
	settings := fmt.Sprintf(`{"cleanupPeriodDays":42,"hooks":{"PermissionRequest":[{"hooks":[{"type":"command","command":%q,"timeout":3660}]}]}}`, filepath.Join(Build(t), "hl")+" hook PermissionRequest")
	if err := os.WriteFile(masterSettings, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the runner's localized Claude settings", func() bool {
		b, _ := os.ReadFile(filepath.Join(r.Home, "shared", ".claude", "settings.json"))
		for _, value := range []string{`"cleanupPeriodDays": 42`, "'" + hl + "' hook PermissionRequest", `"timeout": 3660`, paths.SocketFile(r.Home), fmt.Sprintf("%q", r.Home)} {
			if !strings.Contains(string(b), value) {
				return false
			}
		}
		return !strings.Contains(string(b), filepath.Join(Build(t), "hl"))
	})
	codex, err := os.ReadFile(filepath.Join(r.Home, "shared", ".codex", "hooks.json"))
	if err != nil || !strings.Contains(string(codex), "'"+hl+"' hook PreToolUse") {
		t.Fatalf("runner's Codex hooks: %s (%v)", codex, err)
	}
	q, folder, node := runnerAgent(t, c, root)
	instructions := filepath.Join(r.Home, "shared", ".claude", "CLAUDE.md")
	if err := os.WriteFile(instructions, []byte("Shared instructions\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skewWorks(t, c, q, root, folder, node)
	accountInstructions := filepath.Join(paths.AccountsDir(r.Home), "main", ".claude", "CLAUDE.md")
	if target, err := os.Readlink(accountInstructions); err != nil || target != instructions {
		t.Fatalf("runner account instructions link = %q, want %q: %v", target, instructions, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the runner's hl was not invoked to launch the agent: %v", err)
	}
}
