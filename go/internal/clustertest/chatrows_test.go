package clustertest

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

// chatRowsCLI is a claude whose turn starts with its session and runs until its input ends; the test writes its transcript,
// <folder>/<agent>.jsonl.
const chatRowsCLI = `#!/bin/sh
[ "$1" = --version ] && { echo "2.1.0 (Claude Code)"; exit 0; }
[ -n "$HANDLINE_AGENT" ] || exit 1
t='%s'/"$HANDLINE_AGENT.jsonl"
: > "$t"
mkdir -p "$CLAUDE_CONFIG_DIR/sessions"
echo '{"cwd":"'"$PWD"'","sessionId":"s-'"$HANDLINE_AGENT"'","status":"busy","updatedAt":1}' > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
echo '{"session_id":"s-'"$HANDLINE_AGENT"'","transcript_path":"'"$t"'"}' | '%s' hook UserPromptSubmit
exec cat > /dev/null
`

const idleChatRowsCLI = `#!/bin/sh
[ "$1" = --version ] && { echo "2.1.0 (Claude Code)"; exit 0; }
[ -n "$HANDLINE_AGENT" ] || exit 1
t='%s'/"$HANDLINE_AGENT.jsonl"
: > "$t"
mkdir -p "$CLAUDE_CONFIG_DIR/sessions"
echo '{"cwd":"'"$PWD"'","sessionId":"s-'"$HANDLINE_AGENT"'","status":"idle","updatedAt":1}' > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
echo '{"session_id":"s-'"$HANDLINE_AGENT"'","transcript_path":"'"$t"'"}' | '%s' hook SessionStart
echo '{"session_id":"s-'"$HANDLINE_AGENT"'","background_tasks":[]}' | '%s' hook Stop
exec cat > /dev/null
`

// chatRowsCluster is a master and a runner with a login, whose workspace has two agents not started yet: chatty (a90), in Chat mode, and
// typist (a91), in a terminal. q is the master's board, root the folder of their transcripts.
const noRealChat = false
const realChat = true

func chatRowsCluster(t *testing.T) (c *cluster.Cluster, q *sql.DB, root, folder string) {
	return chatRowsClusterWith(t, chatRowsCLI, noRealChat)
}

func chatRowsClusterWith(t *testing.T, script string, twoHooks bool) (c *cluster.Cluster, q *sql.DB, root, folder string) {
	t.Helper()
	var err error
	root, err = os.MkdirTemp("", "hlrows")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	root, _ = filepath.EvalSymlinks(root)
	stub := filepath.Join(root, "claude")
	hl := filepath.Join(Build(t), "hl")
	args := []any{root, hl}
	if twoHooks {
		args = append(args, hl)
	}
	if err := os.WriteFile(stub, fmt.Appendf(nil, script, args...), 0o755); err != nil {
		t.Fatal(err)
	}
	c = Start(t, Opts{Flags: []string{"-claude", stub}, Env: []string{"PATH=" + root + ":" + os.Getenv("PATH")}})
	r := c.Runners[0]
	node := joined.NodeIDOf(r.Home)
	login := filepath.Join(paths.AccountsDir(r.Home), "main", ".claude", ".claude.json")
	if err := os.MkdirAll(filepath.Dir(login), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(login, []byte(`{"oauthAccount":{"emailAddress":"a@example.com"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	q, err = sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	folder = filepath.Join(root, "shop")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, folder, "init", "-q", "-b", "main")
	gitIn(t, folder, "commit", "-q", "--allow-empty", "-m", "first")
	for _, s := range []storetest.Stmt{
		storetest.Q("INSERT INTO workspaces(id, name, folder, created_at, machine, session_mode) VALUES(90, 'shop', ?, 1, ?, 'chat')", folder, node),
		storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(90, 90, 'chatty', 'p1', 1)"),
		storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(91, 90, 'typist', 'p1', 1, 'terminal')")} {
		if _, err := q.Exec(string(s.Text), s.Args...); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	waitFor(t, "the runner online", func() bool { rw := row(c.Master, node); return rw != nil && rw["online"] == true })
	return c, q, root, folder
}

// What a Chat agent on a runner writes is kept from when the runner is linked to a restarted master, before the master serves its holder
// again, and after its holder ended; what a terminal agent there writes is not.
func TestAChatAgentsLinesOnARunnerAreKeptPastAMasterRestart(t *testing.T) {
	t.Parallel()
	c, q, root, folder := chatRowsCluster(t)
	r := c.Runners[0]
	transcript := func(agent string) string { return filepath.Join(root, agent+".jsonl") }
	appendLine := func(agent, line string) {
		t.Helper()
		f, err := os.OpenFile(transcript(agent), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(line + "\n"); err != nil {
			t.Fatal(err)
		}
	}
	says := func(agent, text string) {
		appendLine(agent, fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"text","text":"%s"}]}}`, text))
	}
	kept := func(agent, text string) bool {
		var n int
		agent = map[string]string{"chatty": "a90", "typist": "a91"}[agent]
		if err := personStore(t, c, "p1").QueryRow("SELECT COUNT(*) FROM transcript_events WHERE agent = ? AND json_extract(body, '$.text') = ?", agent, text).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n > 0
	}
	opened := func(agent string) bool { _, err := os.Stat(transcript(agent)); return err == nil }
	var starts sync.WaitGroup
	defer starts.Wait()
	for _, name := range []string{"chatty", "typist"} {
		starts.Go(func() { // again until a heartbeat has named the runner's login
			for i, end := 0, time.Now().Add(MoveWait); !opened(name) && time.Now().Before(end); i++ {
				_, err := c.Master.Call("session.start", map[string]any{"agent": name, "repo": folder, "request_id": fmt.Sprint("start-", name, i)})
				t.Logf("%s's start: %v", name, err)
				time.Sleep(PollEvery)
			}
		})
	}
	waitFor(t, "the turn of both, from which their transcripts are read", func() bool {
		var n int
		err := q.QueryRow("SELECT COUNT(DISTINCT agent) FROM hook_applied WHERE agent IN ('a90', 'a91')").Scan(&n)
		return err == nil && n == 2
	})
	served := func() bool { return holder.Alive(paths.ChatSocket(c.Master.Home, "a90")) }
	waitFor(t, "chatty's holder served on the master", served)
	says("chatty", "before")
	waitFor(t, "chatty's line before the restart", func() bool { return kept("chatty", "before") })
	from := logSize(r)
	if err := c.Master.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(MoveWait); !strings.Contains(logPast(r, from), "runner: linked to the main computer at"); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the runner did not link again")
		}
	}
	says("typist", "typed")
	says("chatty", "just after") // sooner than the master serves his holder again
	waitFor(t, "chatty's line as the master is back", func() bool { return kept("chatty", "just after") })

	waitFor(t, "chatty's holder served again", served)
	pid, err := os.ReadFile(holder.PidFile(paths.ChatSocket(r.Home, "a90")))
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(pid)))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(n, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "end of chatty's holder", func() bool { return !served() })
	says("chatty", "last")
	waitFor(t, "chatty's last line", func() bool { return kept("chatty", "last") })
	if kept("typist", "typed") {
		t.Fatal("a terminal agent's line was kept")
	}
	// The runner's text may come from a Codex rollout while the agent still runs in a terminal.
	accountDir := teamtest.AccountDir(t, c.Master.Home, "writer")
	if err := os.MkdirAll(accountDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountDir, "vendor"), []byte("codex"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAccount(q, "a91", "writer", "recorded"); err != nil {
		t.Fatal(err)
	}
	appendLine("typist", `{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","content":[{"type":"text","text":"From Codex."}]}}}`)
	waitFor(t, "the Codex line from the runner", func() bool { return kept("typist", "From Codex.") })
}

func TestAnIdleRunnerChatCanMoveAfterBothDaemonsRestart(t *testing.T) {
	c, q, root, folder := chatRowsClusterWith(t, idleChatRowsCLI, realChat)
	runner := c.Runners[0]
	masterID, runnerID := joined.NodeIDOf(c.Master.Home), joined.NodeIDOf(runner.Home)
	login(t, c.Master, "main", "claude")
	put(t, filepath.Join(paths.AccountsDir(c.Master.Home), "main", ".claude", ".credentials.json"), "{}", 0o600)
	put(t, filepath.Join(paths.AccountsDir(c.Master.Home), "main", ".claude", ".claude.json"), `{"oauthAccount":{"emailAddress":"main@example.com"}}`, 0o600)
	var account string
	waitFor(t, "the runner account on the board", func() bool {
		return q.QueryRow("SELECT name FROM accounts LIMIT 1").Scan(&account) == nil
	})
	accountFolder, err := paths.AccountFolderIn(q, account)
	if err != nil || accountFolder == "" {
		t.Fatalf("account folder: %q %v", accountFolder, err)
	}
	accountFolder = filepath.Join(paths.AccountsDir(c.Master.Home), accountFolder, ".claude")
	put(t, filepath.Join(accountFolder, ".credentials.json"), "{}", 0o600)
	put(t, filepath.Join(accountFolder, ".claude.json"), `{"oauthAccount":{"emailAddress":"main@example.com"}}`, 0o600)
	remote := serveRepo(t, root, "idle-chat")
	gitIn(t, folder, "remote", "add", "origin", remote)
	gitIn(t, folder, "push", "-q", "--force", filepath.Join(root, "served", "idle-chat.git"), "HEAD:main")
	origins, err := json.Marshal(map[string]string{folder: remote})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("UPDATE workspaces SET origins=? WHERE id=90", string(origins)); err != nil {
		t.Fatal(err)
	}
	share(t, c.Master, runner)
	opened := filepath.Join(root, "chatty.jsonl")
	for attempt, end := 0, time.Now().Add(MoveWait); time.Now().Before(end); attempt++ {
		if _, err := os.Stat(opened); err == nil {
			break
		}
		_, _ = c.Master.Call("session.start", map[string]any{"agent": "chatty", "repo": folder, "request_id": fmt.Sprint("idle-start-", attempt)})
		time.Sleep(PollEvery)
	}
	waitFor(t, "the idle Chat session's Stop", func() bool {
		var count int
		return q.QueryRow("SELECT COUNT(*) FROM events WHERE agent='a90' AND kind='Stop' AND json_type(payload,'$.background_tasks')='array'").Scan(&count) == nil && count > 0
	})
	if err := c.Master.RestartDaemon(); err != nil {
		t.Fatal(err)
	}
	if err := runner.RestartDaemon(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the runner reconnecting", func() bool {
		state := row(c.Master, runnerID)
		return state != nil && state["online"] == true
	})
	if _, err := q.Exec("UPDATE workspaces SET origins=? WHERE id=90", string(origins)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Master.Call("agent.device.move", map[string]any{"agent": "chatty", "from": runnerID, "to": masterID, "request_id": "move-idle-chat"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the idle Chat agent moving to the main computer", func() bool {
		var state, said, pick string
		err := q.QueryRow(`SELECT a.state, COALESCE(a.said,''), COALESCE(g.device_pick,'') FROM actions a
			JOIN agents g ON g.id=90 WHERE a.kind='agent_device_move' AND a.request_id='move-idle-chat'`).Scan(&state, &said, &pick)
		if err == nil && state == "failed" {
			t.Fatalf("move failed: %s", said)
		}
		return err == nil && state == "done" && pick == masterID
	})
}

// logPast is n's log past from.
func logPast(n *cluster.Node, from int64) string {
	b, _ := os.ReadFile(n.Log())
	return string(b[min(from, int64(len(b))):])
}
