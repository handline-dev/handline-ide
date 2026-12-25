package nodes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func agentConn(key string) *rpc.Conn {
	return &rpc.Conn{Caller: rpc.Caller{Kind: "agent", Key: key, Role: "agent", Info: map[string]any{"kind": "agent", "key": key, "name": key}}}
}

// A run elsewhere reads and writes the folder it is asked in, so an agent runs only as itself and only in its own worktree or a desk it
// holds, judged by where the folder really is: another agent's worktree, the repo's own checkout and a link out of its worktree all go
// home before anything is read.
func TestARunElsewhereIsOnlyTheCallersOwnInItsOwnWorktree(t *testing.T) {
	r := registry(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{}
	for _, name := range []string{"repo", "ann", "ann/sub", "ann-beside", "cat"} {
		dirs[name] = filepath.Join(root, name)
		if err := os.MkdirAll(dirs[name], 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"ann/out": dirs["repo"], "to-ann": dirs["ann"]} {
		dirs[link] = filepath.Join(root, link)
		if err := os.Symlink(to, dirs[link]); err != nil {
			t.Fatal(err)
		}
	}
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, worktree) VALUES('ann', 'RUNNING', 1, ?), ('cat', 'RUNNING', 1, ?)",
		dirs["repo"]+"::"+dirs["ann"], dirs["cat"])
	storetest.Exec(t, r.DB, "INSERT INTO worktree_folders(path, repo, holder) VALUES(?, 'other', 'ann')", dirs["ann-beside"])

	for name, own := range map[string]string{"ann": "ann", "ann/sub": "ann", "to-ann": "ann", "ann-beside": "ann-beside"} {
		if got, err := r.ownWorktree("ann", dirs[name]); err != nil || got != dirs[own] {
			t.Errorf("%s: ann's own worktree is %q (%v), want %q", name, got, err, dirs[own])
		}
	}
	for _, name := range []string{"repo", "cat", "ann/out"} {
		if got, err := r.ownWorktree("ann", dirs[name]); err == nil {
			t.Errorf("%s is taken as ann's own worktree %q", name, got)
		}
		out := r.runOn(agentConn("ann"), "ann", "n1", "box", dirs[name], []string{"true"})
		if home, _ := out["home"].(string); !strings.Contains(home, "nothing runs outside the session's own worktree") {
			t.Errorf("%s: a run there answered %v", name, out)
		}
	}
	if out := r.runOn(agentConn("ann"), "ann", "n1", "box", dirs["ann"], []string{"true"}); !strings.Contains(out["home"].(string), "outside a git worktree") {
		t.Errorf("a run in ann's own worktree, no git checkout, answered %v", out)
	}
	if _, err := r.ownWorktree("nobody", dirs["ann"]); err == nil {
		t.Error("an agent with no worktree on record runs in ann's")
	}

	_, err = r.leaseRun(agentConn("cat"), map[string]any{"agent": "ann", "on": "n1", "dir": dirs["ann"], "argv": []any{"true"}})
	var refused *rpc.Error
	if !errors.As(err, &refused) || refused.Data["gate"] != "not_self" {
		t.Errorf("cat ran as ann: %v", err)
	}
}

// A folder is under itself and what is inside it, never under one that only starts with its name.
func TestUnderIsTheFolderItselfOrInsideIt(t *testing.T) {
	for _, c := range []struct {
		path, dir string
		want      bool
	}{
		{"/w/ann", "/w/ann", true}, {"/w/ann/sub", "/w/ann", true}, {"/w", "/w/ann", false}, {"/w/ann-2", "/w/ann", false},
		{"/w/..ann", "/w", true}, {"/x", "/w/ann", false},
	} {
		if got := projectdir.Within(c.path, c.dir); got != c.want {
			t.Errorf("projectdir.Within(%q, %q) = %v", c.path, c.dir, got)
		}
	}
}
