package clustertest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/joined"
)

// The fake agent stays in one turn while it finishes two tasks.
const twoFinishesCLI = `#!/bin/sh
[ "$1" = --version ] && { echo "2.1.0 (Claude Code)"; exit 0; }
[ -n "$HANDLINE_AGENT" ] || exit 1
root='%s'
hl='%s'
transcript="$root/$HANDLINE_AGENT.jsonl"
: > "$transcript"
mkdir -p "$CLAUDE_CONFIG_DIR/sessions"
printf '{"cwd":"%%s","sessionId":"s-%%s","status":"busy","updatedAt":1}\n' "$PWD" "$HANDLINE_AGENT" > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
printf '{"session_id":"s-%%s","transcript_path":"%%s"}\n' "$HANDLINE_AGENT" "$transcript" | "$hl" hook UserPromptSubmit
touch "$root/agent-ready"
while [ ! -f "$root/start-first" ]; do sleep 0.1; done
read -r first < "$root/first-task"
read -r second < "$root/second-task"
"$hl" task start "T$first" > "$root/first-start" 2>&1
while [ ! -f "$root/finish-first" ]; do sleep 0.1; done
"$hl" task done "T$first" 'first finished' > "$root/first-result" 2>&1
touch "$root/first-attempted"
while [ ! -f "$root/finish-second" ]; do sleep 0.1; done
"$hl" task done "T$second" 'second finished' > "$root/second-result" 2>&1
touch "$root/second-attempted"
while [ ! -f "$root/retry-second" ]; do sleep 0.1; done
"$hl" task done "T$second" 'second finished' > "$root/retry-result" 2>&1
touch "$root/second-retried"
exec cat > /dev/null
`

func TestRunnerFinishesItsNextUnannouncedTaskInTheSameTurn(t *testing.T) {
	c, board, root, repo := chatRowsCluster(t)
	runner := c.Runners[0]
	remoteNode, mainNode := joined.NodeIDOf(runner.Home), joined.NodeIDOf(c.Master.Home)
	put(t, filepath.Join(root, "claude"), fmt.Sprintf(twoFinishesCLI, root, filepath.Join(Build(t), "hl")), 0o755)
	waitFor(t, "the runner account", func() bool {
		var n int
		return board.QueryRow("SELECT COUNT(*) FROM accounts WHERE name = 'main'").Scan(&n) == nil && n == 1
	})
	ready := filepath.Join(root, "agent-ready")
	waitFor(t, "the agent session", func() bool {
		if _, err := os.Stat(ready); err == nil {
			return true
		}
		_, _ = c.Master.Call("session.start", map[string]any{"agent": "typist", "repo": repo, "request_id": fmt.Sprint("start-", time.Now().UnixNano())})
		return false
	})
	// The existing runner session works for a workspace whose repository is held on the main computer.
	if _, err := board.Exec("UPDATE workspaces SET machine = ? WHERE id = 90", mainNode); err != nil {
		t.Fatal(err)
	}
	folders, err := json.Marshal(map[string]string{repo: repo})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := board.Exec("INSERT OR REPLACE INTO workspace_copies(workspace, node, folders, copied_at) VALUES(90, ?, ?, 1)", remoteNode, string(folders)); err != nil {
		t.Fatal(err)
	}
	newTask := func(title, request string) string {
		t.Helper()
		task, err := c.Master.Call("task.new", map[string]any{"owner": "typist", "title": title, "request_id": request})
		if err != nil || task["task"] == nil {
			t.Fatalf("new task: %v %v", task, err)
		}
		return fmt.Sprint(task["task"])
	}
	first, second := newTask("first", "first-task"), newTask("second", "second-task")
	put(t, filepath.Join(root, "first-task"), first+"\n", 0o600)
	put(t, filepath.Join(root, "second-task"), second+"\n", 0o600)
	put(t, filepath.Join(root, "start-first"), "", 0o600)
	waitFor(t, "the first start", func() bool {
		_, err := os.Stat(filepath.Join(root, "first-start"))
		return err == nil
	})
	waitFor(t, "the first task's copy", func() bool {
		var sha string
		return board.QueryRow("SELECT COALESCE(sha, '') FROM task_refs WHERE task = ? AND claim = 0", first).Scan(&sha) == nil && sha != ""
	})
	// The start went through the runner, which learned it before the agent went on: what it reads now is reported as that start's.
	waitFor(t, "the commit reported under the first start", func() bool {
		var sha string
		if board.QueryRow("SELECT sha FROM task_refs WHERE task = ? AND claim = 0", first).Scan(&sha) != nil {
			return false
		}
		id, err := strconv.ParseInt(first, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		reported, err := workrefs.ReportedSinceStart(board, "a91", id, sha)
		return err == nil && reported
	})
	put(t, filepath.Join(root, "finish-first"), "", 0o600)
	waitFor(t, "the first finish attempt", func() bool {
		_, err := os.Stat(filepath.Join(root, "first-attempted"))
		return err == nil
	})
	var firstEvidence string
	if err := board.QueryRow("SELECT COALESCE(done_evidence, '') FROM tasks WHERE id = ?", first).Scan(&firstEvidence); err != nil || firstEvidence != "first finished" {
		result, _ := os.ReadFile(filepath.Join(root, "first-result"))
		t.Fatalf("first finish: %q %v, output %s", firstEvidence, err, result)
	}
	waitFor(t, "the next task current", func() bool {
		state, _ := db.GetAgentState(board, "a91")
		return state != nil && fmt.Sprint(state.CurrentTask.Int64) == second
	})
	var starts, requestID int64
	if err := board.QueryRow("SELECT COUNT(*) FROM events WHERE kind IN ('task_start', 'task_begin') AND json_extract(payload, '$.task_id') = CAST(? AS INTEGER)", second).Scan(&starts); err != nil || starts != 0 {
		t.Fatalf("the next task already started: %d %v", starts, err)
	}
	if err := board.QueryRow("SELECT request_id FROM task_requests WHERE task_id = ? ORDER BY request_id LIMIT 1", second).Scan(&requestID); err != nil {
		t.Fatal(err)
	}
	people := personStore(t, c, "p1")
	var delivered int
	if err := people.QueryRow("SELECT COUNT(*) FROM requests WHERE id = ? AND delivered_at IS NOT NULL", requestID).Scan(&delivered); err != nil || delivered != 0 {
		t.Fatalf("the next task was already delivered: %d %v", delivered, err)
	}
	put(t, filepath.Join(root, "finish-second"), "", 0o600)
	waitFor(t, "the second finish attempt", func() bool {
		_, err := os.Stat(filepath.Join(root, "second-attempted"))
		return err == nil
	})
	result, _ := os.ReadFile(filepath.Join(root, "second-result"))
	if !strings.Contains(string(result), "try again in a minute") {
		t.Fatalf("first attempt: %s", result)
	}
	if err := board.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'task_start' AND json_extract(payload, '$.task_id') = CAST(? AS INTEGER)", second).Scan(&starts); err != nil || starts != 1 {
		t.Fatalf("the attempt did not record the task start: %d %v", starts, err)
	}
	waitFor(t, "the second task's copy", func() bool {
		var sha string
		return board.QueryRow("SELECT COALESCE(sha, '') FROM task_refs WHERE task = ? AND claim = 0", second).Scan(&sha) == nil && sha != ""
	})
	put(t, filepath.Join(root, "retry-second"), "", 0o600)
	waitFor(t, "the second finish retry", func() bool {
		_, err := os.Stat(filepath.Join(root, "second-retried"))
		return err == nil
	})
	var evidence string
	if err := board.QueryRow("SELECT COALESCE(done_evidence, '') FROM tasks WHERE id = ?", second).Scan(&evidence); err != nil || evidence != "second finished" {
		result, _ := os.ReadFile(filepath.Join(root, "retry-result"))
		t.Fatalf("second finish: %q %v, output %s", evidence, err, result)
	}
	var pending int
	if err := people.QueryRow("SELECT COUNT(*) FROM requests WHERE id = ? AND state = 'queued'", requestID).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("finished task still has %d queued messages: %v", pending, err)
	}
}
