package clustertest

import (
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
echo "$in" | "$HANDLINE_BIN" hook SessionStart
echo "$in" | "$HANDLINE_BIN" hook UserPromptSubmit
sleep 1
now=$(date +%s)
echo '{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","completed_at":'"$now"',"error":{"message":"not supported","codex_error_info":"model_not_found"}}}' >> "$t"
exec cat > /dev/null
`

// installedCodex and earlierCodex are the version of refusingCodex and one that wrote the list before an update.
const installedCodex, earlierCodex = "0.179.0", "0.157.1"

// modelList writes the model list account folder cx holds on n, as codex version by writes it.
func modelList(t *testing.T, n *cluster.Node, folder, by string, models ...string) {
	t.Helper()
	list := ""
	for i, m := range models {
		if i > 0 {
			list += ","
		}
		list += fmt.Sprintf(`{"slug":%q,"visibility":"list"}`, m)
	}
	put(t, filepath.Join(paths.AccountsDir(n.Home), folder, ".codex", "models_cache.json"), `{"client_version":"`+by+`","models":[`+list+`]}`, 0o600)
}

// waitBeats waits until a heartbeat that node built from now on has reached the master.
func waitBeats(t *testing.T, c *cluster.Cluster, node string) {
	t.Helper()
	for range 2 { // the first to arrive may have been built before
		seen := fmt.Sprint(row(c.Master, node)["last_seen"])
		waitFor(t, "a heartbeat", func() bool {
			r := row(c.Master, node)
			return r != nil && fmt.Sprint(r["last_seen"]) != seen
		})
	}
}

// Two devices on one codex account, one of whose model lists lacks the agents' model: that one is stopped for it until its list has
// it, the other is not; a list an earlier codex writes afterwards changes neither; a turn the vendor refuses for the model there stops its agent at once, with the reason and the device.
func TestACodexModelADeviceLacks(t *testing.T) {
	t.Parallel()
	o := onlyCLIs(t, refusingCodex, "claude", "codex")
	o.Runners = 2
	c := Start(t, o)
	old, current := c.Runners[0], c.Runners[1]
	oldFolder, currentFolder := codexLogin(t, c, old), codexLogin(t, c, current)
	modelList(t, old, oldFolder, installedCodex, "gpt-6-luna")
	modelList(t, current, currentFolder, installedCodex, "gpt-6-luna", "gpt-6.1-terra")
	oldID, currentID := joined.NodeIDOf(old.Home), joined.NodeIDOf(current.Home)
	agentOn(t, c, 91, "codex", oldID)
	agentOn(t, c, 92, "codex", currentID)
	q := board(t, c)
	t.Cleanup(func() { dumpAgentRun(t, q, current, "a92") })
	if _, err := q.Exec("UPDATE agents SET model = 'gpt-6.1-terra', session_mode = 'terminal' WHERE id IN (91, 92)"); err != nil {
		t.Fatal(err)
	}
	is := func(node, want string) func() bool {
		return func() bool { b := blockersOf(c, node); return b != nil && fmt.Sprint(b) == want }
	}
	waitFor(t, "the device without the model", is(oldID, "[account None of their accounts can start here true [bob91]]"))
	waitFor(t, "the device with it", is(currentID, "[]"))

	modelList(t, old, oldFolder, earlierCodex, "gpt-6-luna", "gpt-6.1-terra")
	modelList(t, current, currentFolder, earlierCodex, "gpt-6-luna")
	waitBeats(t, c, oldID)
	waitBeats(t, c, currentID)
	if !is(oldID, "[account None of their accounts can start here true [bob91]]")() || !is(currentID, "[]")() {
		t.Fatalf("after an earlier codex wrote the lists: %v, %v", blockersOf(c, oldID), blockersOf(c, currentID))
	}

	var folder string
	if err := q.QueryRow("SELECT folder FROM workspaces WHERE id = 92").Scan(&folder); err != nil {
		t.Fatal(err)
	}
	gitIn(t, folder, "init", "-q", "-b", "main")
	gitIn(t, folder, "commit", "-q", "--allow-empty", "-m", "first")
	startSession(t, c, "bob92", folder)
	var state, detail string
	waitFor(t, "the refused turn to stop the agent", func() bool {
		return q.QueryRow("SELECT state, COALESCE(detail, '') FROM agent_state WHERE agent = 'a92' AND stop_kind = 'model'").Scan(&state, &detail) == nil
	})
	if name := fmt.Sprint(row(c.Master, currentID)["name"]); state != "STALLED" || detail != "gpt-6.1-terra is not available on "+name {
		t.Fatalf("%s %q, on %q", state, detail, name)
	}

	modelList(t, old, oldFolder, installedCodex, "gpt-6-luna", "gpt-6.1-terra")
	waitFor(t, "the device once its list has the model", is(oldID, "[]"))
}

// dumpAgentRun says, on a failed test, where an agent's run on node stopped: its panes, its rollouts and the hook spool there, and its row
// and newest events on the board. A red CI run has only the daemons' logs, which do not say whether the turn never ended for the daemon or
// ended without its stop being written.
func dumpAgentRun(t *testing.T, q *sql.DB, node *cluster.Node, agent string) {
	if !t.Failed() {
		return
	}
	var out strings.Builder
	ids, _ := exec.Command("tmux", "-L", node.Tmux(), "list-panes", "-a", "-F", "#{pane_id}").Output()
	for _, id := range strings.Fields(string(ids)) {
		pane, _ := exec.Command("tmux", "-L", node.Tmux(), "capture-pane", "-p", "-t", id).CombinedOutput()
		fmt.Fprintf(&out, "--- pane %s\n%s\n", id, strings.TrimRight(string(pane), "\n "))
	}
	_ = filepath.WalkDir(node.Home, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (strings.HasPrefix(d.Name(), "rollout-") || strings.HasPrefix(d.Name(), "hook-spool")) {
			text, _ := os.ReadFile(path)
			fmt.Fprintf(&out, "--- %s\n%s\n", strings.TrimPrefix(path, node.Home), clipText(string(text), 4000))
		}
		return nil
	})
	var state, kind, detail string
	var tries int64
	if err := q.QueryRow("SELECT state, COALESCE(stop_kind, ''), COALESCE(detail, ''), stop_tries FROM agent_state WHERE agent = ?", agent).Scan(&state, &kind, &detail, &tries); err != nil {
		fmt.Fprintf(&out, "--- agent_state %s: %v\n", agent, err)
	} else {
		fmt.Fprintf(&out, "--- agent_state %s: state %q, stop_kind %q, detail %q, stop_tries %d\n", agent, state, kind, detail, tries)
	}
	if rows, err := q.Query("SELECT id, kind, COALESCE(payload, '') FROM events WHERE agent = ? ORDER BY id DESC LIMIT 15", agent); err == nil {
		defer rows.Close()
		fmt.Fprintf(&out, "--- newest events of %s\n", agent)
		for rows.Next() {
			var id int64
			var k, payload string
			if rows.Scan(&id, &k, &payload) == nil {
				fmt.Fprintf(&out, "%d %s %s\n", id, k, clipText(payload, 300))
			}
		}
		if err := rows.Err(); err != nil {
			fmt.Fprintf(&out, "(events: %v)\n", err)
		}
	}
	t.Logf("the agent's run on %s:\n%s", node.Name, out.String())
}

func clipText(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}
