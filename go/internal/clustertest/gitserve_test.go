package clustertest

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/handline/handline/go/internal/cluster"
)

// serveRepo makes a repository named name under root with one commit on main, serves it over git:// on 127.0.0.1 until the test ends,
// and returns its address. The daemons refuse a file path as a workspace's origin.
func serveRepo(t *testing.T, root, name string) string {
	t.Helper()
	served := filepath.Join(root, "served")
	bare := filepath.Join(served, name+".git")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", bare)
	src := filepath.Join(root, "src-"+name)
	gitIn(t, root, "clone", "-q", bare, src)
	gitIn(t, src, "commit", "-q", "--allow-empty", "-m", "first")
	gitIn(t, src, "push", "-q", "origin", "HEAD:main")
	port, err := cluster.FreePort()
	if err != nil {
		t.Fatal(err)
	}
	daemon := exec.Command("git", "daemon", "--export-all", "--reuseaddr", "--listen=127.0.0.1", fmt.Sprintf("--port=%d", port),
		"--base-path="+served, served)
	daemon.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // git runs git-daemon beneath it: the whole group is stopped
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-daemon.Process.Pid, syscall.SIGKILL); _ = daemon.Wait() })
	return fmt.Sprintf("git://127.0.0.1:%d/%s.git", port, name)
}
