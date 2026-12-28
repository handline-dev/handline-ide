package clustertest

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
)

// lease.run over the real link: the master sends its worktree, an uncommitted change in it, to the runner, the command's output streams
// back to the caller, its changed file comes back into the worktree and the run is kept against the hl use call that ran it; a runner
// that goes away mid-run answers home.
func TestALentRunGoesOverTheLinkAndComesBackOrGoesHomeWhenTheRunnerGoes(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	q := board(t, c)
	for _, s := range []sqltext.SQL{"INSERT INTO workspaces(id, name, folder, created_at) VALUES(91, 'shop', '/nowhere/shop', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(91, 91, 'bob', 'p1', 1)"} {
		if _, err := q.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
	runner := joined.NodeIDOf(c.Runners[0].Home)
	waitFor(t, "runner online", func() bool { r := row(c.Master, runner); return r != nil && r["online"] == true })
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "config", "user.name", "Test")
	gitIn(t, repo, "config", "user.email", "test@example.invalid")
	put(t, filepath.Join(repo, "gen.sh"), "test ! -e .env || exit 9\ncat a.txt draft.go\necho made > out.txt\necho warn >&2\nexit 3\n", 0o644)
	put(t, filepath.Join(repo, "a.txt"), "a\n", 0o644)
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "first")
	put(t, filepath.Join(repo, "a.txt"), "uncommitted\n", 0o644)
	put(t, filepath.Join(repo, ".env"), "test-only value\n", 0o644)
	put(t, filepath.Join(repo, "draft.go"), "package draft\n", 0o644)
	if _, err := q.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES('a91', 'IDLE', 1, ?)", repo); err != nil { // bob's own worktree
		t.Fatal(err)
	}

	heard := make(chan struct{}, 1) // the run's first output: its command is running on the runner
	run := func(argv ...any) (map[string]any, string, error) {
		var mu sync.Mutex
		var out strings.Builder
		got, err := c.Master.Client().CallNotified("lease.run", map[string]any{"agent": "bob", "on": runner, "dir": repo, "argv": argv},
			func(method string, p map[string]any) {
				b, _ := base64.StdEncoding.DecodeString(p["data"].(string))
				mu.Lock()
				out.Write(b)
				mu.Unlock()
				select {
				case heard <- struct{}{}:
				default:
				}
			})
		mu.Lock()
		defer mu.Unlock()
		return got, out.String(), err
	}
	// One assistant message with two hl use calls: both are in the transcript, and both hooks have run, before the first run starts.
	for i, call := range [][2]string{{"u1", "hl use heavy -- sh gen.sh"}, {"u2", "hl use heavy -- pnpm test"}} {
		body := `{"tool_use":{"id":"` + call[0] + `","tool":"Bash","input":{"command":"` + call[1] + `"}}}`
		if _, err := personStore(t, c, "p1").Exec("INSERT INTO transcript_events(agent, seq, at, kind, item, body) VALUES('a91', ?, 1, 'tool_use', NULL, ?)", i+1, body); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Master.Client().Call("lease.call", map[string]any{"agent": "bob", "use": call[0], "command": call[1]}); err != nil {
			t.Fatal(err)
		}
	}
	got, out, err := run("sh", "gen.sh")
	if err != nil || got["exit"] != float64(3) || got["files"] != float64(1) || got["home"] != nil {
		t.Fatalf("%v %v", got, err)
	}
	if !strings.HasPrefix(out, "hl use: left out private untracked files: \".env\"\n") ||
		!strings.Contains(out, "uncommitted\npackage draft\n") || !strings.Contains(out, "warn\n") || strings.Contains(out, "test-only value") {
		t.Fatalf("output %q", out)
	}
	if b, _ := os.ReadFile(filepath.Join(repo, "out.txt")); string(b) != "made\n" {
		t.Fatalf("out.txt %q", b)
	}
	var kept int
	if err := q.QueryRow("SELECT count(*) FROM events WHERE kind = 'lent_run' AND json_extract(payload, '$.node') = ? AND json_extract(payload, '$.exit') = 3 "+
		"AND json_extract(payload, '$.use') = 'u1'", runner).Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("kept %d %v", kept, err)
	}

	_, err = c.Master.Client().CallNotified("lease.run", map[string]any{"agent": "bob", "on": "nowhere", "dir": repo, "argv": []any{"true"}},
		func(string, map[string]any) {})
	if err == nil || !strings.Contains(err.Error(), `no machine of the cluster is named "nowhere"; it has "`) {
		t.Fatalf("a machine the cluster lacks: %v", err)
	}

	<-heard // the first run's
	big := filepath.Join(repo, "oversized")
	put(t, big, "", 0o644)
	if err := os.Truncate(big, 50_000_001); err != nil {
		t.Fatal(err)
	}
	got, out, err = run("sh", "-c", "echo unexpected")
	home, _ := got["home"].(string)
	if err != nil || !strings.Contains(home, "untracked files exceed") || out != "" {
		t.Fatalf("oversized snapshot should run locally: %v %q %v", got, out, err)
	}
	if err := os.Remove(big); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ".env")); err != nil {
		t.Fatal(err)
	}
	go func() {
		<-heard
		_ = c.Runners[0].Kill()
	}()
	got, _, err = run("sh", "-c", "echo up; exec sleep 15")
	if home, _ := got["home"].(string); err != nil || !strings.Contains(home, "went away mid-run") {
		t.Fatalf("%v %v", got, err)
	}
}
