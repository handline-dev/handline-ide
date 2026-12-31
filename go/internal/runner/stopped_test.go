package runner

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/workbundle"
)

func TestOnlyAStoppedSessionCanSnapshotItsEdits(t *testing.T) {
	isolate(t)
	_, src := origin(t)
	head := gitT(t, "-C", src, "rev-parse", "HEAD")
	r, err := Start(Config{Home: t.TempDir(), Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": src, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"agent": "bob", "head": head, "task": json.Number("1"), "claim": json.Number("0")}
	if _, err := r.serve("runner.work.edits", params); err == nil {
		t.Fatal("snapshotted a running session")
	}
	if err := os.WriteFile(filepath.Join(src, "new-file"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.serve("runner.stop", map[string]any{"agent": "bob", "handle": "%1"}); err != nil {
		t.Fatal(err)
	}
	answer, err := r.serve("runner.work.edits", params)
	if err != nil {
		t.Fatal(err)
	}
	sha, _ := answer.(map[string]any)["sha"].(string)
	if !workbundle.ObjectName(sha) {
		t.Fatalf("snapshot %q", sha)
	}
	got, err := r.serve("runner.work.pull", map[string]any{"agent": "bob", "exact": sha, "task": json.Number("1"), "claim": json.Number("0")})
	if err != nil || got.(workbundle.Answer).SHA != sha {
		t.Fatalf("snapshot pull %+v: %v", got, err)
	}
	if out, err := exec.Command("git", "-C", src, "show-ref", "--verify", "--quiet", workbundle.ExportRef(1, 0)).CombinedOutput(); err == nil {
		t.Fatalf("export ref remains: %s", out)
	}
}

// After runner.stop the stopped session's folder is still copied from, across a restart of the runner, until a session is opened for
// the agent again or the folder is released.
func TestAStoppedSessionsFolderIsPulledUntilItIsReleasedOrOpenedAgain(t *testing.T) {
	isolate(t)
	_, src := origin(t)
	home := t.TempDir()
	start := func() *Runner {
		r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
		return r
	}
	r := start()
	call := func(method string, p map[string]any) any {
		t.Helper()
		got, err := r.serve(method, p)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		return got
	}
	open := func(folder string) {
		t.Helper()
		call("runner.terminal.open", map[string]any{"agent": "bob", "folder": folder, "command": "claude"})
	}
	stop := func() {
		t.Helper()
		call("runner.stop", map[string]any{"agent": "bob", "handle": "%1"})
	}
	pulled := func() string {
		got, err := r.serve("runner.work.pull", map[string]any{"agent": "bob"})
		if err != nil {
			return ""
		}
		return got.(workbundle.Answer).SHA
	}
	head := gitT(t, "-C", src, "rev-parse", "HEAD")

	open(src)
	r.mu.Lock()
	reported := r.sessions["bob"]
	r.mu.Unlock()
	if reported.Committed != head || reported.Repo == "" {
		t.Fatalf("open did not report the base commit and repository: %+v", reported)
	}
	stop()
	if got := pulled(); got != head {
		t.Fatalf("after a stop: %q, want %s", got, head)
	}
	if r.holds("bob") {
		t.Fatal("a stopped session counts as one")
	}
	r.Close()
	r = start()
	if got := pulled(); got != head || r.holds("bob") {
		t.Fatalf("after a restart: %q, want %s; session %v", got, head, r.holds("bob"))
	}
	// A build from before these records reads one as a session: rescued and in no terminal, it is only forgotten.
	if b, _ := os.ReadFile(StateFile(home)); !strings.Contains(string(b), `"bob":{"handle":"","pid":0,"folder":"`+src+`","rescued":true,"stopped":true}`) {
		t.Fatalf("runner.json: %s", b)
	}
	call("runner.work.release", map[string]any{"agent": "bob"})
	r.Close()
	r = start()
	if got := pulled(); got != "" {
		t.Fatalf("after a release: %q", got)
	}
	call("runner.work.release", map[string]any{"agent": "nobody"})

	open(src)
	stop()
	open(src)
	r.Close()
	r = start()
	r.mu.Lock()
	_, kept := r.ended["bob"]
	r.mu.Unlock()
	if kept {
		t.Fatal("an open left the folder stopped before it")
	}
}

func TestExactWorkPullServesTheRecordedCommitAfterTheSessionMovesOn(t *testing.T) {
	isolate(t)
	_, src := origin(t)
	old := gitT(t, "-C", src, "rev-parse", "HEAD")
	gitT(t, "-C", src, "commit", "-q", "--allow-empty", "-m", "other work")
	r, err := Start(Config{Home: t.TempDir(), Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": src, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.serve("runner.work.pull", map[string]any{"agent": "bob", "exact": old, "task": json.Number("1"), "claim": json.Number("0")})
	if err != nil || got.(workbundle.Answer).SHA != old {
		t.Fatalf("exact pull %+v: %v", got, err)
	}
	if out, err := exec.Command("git", "-C", src, "show-ref", "--verify", "--quiet", workbundle.ExportRef(1, 0)).CombinedOutput(); err == nil {
		t.Fatalf("temporary export ref remains: %s", out)
	}
}
