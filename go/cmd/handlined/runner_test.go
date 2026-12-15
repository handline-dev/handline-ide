package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

// A machine with no claude program still reads the usage of its Codex accounts, which codex keeps in its own files.
func TestARunnerWithNoClaudeReadsItsCodexUsage(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	acct := filepath.Join(paths.AccountsDir(home), paths.Unregistered, "cx")
	day := filepath.Join(acct, ".codex", "sessions", "2026", "12", "14")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(acct, "vendor"), []byte("codex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rollout, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-wall.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(day, "rollout-x.jsonl"), rollout, 0o600); err != nil {
		t.Fatal(err)
	}
	m := runnerMeter(home, "")
	if m == nil {
		t.Fatal("no meter")
	}
	if r, refused := m.Read(t.Context(), "cx"); r == nil || refused || len(r.Windows) != 2 {
		t.Fatalf("%+v %v", r, refused)
	}
}
