package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// A CLI that starts with no prompt: it says its session started and then waits to be typed at.
const firstPromptCLI = `#!/bin/sh
[ "$1" = --version ] && { echo "2.1.0 (Claude Code)"; exit 0; }
[ -n "$HANDLINE_AGENT" ] || exit 1
root='%s'
mkdir -p "$CLAUDE_CONFIG_DIR/projects" "$CLAUDE_CONFIG_DIR/sessions"
printf '{"cwd":"%%s","sessionId":"session-first","status":"idle","updatedAt":1}\n' "$PWD" > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
printf '{"session_id":"session-first","transcript_path":"%%s","source":"startup"}\n' "$CLAUDE_CONFIG_DIR/projects/session.jsonl" | '%s' hook SessionStart
printf '%%s\n' '────────────────' '❯ ' '────────────────'
touch "$root/started"
while IFS= read -r line; do
    case "$line" in
        *"you own T1"*) touch "$root/told" ;;
    esac
done
`

// A session on a runner has no inbox, so its task is typed: one that was given no first prompt has had no turn, and is typed at all the
// same.
func TestATaskReachesARunnerSessionThatHasHadNoPrompt(t *testing.T) {
	t.Parallel()
	cluster, _, root, repo := chatRowsCluster(t)
	put(t, filepath.Join(root, "claude"), fmt.Sprintf(firstPromptCLI, root, filepath.Join(Build(t), "hl")), 0o755)
	attempts := 0
	waitFor(t, "the runner's session to start", func() bool {
		if _, err := os.Stat(filepath.Join(root, "started")); err == nil {
			return true
		}
		attempts++
		_, _ = cluster.Master.Call("session.start", map[string]any{"agent": "typist", "repo": repo, "request_id": fmt.Sprintf("start-%d", attempts)})
		return false
	})
	if _, err := cluster.Master.Call("task.new", map[string]any{"owner": "typist", "title": "first work", "request_id": "first-work"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the task typed into the session", func() bool {
		_, err := os.Stat(filepath.Join(root, "told"))
		return err == nil
	})
}
