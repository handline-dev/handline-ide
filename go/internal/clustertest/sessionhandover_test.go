package clustertest

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/workhook"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

func sessionGitOutput(folder string, args ...string) string {
	output, _ := exec.Command("git", append([]string{"-C", folder}, args...)...).Output()
	return string(output)
}

func seedHandoverSession(t *testing.T, q *sql.DB, repo, home, pane, folder string) {
	t.Helper()
	for _, statement := range []struct {
		sql  sqltext.SQL
		args []any
	}{
		{"INSERT INTO workspaces(id, name, folder, created_at) VALUES(91, 'work', ?, 1)", []any{repo}},
		{"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(91, 91, 'worker', 'p1', 1)", nil},
		{"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at, device) VALUES(91, 'work', 'a91', 'p1', 1, 'p1', 1, ?)", []any{joined.NodeIDOf(home)}},
		{"INSERT INTO agent_state(agent, state, updated, terminal, worktree, current_task) VALUES('a91', 'IDLE', 1, ?, ?, 91) ON CONFLICT(agent) DO UPDATE SET terminal=excluded.terminal, worktree=excluded.worktree, current_task=excluded.current_task, closed_at=NULL", []any{pane, folder}},
		{"INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'a91', 'task_begin', '{\"task_id\":91}')", nil},
	} {
		if _, err := q.Exec(string(statement.sql), statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	folders, err := json.Marshal(map[string]string{repo: repo})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO workspace_copies(workspace, node, folders, copied_at) VALUES(91, ?, ?, 1)", joined.NodeIDOf(home), string(folders)); err != nil {
		t.Fatal(err)
	}
}

func waitHandoverCommit(t *testing.T, q, board *sql.DB, home, sha string) {
	t.Helper()
	var copied, reported, current, placed string
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		_ = board.QueryRow("SELECT COALESCE(sha, ''), COALESCE(reported_sha, '') FROM task_refs WHERE task=91 AND claim=0").Scan(&copied, &reported)
		_ = board.QueryRow("SELECT COALESCE(current_task, '') FROM agent_state WHERE agent='a91'").Scan(&current)
		_ = board.QueryRow("SELECT handle FROM node_sessions WHERE agent='a91'").Scan(&placed)
		if reported == sha && copied == sha {
			return
		}
	}
	state, _ := os.ReadFile(runner.StateFile(home))
	var oldTerminal string
	var closed int64
	oldErr := q.QueryRow("SELECT COALESCE(terminal, ''), COALESCE(closed_at, 0) FROM agent_state WHERE agent='a91'").Scan(&oldTerminal, &closed)
	t.Fatalf("commit %s: copied %s reported %s current %s placed %s; sessions %s; old terminal %s closed %d (%v)", sha, copied, reported, current, placed, state, oldTerminal, closed, oldErr)
}

func TestFormerMainKeepsAnOpenSessionsWorkAfterHandover(t *testing.T) {
	c := Start(t, Opts{Flags: []string{"-claude", "/bin/true"}})
	t.Setenv("HANDLINE_TEST_ROOT", c.Master.UserHome())
	sum := sha256.Sum256([]byte(paths.Resolved(c.Master.Home)))
	t.Setenv("HANDLINE_TMUX_SOCKET", fmt.Sprintf("handline-cluster-%x", sum[:4]))
	next := c.Runners[0]
	share(t, c.Master, next)
	nextID := joined.NodeIDOf(next.Home)
	waitFor(t, "the board copy", func() bool { r := row(c.Master, nextID); return r != nil && r["copy"] != nil })
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, folder := filepath.Join(root, "repo"), filepath.Join(root, "work")
	if err := os.Mkdir(repo, 0755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "config", "user.name", "Test")
	gitIn(t, repo, "config", "user.email", "test@localhost")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "worker", folder)
	base := strings.TrimSpace(sessionGitOutput(folder, "rev-parse", "HEAD"))
	gitIn(t, repo, "config", "extensions.worktreeConfig", "true")
	gitIn(t, folder, "config", "--worktree", "core.hooksPath", workhook.HooksDir(c.Master.Home))
	host := agenthost.Tmux(c.Master.Home)
	pane, why := host.(term.Host).CreateTerminal("export HANDLINE_HOME="+workhook.ShellQuote(c.Master.Home), folder, "worker", "a91")
	if pane == "" {
		t.Fatal(why)
	}
	const forceClose = true
	t.Cleanup(func() { host.(term.Host).CloseTerminal(pane, forceClose) })
	pid := host.(interface{ PanePid(string) int }).PanePid(pane)
	if pid == 0 || !sessiontoken.New(c.Master.Home).Record("a91", pid) {
		t.Fatal("session proof not recorded")
	}
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	seedHandoverSession(t, q, repo, c.Master.Home, pane, folder)
	if _, err := q.Exec("UPDATE workspaces SET machine = ? WHERE id = 91", joined.NodeIDOf(c.Master.Home)); err != nil {
		t.Fatal(err)
	}
	if out, err := next.Hl("node", "promote"); err != nil || !strings.Contains(out, "handed over") {
		t.Fatalf("promote: %s %v", out, err)
	}
	waitFor(t, "the former main linked as a runner", func() bool { r := row(next, joined.NodeIDOf(c.Master.Home)); return r != nil && r["online"] == true })
	state, err := os.ReadFile(runner.StateFile(c.Master.Home))
	if err != nil || !strings.Contains(string(state), `"a91"`) {
		var terminal string
		var closed int64
		oldErr := q.QueryRow("SELECT COALESCE(terminal, ''), COALESCE(closed_at, 0) FROM agent_state WHERE agent='a91'").Scan(&terminal, &closed)
		t.Fatalf("runner sessions %s (%v); old terminal %s closed %d (%v)", state, err, terminal, closed, oldErr)
	}
	newBoard, err := sql.Open("sqlite", "file:"+paths.DBFile(next.Home)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer newBoard.Close()
	// The test devices share this filesystem, so the promoted machine already has this workspace.
	folders, err := json.Marshal(map[string]string{repo: repo})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newBoard.Exec("INSERT INTO workspace_copies(workspace, node, folders, copied_at) VALUES(91, ?, ?, 1)", nextID, string(folders)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the existing commit reported", func() bool {
		var reported string
		return newBoard.QueryRow("SELECT reported_sha FROM task_refs WHERE task=91 AND claim=0").Scan(&reported) == nil && reported == base
	})
	const enter = true
	if ok, why := host.Send(pane, "git commit -q --allow-empty -m later", enter); !ok {
		t.Fatal(why)
	}
	waitFor(t, "the commit", func() bool { return strings.TrimSpace(sessionGitOutput(folder, "log", "-1", "--format=%s")) == "later" })
	sha := strings.TrimSpace(sessionGitOutput(folder, "rev-parse", "HEAD"))
	waitHandoverCommit(t, q, newBoard, c.Master.Home, sha)
	oldNote := paths.HandoffNoteFile(c.Master.Home, "a91", 12)
	if err := os.MkdirAll(filepath.Dir(oldNote), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldNote, []byte("handoff from the old main"), 0644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the handoff note", func() bool {
		data, _ := os.ReadFile(paths.HandoffNoteFile(next.Home, "a91", 12))
		return string(data) == "handoff from the old main"
	})
	if err := c.Master.Kill(); err != nil {
		t.Fatal(err)
	}
	oldID := joined.NodeIDOf(c.Master.Home)
	waitFor(t, "the old machine offline", func() bool {
		r := row(next, oldID)
		return r != nil && r["online"] == false
	})
	var moveErr error
	for end := time.Now().Add(MoveWait); ; time.Sleep(PollEvery) {
		_, moveErr = next.Call("task.move", map[string]any{"task": 91, "from": oldID, "to": nextID, "request_id": "move-after-handover"})
		if moveErr == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("offline task move: %v", moveErr)
		}
	}
	waitFor(t, "the task moved", func() bool {
		var device string
		if newBoard.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id=91").Scan(&device) == nil && device == nextID {
			return true
		}
		var state, said string
		if newBoard.QueryRow("SELECT state, said FROM actions WHERE kind='task_move' AND request_id='move-after-handover'").Scan(&state, &said) == nil && state == "failed" {
			t.Fatalf("task move failed: %s", said)
		}
		return false
	})
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the unplaced session to stop", func() bool {
		return !host.ListTerminals()[pane]
	})
}
