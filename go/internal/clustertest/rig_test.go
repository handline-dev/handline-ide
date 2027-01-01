package clustertest

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

// rigCLI is a claude that keeps each conversation under its own account's config folder (so one device never finds another's) and
// refuses a --resume of a conversation it does not have, as the real one does. Every start is one line in <log>/<agent>.starts: the node's
// config folder, then the arguments. It opens a turn with its session, tells the daemon through its hook, and stays up until its input ends.
const rigCLI = `#!/bin/sh
[ "$1" = --version ] && { echo "2.1.0 (Claude Code)"; exit 0; }
[ -n "$HANDLINE_AGENT" ] || exit 1
log='%s'; hl='%s'
conv="$CLAUDE_CONFIG_DIR/conversations"; mkdir -p "$conv" "$CLAUDE_CONFIG_DIR/sessions" "$log"
trap 'kill $poller 2>/dev/null' EXIT
echo $$ >> "$log/$HANDLINE_AGENT.pids"
echo "$CLAUDE_CONFIG_DIR $*" | tr '\n' ' ' >> "$log/$HANDLINE_AGENT.starts"; echo >> "$log/$HANDLINE_AGENT.starts"
all="$*"; sid=""
while [ $# -gt 0 ]; do
  case "$1" in
    --resume) sid="$2"; shift ;;
    --resume=*) sid="${1#--resume=}" ;;
  esac
  shift
done
if [ -n "$sid" ]; then
  [ -f "$conv/$sid" ] || { echo "No conversation found with session ID: $sid" >&2; exit 1; }
else
  sid="s-$HANDLINE_AGENT-$$"; : > "$conv/$sid"
fi
t="$CLAUDE_CONFIG_DIR/$sid.jsonl"; : > "$t"
echo '{"cwd":"'"$PWD"'","sessionId":"'"$sid"'","status":"busy","updatedAt":1}' > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
echo '{"session_id":"'"$sid"'","transcript_path":"'"$t"'"}' | "$hl" hook UserPromptSubmit
echo '{"cwd":"'"$PWD"'","sessionId":"'"$sid"'","status":"idle","updatedAt":2}' > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
echo '{"session_id":"'"$sid"'","transcript_path":"'"$t"'"}' | "$hl" hook Stop
n=$(echo "$all" | grep -o 'T[0-9][0-9]*' | head -1)
[ -n "$n" ] && "$hl" task start "$n" >> "$log/$HANDLINE_AGENT.said" 2>&1
( while sleep 1; do
  if [ -f "$log/$HANDLINE_AGENT.run" ]; then
    mv "$log/$HANDLINE_AGENT.run" "$log/$HANDLINE_AGENT.running"
    { echo "ran under $CLAUDE_CONFIG_DIR"; PATH="$(dirname "$hl"):$PATH" sh "$log/$HANDLINE_AGENT.running" 2>&1; echo "rc=$?"; } > "$log/$HANDLINE_AGENT.out"
    rm -f "$log/$HANDLINE_AGENT.running"
  fi
done ) &
poller=$!
while read -r line; do
  echo "$line" | tr '\n' ' ' >> "$log/$HANDLINE_AGENT.typed"; echo >> "$log/$HANDLINE_AGENT.typed"
  n=$(echo "$line" | grep -o 'T[0-9][0-9]*' | head -1)
  [ -n "$n" ] && "$hl" task start "$n" >> "$log/$HANDLINE_AGENT.said" 2>&1
done
`

// rig is a cluster of stand-in CLIs, each device with a login, and a workspace with one agent on the main computer.
type rig struct {
	t      *testing.T
	c      *cluster.Cluster
	q      *sql.DB
	root   string // the test's scratch folder; its starts/ holds each agent's start log
	folder string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root := skewRoot(t)
	log := filepath.Join(root, "starts")
	stub := filepath.Join(root, "claude")
	hl := filepath.Join(Build(t), "hl")
	put(t, stub, fmt.Sprintf(rigCLI, log, hl), 0o755)
	c := Start(t, Opts{Flags: []string{"-claude", stub}, Env: []string{"PATH=" + root + ":" + os.Getenv("PATH")}})
	for _, n := range c.Nodes() {
		login(t, n, "main", "claude")
		put(t, filepath.Join(paths.AccountsDir(n.Home), "main", ".claude", ".credentials.json"), "{}", 0o600) // what the main computer reads as a login
	}
	// The board names an account by what the first device that logged in reported; the main computer logs in under that name.
	var account string
	q0 := board(t, c)
	waitFor(t, "the account on the board", func() bool { return q0.QueryRow("SELECT name FROM accounts LIMIT 1").Scan(&account) == nil })
	acctFolder, err := paths.AccountFolderIn(q0, account)
	if err != nil || acctFolder == "" {
		t.Fatalf("the account's folder on the main computer: %q %v", acctFolder, err)
	}
	acctFolder = filepath.Join(paths.AccountsDir(c.Master.Home), acctFolder)
	put(t, filepath.Join(acctFolder, ".claude", ".credentials.json"), "{}", 0o600)
	put(t, filepath.Join(acctFolder, ".claude", ".claude.json"), `{"oauthAccount":{"emailAddress":"main@example.com"}}`, 0o600)
	if err := c.Master.Restart(); err != nil { // the main computer reads its logins as it starts
		t.Fatal(err)
	}
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	url := serveRepo(t, root, "shop")
	folder := filepath.Join(root, "shop")
	gitIn(t, root, "clone", "-q", url, folder)
	master := joined.NodeIDOf(c.Master.Home)
	origins, _ := json.Marshal(map[string]string{folder: url})
	for _, s := range []storetest.Stmt{
		storetest.Q("INSERT INTO workspaces(id, name, folder, created_at, machine, origins) VALUES(90, 'shop', ?, 1, ?, ?)", folder, master, string(origins)),
		storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(91, 90, 'typist', 'p1', 1, 'terminal')"),
	} {
		if _, err := q.Exec(string(s.Text), s.Args...); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return &rig{t: t, c: c, q: q, root: root, folder: folder}
}

// starts is every start of agent's CLI so far, oldest first, each as "<config folder> <arguments>".
func (r *rig) starts(agent string) []string {
	b, _ := os.ReadFile(filepath.Join(r.root, "starts", agent+".starts"))
	if strings.TrimSpace(string(b)) == "" {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// seen is what a row found: a sentence for the table, and whether the outcome is the right one.
type seen struct {
	what string
	pass bool
}

// rigRow is one way work goes to another device. known, when set, is a text of what the row sees while it fails on main today: a failure
// that does not show it is red, and so is a pass, so the mark is taken off with the fix.
type rigRow struct {
	name  string
	known string
	run   func(r *rig) seen
}

// rigWait is how long a row waits for what it expects before it says what it saw.
const rigWait = 60 * time.Second

// until polls cond for rigWait.
func until(cond func() bool) bool {
	for end := time.Now().Add(rigWait); time.Now().Before(end); time.Sleep(time.Second) {
		if cond() {
			return true
		}
	}
	return cond()
}

// newTask opens a task for typist and waits until its session is up and has taken the task: the agent is idle on node with its task held.
func (r *rig) newTask(t *testing.T, node string) int64 {
	t.Helper()
	if _, err := r.c.Master.Call("task.new", map[string]any{"owner": "typist", "title": "work", "body": "do the work", "time_box": "30m", "request_id": "rig-task"}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if !until(func() bool {
		return r.q.QueryRow("SELECT id FROM tasks WHERE id = (SELECT current_task FROM agent_state WHERE agent = 'a91')").Scan(&id) == nil && r.nodeOf() == node
	}) {
		for _, f := range []string{"typist.typed", "typist.said"} {
			b, _ := os.ReadFile(filepath.Join(r.root, "starts", f))
			t.Logf("%s: %.600s", f, b)
		}
		t.Fatalf("the session did not take the task on %s: on %q", node, r.nodeOf())
	}
	return id
}

// nodeOf is the device the agent's session is on, "" for none.
func (r *rig) nodeOf() string {
	var node string
	_ = r.q.QueryRow("SELECT COALESCE(node, '') FROM agent_state WHERE agent = 'a91'").Scan(&node)
	return node
}

// startedUnder is how many starts of the agent's CLI ran under device n's own config folder.
func (r *rig) startedUnder(n *cluster.Node) (count int) {
	for _, l := range r.starts("typist") {
		if strings.HasPrefix(l, n.Home+"/") {
			count++
		}
	}
	return count
}

// live is how many CLIs of the agent are still running, by the pid each start recorded (a killed CLI writes nothing on its way out).
func (r *rig) live() (count int) {
	b, _ := os.ReadFile(filepath.Join(r.root, "starts", "typist.pids"))
	for _, f := range strings.Fields(string(b)) {
		if pid, err := strconv.Atoi(f); err == nil && syscall.Kill(pid, 0) == nil {
			count++
		}
	}
	return count
}

// sessionSays has the live session run script (hl calls, as the agent) and returns what it printed, "" when no session took it.
func (r *rig) sessionSays(script string) string {
	dir := filepath.Join(r.root, "starts")
	_ = os.Remove(filepath.Join(dir, "typist.out"))
	if err := os.WriteFile(filepath.Join(dir, "typist.run"), []byte(script), 0o644); err != nil {
		r.t.Fatal(err)
	}
	var out string
	until(func() bool {
		b, _ := os.ReadFile(filepath.Join(dir, "typist.out"))
		out = string(b)
		return strings.Contains(out, "rc=")
	})
	return out
}

// movedTo is the right outcome of a move to n: the agent's session is recorded on n and its CLI was started there.
func (r *rig) movedTo(n *cluster.Node, from *cluster.Node, label string, task int64) seen {
	node := joined.NodeIDOf(n.Home)
	ok := until(func() bool { return r.nodeOf() == node && r.startedUnder(n) > 0 && r.live() == 1 })
	var state, detail, said string
	_ = r.q.QueryRow("SELECT state, COALESCE(detail, '') FROM agent_state WHERE agent = 'a91'").Scan(&state, &detail)
	_ = r.q.QueryRow("SELECT COALESCE(said, '') FROM actions ORDER BY rowid DESC LIMIT 1").Scan(&said)
	what := fmt.Sprintf("%s: session on %q (want %q), starts under the target %d, under the source %d, live CLIs %d; agent %s (%s); last action said %q",
		label, r.nodeOf(), node, r.startedUnder(n), r.startedUnder(from), r.live(), state, detail, said)
	if ok { // what the new session can do: comment, hand off and finish its task
		out := r.sessionSays(fmt.Sprintf("git commit -q --allow-empty -m work && hl task comment T%d add 'from the new session' && for i in 1 2 3 4 5 6 7 8 9 10; do hl task done T%d 'done on the new device' && exit 0; sleep 4; done; exit 1", task, task))
		calls := strings.Join(strings.Fields(out), " ")
		what += fmt.Sprintf("; its calls (%d refusals before the last): %.200s", strings.Count(out, "not copied yet"), calls[max(len(calls)-200, 0):])
		ok = strings.Contains(out, "ran under "+n.Home+"/") && strings.HasSuffix(strings.TrimSpace(out), "rc=0")
	}
	return seen{what, ok}
}

var rigRows = []rigRow{
	{name: "1 task move, main to runner, session idle", run: func(r *rig) seen {
		t := r.t
		id := r.newTask(t, joined.NodeIDOf(r.c.Master.Home))
		if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": joined.NodeIDOf(r.c.Master.Home), "to": joined.NodeIDOf(r.c.Runners[0].Home), "request_id": "rig-move"}); err != nil {
			return seen{"refused: " + err.Error(), false}
		}
		return r.movedTo(r.c.Runners[0], r.c.Master, "after task.move", id)
	}},
	{name: "2 device picked in the chat, agent with a task", run: func(r *rig) seen {
		t := r.t
		id := r.newTask(t, joined.NodeIDOf(r.c.Master.Home))
		if _, err := r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": joined.NodeIDOf(r.c.Master.Home), "to": joined.NodeIDOf(r.c.Runners[0].Home), "request_id": "rig-pick"}); err != nil {
			return seen{"refused: " + err.Error(), false}
		}
		return r.movedTo(r.c.Runners[0], r.c.Master, "after agent.device.move", id)
	}},
}

// TestRigRows runs every row on a cluster of its own and prints the table: row, what happened, pass, known failure, or red.
func TestRigRows(t *testing.T) {
	if os.Getenv("HANDLINE_RIG") != "1" {
		t.Skip("starts two-device clusters and takes minutes: set HANDLINE_RIG=1 (the nightly run does)")
	}
	type outcome struct{ name, status, what string }
	results := make([]outcome, len(rigRows))
	t.Run("rows", func(t *testing.T) {
		for i, row := range rigRows {
			t.Run(strings.Fields(row.name)[0], func(t *testing.T) {
				t.Parallel()
				results[i] = outcome{row.name, "FAIL", "the row did not finish: see its log"}
				r := newRig(t)
				got := row.run(r)
				status := "pass"
				switch {
				case got.pass && row.known != "":
					status = "UNEXPECTED PASS: take the known failure off"
					t.Error(status)
				case !got.pass && row.known != "" && strings.Contains(got.what, row.known):
					status = "known failure: " + row.known
				case !got.pass && row.known != "":
					status = "FAIL, and not as marked (" + row.known + ")"
					t.Error(status + ": " + got.what)
				case !got.pass:
					status = "FAIL"
					t.Error(got.what)
				}
				results[i] = outcome{row.name, status, got.what}
			})
		}
	})
	var table strings.Builder
	for _, o := range results {
		fmt.Fprintf(&table, "%-50s | %-60s | %s\n", o.name, o.status, o.what)
	}
	t.Logf("\n%s", table.String())
	if file := os.Getenv("HANDLINE_RIG_TABLE"); file != "" {
		if err := os.WriteFile(file, []byte(table.String()), 0o644); err != nil {
			t.Error(err)
		}
	}
}
