package clustertest

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// refusingCodex is a codex whose every turn is refused for its model, as codex ends one: no Stop hook, the error in its rollout.
const refusingCodex = `#!/bin/sh
case "$1 $2" in
"--version ") echo "codex-cli 0.179.0"; exit 0 ;;
"login status") exit 0 ;;
"debug models") exit 0 ;;
esac
[ -n "$HANDLINE_AGENT" ] || exit 0
s="s-$HANDLINE_AGENT"
d="$CODEX_HOME/sessions/2026/01/01"
mkdir -p "$d"
t="$d/rollout-2026-01-01T00-00-00-$s.jsonl"
: > "$t"
in='{"session_id":"'"$s"'","source":"startup","transcript_path":"'"$t"'"}'
echo "$in" | hl hook SessionStart
echo "$in" | hl hook UserPromptSubmit
sleep 1
now=$(date +%s)
echo '{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","completed_at":'"$now"',"error":{"message":"not supported","codex_error_info":"model_not_found"}}}' >> "$t"
exec cat > /dev/null
`

// modelList writes the model list account folder cx holds on n.
func modelList(t *testing.T, n *cluster.Node, folder string, models ...string) {
	t.Helper()
	list := ""
	for i, m := range models {
		if i > 0 {
			list += ","
		}
		list += fmt.Sprintf(`{"slug":%q,"visibility":"list"}`, m)
	}
	put(t, filepath.Join(paths.AccountsDir(n.Home), folder, ".codex", "models_cache.json"), `{"models":[`+list+`]}`, 0o600)
}

// Two devices on one codex account, one of whose model lists lacks the agents' model: that one is stopped for it until its list has
// it, the other is not; a turn the vendor refuses for the model there stops its agent at once, with the reason and the device.
func TestACodexModelADeviceLacks(t *testing.T) {
	t.Parallel()
	o := onlyCLIs(t, refusingCodex, "claude", "codex")
	o.Runners = 2
	c := Start(t, o)
	old, current := c.Runners[0], c.Runners[1]
	oldFolder, currentFolder := codexLogin(t, c, old), codexLogin(t, c, current)
	modelList(t, old, oldFolder, "gpt-6-luna")
	modelList(t, current, currentFolder, "gpt-6-luna", "gpt-6.1-terra")
	oldID, currentID := joined.NodeIDOf(old.Home), joined.NodeIDOf(current.Home)
	agentOn(t, c, 91, "codex", oldID)
	agentOn(t, c, 92, "codex", currentID)
	q := board(t, c)
	if _, err := q.Exec("UPDATE agents SET model = 'gpt-6.1-terra', session_mode = 'terminal' WHERE id IN (91, 92)"); err != nil {
		t.Fatal(err)
	}
	is := func(node, want string) func() bool {
		return func() bool { b := blockersOf(c, node); return b != nil && fmt.Sprint(b) == want }
	}
	waitFor(t, "the device without the model", is(oldID, "[account None of their accounts can start here true [bob91]]"))
	waitFor(t, "the device with it", is(currentID, "[]"))

	var folder string
	if err := q.QueryRow("SELECT folder FROM workspaces WHERE id = 92").Scan(&folder); err != nil {
		t.Fatal(err)
	}
	gitIn(t, folder, "init", "-q", "-b", "main")
	gitIn(t, folder, "commit", "-q", "--allow-empty", "-m", "first")
	waitFor(t, "the session's start", func() bool {
		started, err := c.Master.Call("session.start", map[string]any{"agent": "bob92", "repo": folder, "request_id": fmt.Sprint("model-", time.Now().UnixNano())})
		t.Log("PROBE start:", started, err)
		return err == nil
	})
	t.Cleanup(func() {
		events, err := exec.Command("sqlite3", paths.DBFile(c.Master.Home), "SELECT ts, kind, substr(payload, 1, 300) FROM events WHERE agent = 'a92' ORDER BY id; SELECT state, detail, stop_kind, terminal FROM agent_state WHERE agent = 'a92'").CombinedOutput()
		t.Log("PROBE events:", string(events), err)
		out, err := exec.Command("sh", "-c", "for s in $(find "+filepath.Dir(current.Home)+" -type s -name 'default' 2>/dev/null); do tmux -S $s list-panes -a -F '#{session_name} #{pane_dead} #{pane_start_command}'; tmux -S $s capture-pane -p -t 0; done; find "+current.Home+" -name 'rollout-*'").CombinedOutput()
		t.Log("PROBE panes:", string(out), err)
		t.Log("PROBE agent row:", row(c.Master, currentID))
	})
	var state, detail string
	waitFor(t, "the refused turn to stop the agent", func() bool {
		return q.QueryRow("SELECT state, COALESCE(detail, '') FROM agent_state WHERE agent = 'a92' AND stop_kind = 'model'").Scan(&state, &detail) == nil
	})
	if name := fmt.Sprint(row(c.Master, currentID)["name"]); state != "STALLED" || detail != "gpt-6.1-terra is not available on "+name {
		t.Fatalf("%s %q, on %q", state, detail, name)
	}

	modelList(t, old, oldFolder, "gpt-6-luna", "gpt-6.1-terra")
	waitFor(t, "the device once its list has the model", is(oldID, "[]"))
}
