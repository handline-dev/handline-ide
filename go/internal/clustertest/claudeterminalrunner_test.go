package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/joined"
)

// typingClaude is a claude that names its session at its start, draws its composer, and reports each line typed at it as a prompt its
// UserPromptSubmit hook took, whose turn ends at once (Stop). It writes every typed line beside the test's folder.
const typingClaude = `#!/bin/sh
case "$1" in
--version) echo "2.1.0 (Claude Code)"; exit 0 ;;
esac
[ -n "$HANDLINE_AGENT" ] || exit 0
r='%s'
PATH="%s:$PATH"
s="s-$HANDLINE_AGENT"
t="$r/$s.jsonl"
: > "$t"
hook() { printf '{"session_id":"%%s","transcript_path":"%%s","prompt":"%%s"}' "$s" "$t" "$2" | hl hook "$1"; }
hook SessionStart ""
hook UserPromptSubmit "launched"
hook Stop ""
yes '' | head -80
printf '────────────\n❯ \n────────────\n  ? for shortcuts'
while IFS= read -r line; do
	[ -n "$line" ] || continue
	echo "$line" >> "$r/claude-typed.log"
	hook UserPromptSubmit "$line"
	hook Stop ""
done
`

// A Claude Terminal-mode agent whose session runs on a runner has its peer inbox socket there, out of the main computer's reach: a
// message sent to it is typed at its terminal once and confirmed once by the prompt its hook reported.
func TestAClaudeTerminalSessionOnARunnerIsTypedAtAndConfirmed(t *testing.T) {
	t.Parallel()
	root := skewRoot(t)
	o := onlyCLIs(t, silentCLI, "claude")
	put(t, o.Flags[1], fmt.Sprintf(typingClaude, root, Build(t)), 0o755)
	c := Start(t, o)
	r := c.Runners[0]
	node := joined.NodeIDOf(r.Home)
	if _, err := c.Master.Call("account.add", map[string]any{"account": "cl", "vendor": "claude", "request_id": "cl-add"}); err != nil {
		t.Fatal(err)
	}
	loginFolder, err := team.NewLoginFolder(board(t, c), node, "cl")
	if err != nil || loginFolder == "" {
		t.Fatalf("no login folder for cl: %q %v", loginFolder, err)
	}
	login(t, r, loginFolder, "claude")
	agentOn(t, c, 92, "claude", node)
	q := board(t, c)
	if _, err := q.Exec("UPDATE agents SET session_mode = 'terminal' WHERE id = 92"); err != nil {
		t.Fatal(err)
	}
	var folder string
	if err := q.QueryRow("SELECT folder FROM workspaces WHERE id = 92").Scan(&folder); err != nil {
		t.Fatal(err)
	}
	gitIn(t, folder, "init", "-q", "-b", "main")
	gitIn(t, folder, "commit", "-q", "--allow-empty", "-m", "first")
	waitFor(t, "the session's start", func() bool {
		_, err := c.Master.Call("session.start", map[string]any{"agent": "bob92", "repo": folder, "request_id": fmt.Sprint("cl-", time.Now().UnixNano())})
		if err != nil {
			t.Log(err)
		}
		return err == nil
	})
	waitFor(t, "its start and first prompt reported", func() bool {
		var n int
		_ = q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a92' AND kind = 'UserPromptSubmit'").Scan(&n)
		return n == 1
	})
	time.Sleep(3 * time.Second) // its composer is drawn after its last hook
	if _, err := c.Master.Call("chat.send", map[string]any{"agent": "bob92", "body": "a message", "request_id": "cl-msg"}); err != nil {
		t.Fatal(err)
	}
	read := func() string { b, _ := os.ReadFile(filepath.Join(root, "claude-typed.log")); return string(b) }
	waitFor(t, "the message typed", func() bool { return strings.Contains(read(), "a message") })
	people := personStore(t, c, "p1")
	landed := func() bool {
		var st string
		err := people.QueryRow("SELECT state FROM requests WHERE id = 1").Scan(&st)
		return err == nil && st == "landed"
	}
	waitFor(t, "the message confirmed", landed)
	time.Sleep(3 * time.Second)
	if typed := read(); strings.Count(typed, "a message") != 1 || strings.Count(typed, "\n") != 1 {
		t.Fatalf("typed at the session: %q", typed)
	}
}
