// Package testgit runs git for test fixtures.
package testgit

import (
	"context"
	"fmt"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// Run commits as a test identity: a machine such as a CI runner has none configured.
func Run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out := gitrun.RunTimeout(dir, time.Minute, append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out.RC != 0 {
		t.Fatalf("git %v: %s", args, out.Stderr)
	}
	return strings.TrimSpace(out.Stdout)
}

// Serve serves the bare repositories under served over git:// on 127.0.0.1:port until the test ends, and returns the address of the one
// named name once it answers: the daemon listens only some time after it has started.
func Serve(t *testing.T, served string, port int, name string) string {
	t.Helper()
	daemon := gitrun.Command(context.Background(), "daemon", "--export-all", "--reuseaddr", "--listen=127.0.0.1", fmt.Sprintf("--port=%d", port),
		"--base-path="+served, served)
	daemon.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // git runs git-daemon beneath it: the whole group is stopped
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-daemon.Process.Pid, syscall.SIGKILL); _ = daemon.Wait() })
	url := fmt.Sprintf("git://127.0.0.1:%d/%s.git", port, name)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for gitrun.Command(ctx, "ls-remote", url).Run() != nil {
		if ctx.Err() != nil {
			t.Fatal("git daemon did not answer")
		}
		time.Sleep(100 * time.Millisecond)
	}
	return url
}
