package clustertest

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

// workspace.move off a runner that is stopped, once it has been offline a minute: the master clones the project from the remote the runner last said it has (a git
// daemon here), sets the workspace's machine and takes back the session it had there, with no wait on its turn.
func TestAMoveOffAStoppedRunnerClonesTheRemoteAndTakesItsSessionsBack(t *testing.T) {
	t.Parallel()
	stub := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := Start(t, Opts{Flags: []string{"-claude", stub}})
	root, err := os.MkdirTemp("", "hlmove")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	root, _ = filepath.EvalSymlinks(root)
	git := func(dir string, args ...string) { t.Helper(); gitIn(t, dir, args...) }
	served := filepath.Join(root, "served")
	git(root, "init", "-q", "--bare", "-b", "main", filepath.Join(served, "shop.git"))
	src := filepath.Join(root, "src")
	git(root, "clone", "-q", filepath.Join(served, "shop.git"), src)
	git(src, "commit", "-q", "--allow-empty", "-m", "first")
	git(src, "push", "-q", "origin", "HEAD:main")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	daemon := exec.Command("git", "daemon", "--export-all", "--reuseaddr", "--listen=127.0.0.1", fmt.Sprintf("--port=%d", port),
		"--base-path="+served, served)
	daemon.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // git runs git-daemon beneath it: the whole group is stopped
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Kill(-daemon.Process.Pid, syscall.SIGKILL); _ = daemon.Wait() }()

	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	master, runner := joined.NodeIDOf(c.Master.Home), joined.NodeIDOf(c.Runners[0].Home)
	folder := filepath.Join(root, "shop")
	origins, _ := json.Marshal(map[string]string{folder: fmt.Sprintf("git://127.0.0.1:%d/shop.git", port)})
	for _, s := range []storetest.Stmt{
		storetest.Q("INSERT INTO workspaces(id, name, folder, created_at, machine, origins) VALUES(90, 'shop', ?, 1, ?, ?)", folder, runner, origins),
		storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(90, 90, 'bob', 'p1', 1)"),
		storetest.Q("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('a90', ?, '%9', 1)", runner)} {
		if _, err := q.Exec(string(s.Text), s.Args...); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if err := c.Runners[0].Stop(); err != nil {
		t.Fatal(err)
	}
	// A move off it is refused until it has been offline a minute (nodes.OfflineAfter), then goes on.
	var got map[string]any
	deadline := time.Now().Add(100 * time.Second)
	for i := 0; ; i++ {
		got, err = c.Master.Call("workspace.move", map[string]any{"workspace": "shop", "machine": master, "wait": true, "request_id": fmt.Sprintf("move-off-%d", i)})
		if err == nil || time.Now().After(deadline) || !strings.Contains(err.Error(), "offline") || strings.Contains(err.Error(), "remote") {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if said, _ := got["said"].(string); !strings.Contains(said, "from its remote") {
		t.Fatalf("said %v", got)
	}
	var machine string
	if err := q.QueryRow("SELECT machine FROM workspaces WHERE id = 90").Scan(&machine); err != nil || machine != master {
		t.Fatalf("machine %q %v", machine, err)
	}
	if out, err := exec.Command("git", "-C", folder, "log", "--format=%s", "-1").Output(); err != nil || strings.TrimSpace(string(out)) != "first" {
		t.Fatalf("the clone: %q %v", out, err)
	}
	var left int
	if err := q.QueryRow("SELECT COUNT(*) FROM node_sessions WHERE agent = 'a90'").Scan(&left); err != nil || left != 0 {
		t.Fatalf("its session on the stopped runner kept: %d %v", left, err)
	}
}
