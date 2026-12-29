package main

import (
	"os/exec"
	"testing"

	"github.com/handline/handline/go/internal/hlclient"
)

func TestDisconnectedRunnerCannotPushTheDefaultBranch(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--initial-branch=main", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s: %v", out, err)
	}
	client := &hlclient.Client{Home: t.TempDir()}
	input := func(command string) map[string]any { return map[string]any{"command": command} }
	t.Setenv("HANDLINE_RUNNER_HL", "hl")
	if got := landGuard(client, "worker", "Bash", input("git push origin HEAD:main"), dir); got == "" {
		t.Fatal("the disconnected runner could push to the default branch")
	}
	if got := landGuard(client, "worker", "Bash", input("git push origin HEAD:refs/handline/claim"), dir); got != "" {
		t.Fatalf("a non-default ref was refused: %s", got)
	}
	t.Setenv("HANDLINE_RUNNER_HL", "")
	if got := landGuard(client, "worker", "Bash", input("git push origin HEAD:main"), dir); got != "" {
		t.Fatalf("the main computer changed behavior: %s", got)
	}
}
