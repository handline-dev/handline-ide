package cluster

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStopWaitsForTerminalShellExit(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh is unavailable")
	}
	root := t.TempDir()
	node := &Node{Home: filepath.Join(root, "node"), o: Opts{Root: root}}
	if err := os.MkdirAll(node.UserHome(), 0o700); err != nil {
		t.Fatal(err)
	}
	script := `trap 'sleep 0.3; printf done > "$HOME/shell-exited"; exit' HUP; printf ready > "$HOME/shell-ready"; while :; do sleep 1; done`
	cmd := exec.Command("tmux", "-L", node.tmux(), "new-session", "-d", "-s", "test", "/bin/zsh", "-c", script)
	cmd.Env = append(os.Environ(), "HOME="+node.UserHome())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("start terminal: %s %v", out, err)
	}
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", node.tmux(), "kill-server").Run() })
	ready := filepath.Join(node.UserHome(), "shell-ready")
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("terminal shell did not start")
		}
	}
	if err := node.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(node.UserHome(), "shell-exited")); err != nil {
		t.Fatalf("Stop returned before terminal shell exited: %v", err)
	}
}

func TestStopReportsTerminalServerFailure(t *testing.T) {
	root := t.TempDir()
	stub := filepath.Join(root, "tmux")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf 'permission denied\\n' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	node := &Node{Home: filepath.Join(root, "node"), o: Opts{Root: root}}
	if err := node.Stop(); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("terminal failure was not reported: %v", err)
	}
}

func TestTerminalProcessReadFailureIsNotAnExit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := terminalIdentities([]string{"1"}); err == nil {
		t.Fatal("an unreadable process list was treated as an exited shell")
	}
}

func TestTerminalProcessErrorsAreNotAnExit(t *testing.T) {
	root := t.TempDir()
	stub := filepath.Join(root, "ps")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf 'bad arguments\\n' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	if _, err := terminalIdentities([]string{"123"}); err == nil {
		t.Fatal("ps rejected its arguments but was treated as no process")
	}
}

func TestMalformedLivePaneIsNotIgnored(t *testing.T) {
	root := t.TempDir()
	stub := filepath.Join(root, "tmux")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '0 invalid\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	node := &Node{Home: filepath.Join(root, "node"), o: Opts{Root: root}}
	if _, err := node.terminalProcesses(); err == nil {
		t.Fatal("a malformed live pane was treated as no process")
	}
}
