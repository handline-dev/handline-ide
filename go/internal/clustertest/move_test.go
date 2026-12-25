package clustertest

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// workspace.move runs over the real link: the master holds the project, packs its folder and a worktree with an uncommitted change, and
// the runner is asked to unpack it. Both daemons share this machine's disk, so the runner finds the paths taken and refuses before
// anything is written: the project stays on the master, whole. (The copy arriving on a disk of its own is projectdir's replay test.)
func TestAMoveRunsOverTheLinkAndARefusalLeavesTheProjectWhereItWas(t *testing.T) {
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
	repo := filepath.Join(root, "shop")
	wt := repo + ".worktrees.noindex/bob-1"
	run := func(dir string, args ...string) { t.Helper(); gitIn(t, dir, args...) }
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(repo, "init", "-q", "-b", "main")
	run(repo, "add", "-A")
	run(repo, "commit", "-q", "-m", "first")
	run(repo, "worktree", "add", "-q", "-b", "bob", wt)
	if err := os.WriteFile(filepath.Join(wt, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	master := joined.NodeIDOf(c.Master.Home)
	if _, err := q.Exec("INSERT INTO workspaces(name, folder, created_at, machine) VALUES('shop', ?, 1, ?)", repo, master); err != nil {
		t.Fatal(err)
	}
	runner := joined.NodeIDOf(c.Runners[0].Home)
	moving := func() bool {
		t.Helper()
		got, err := c.Master.Call("workspaces.list", nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range got["workspaces"].([]any) {
			if _, has := w.(map[string]any)["moving"]; has {
				return true
			}
		}
		return false
	}
	if moving() {
		t.Fatal("workspaces.list says a move is under way before one began")
	}
	_, err = c.Master.Call("workspace.move", map[string]any{"workspace": "shop", "machine": runner, "wait": true, "request_id": "move-1"})
	if err == nil || !strings.Contains(err.Error(), "cannot take it") || !strings.Contains(err.Error(), repo+" is there already") {
		t.Fatalf("err %v", err)
	}
	if moving() {
		t.Fatal("workspaces.list still says a move is under way after it was refused")
	}
	var machine string
	if err := q.QueryRow("SELECT machine FROM workspaces WHERE name = 'shop'").Scan(&machine); err != nil || machine != master {
		t.Fatalf("machine %q %v", machine, err)
	}
	if b, _ := os.ReadFile(filepath.Join(wt, "a.txt")); string(b) != "changed\n" {
		t.Fatal("the worktree's change was touched")
	}
	if staged, _ := filepath.Glob(filepath.Join(root, ".shop.moving-*")); len(staged) != 0 {
		t.Fatalf("staging left: %v", staged)
	}
}

// gitIn runs git in dir as a test's author, failing t on an error.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=user@example.com", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=user@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
