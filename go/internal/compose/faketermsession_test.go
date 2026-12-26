//go:build fakes

package compose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/fake"
)

// A fake agent started the way a launch starts it leaves the session record the daemon looks a terminal agent's session up by.
func TestAFakeAgentIsSeenAsARunningSession(t *testing.T) {
	config, worktree := t.TempDir(), t.TempDir()
	a := fake.Agent{}
	argv := append(a.LaunchArgv(a.Binary(), agent.LaunchArgs{}), a.PromptArgv("work 30")...)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = worktree
	cmd.Env = append(os.Environ(), a.ConfigDirEnv()+"="+config)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	var rec sessionRec
	var found lookup
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if rec, found = sessionIn(filepath.Join(config, "sessions"), worktree, nil); found == sessionFound {
			break
		}
	}
	if found != sessionFound || rec.Pid != cmd.Process.Pid {
		t.Fatalf("session = %+v, lookup %v, want the fake's pid %d", rec, found, cmd.Process.Pid)
	}
	for end := time.Now().Add(10 * time.Second); rec.Status != "busy" && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		rec, _ = sessionIn(filepath.Join(config, "sessions"), worktree, nil)
	}
	if rec.Status != "busy" {
		t.Fatalf("status %q during a turn, want busy", rec.Status)
	}
}
