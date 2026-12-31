package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
)

// typingCodex is a codex that names its session at its start, as codex's SessionStart hook does, draws its composer, and reports each
// line typed at it as a prompt its UserPromptSubmit hook took, whose turn ends at once (Stop). It writes every launch line and every typed line beside its folder.
const typingCodex = `#!/bin/sh
case "$1 $2" in
"--version ") echo "codex-cli 0.179.0"; exit 0 ;;
"login status") exit 0 ;;
"debug models") exit 0 ;;
esac
[ -n "$HANDLINE_AGENT" ] || exit 0
r='%s'
echo "$*" >> "$r/launch.log"
s="s-$HANDLINE_AGENT"
d="$CODEX_HOME/sessions/2026/01/01"
mkdir -p "$d"
t="$d/rollout-2026-01-01T00-00-00-$s.jsonl"
: > "$t"
hook() { printf '{"session_id":"%%s","transcript_path":"%%s","prompt":"%%s"}' "$s" "$t" "$2" | "$HANDLINE_BIN" hook "$1"; }
hook SessionStart ""
for launched; do :; done
hook UserPromptSubmit "$launched"
hook Stop ""
yes '' | head -80
printf '› Ask Codex to do anything\n\n  gpt-6 default · ? for shortcuts'
while IFS= read -r line; do
	[ -n "$line" ] || continue
	echo "$line" >> "$r/typed.log"
	hook UserPromptSubmit "$line"
	hook Stop ""
done
`

// A Codex agent whose session runs on a runner, which has its own folders and files: a message typed to it once is typed once and
// confirmed once by the prompt its hook reported, and an ordinary restart resumes the session its start hook named.
func TestACodexSessionOnARunnerTakesASecondMessageAndResumes(t *testing.T) {
	t.Parallel()
	root := skewRoot(t)
	o := onlyCLIs(t, silentCLI, "claude")
	stub := filepath.Join(filepath.Dir(o.Flags[1]), "codex")
	put(t, stub, fmt.Sprintf(typingCodex, root), 0o755)
	c := Start(t, o)
	r := c.Runners[0]
	codexLogin(t, c, r)
	node := joined.NodeIDOf(r.Home)
	agentOn(t, c, 91, "codex", node)
	q := board(t, c)
	if _, err := q.Exec("UPDATE agents SET session_mode = 'terminal' WHERE id = 91"); err != nil {
		t.Fatal(err)
	}
	var folder string
	if err := q.QueryRow("SELECT folder FROM workspaces WHERE id = 91").Scan(&folder); err != nil {
		t.Fatal(err)
	}
	gitIn(t, folder, "init", "-q", "-b", "main")
	gitIn(t, folder, "commit", "-q", "--allow-empty", "-m", "first")
	count := func(kind string) int {
		var n int
		_ = q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a91' AND kind = ?", kind).Scan(&n)
		return n
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(root, name)); return string(b) }
	startSession(t, c, "bob91", folder)
	waitFor(t, "its start and first prompt reported", func() bool { return count("SessionStart") == 1 && count("UserPromptSubmit") == 1 })
	var on string
	if err := q.QueryRow("SELECT node FROM node_sessions WHERE agent = 'a91'").Scan(&on); err != nil || on != node {
		t.Fatalf("the session is on %q, not the runner %q: %v", on, node, err)
	}

	if _, err := c.Master.Call("chat.send", map[string]any{"agent": "bob91", "body": "a second message", "request_id": "cx-second"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the message typed", func() bool { return strings.Contains(read("typed.log"), "a second message") })
	people := personStore(t, c, "p1")
	landed := func() bool {
		var at int64
		var st string
		err := people.QueryRow("SELECT state, COALESCE(landed_at, 0) FROM requests WHERE id = 1").Scan(&st, &at)
		return err == nil && st == "landed" && at > 0
	}
	waitFor(t, "the message confirmed", landed)
	time.Sleep(5 * time.Second) // long enough for a second typing or a second confirmation to show
	if typed := read("typed.log"); strings.Count(typed, "a second message") != 1 || strings.Count(typed, "\n") != 1 {
		t.Fatalf("typed at the session: %q", typed)
	}
	if !landed() || count("retyped") != 0 {
		t.Fatalf("the message is confirmed once and never owed again: landed %v, retyped %d", landed(), count("retyped"))
	}

	if _, err := c.Master.Call("session.restart", map[string]any{"agent": "bob91", "repo": folder, "request_id": "cx-restart"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the restart to resume the session", func() bool {
		return strings.Contains(read("launch.log"), "resume s-bob91")
	})
}

// startSession starts agent in folder through the master, again until the first runner heartbeat has let it.
func startSession(t *testing.T, c *cluster.Cluster, agent, folder string) {
	t.Helper()
	waitFor(t, "the session's start", func() bool {
		_, err := c.Master.Call("session.start", map[string]any{"agent": agent, "repo": folder, "request_id": fmt.Sprint(agent, "-", time.Now().UnixNano())})
		return err == nil
	})
}
