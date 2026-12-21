package clustertest

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// An account logged in on a runner only is logged in: the master lists it logged in on that runner, takes an ask to read its usage, and
// raises no login alert for it.
func TestAnAccountLoggedInOnARunnerOnlyIsLoggedIn(t *testing.T) {
	t.Parallel()
	stub := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := Start(t, Opts{Flags: []string{"-claude", stub}})
	r := c.Runners[0]
	node := joined.NodeIDOf(r.Home)
	dir := filepath.Join(paths.AccountsDir(r.Home), "probe", team.ConfigDirName(team.DefaultVendor))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"user@example.com"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var acct map[string]any
	waitFor(t, "the runner's login listed", func() bool {
		list, err := c.Master.Call("accounts.list", map[string]any{})
		if err != nil {
			return false
		}
		rows, _ := list["accounts"].([]any)
		for _, x := range rows {
			a, _ := x.(map[string]any)
			if ms, _ := a["machines"].([]any); slices.Contains(ms, any(node)) {
				acct = a
				return true
			}
		}
		return false
	})
	name, _ := acct["name"].(string)
	if ms, _ := acct["machines"].([]any); len(ms) != 1 {
		t.Fatalf("logged in on %v, want the runner only", ms)
	}
	if _, err := c.Master.Call("account.read_usage", map[string]any{"account": name, "request_id": "read-1"}); err != nil {
		t.Fatalf("read_usage: %v", err)
	}
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	time.Sleep((housekeeping.LoginCheckEveryS + 5) * time.Second) // a login check since the account was made
	if _, ok, err := db.Meta(q, db.LoginNeedPrefix+name); err != nil || ok {
		t.Fatalf("a login alert for %s: %v %v", name, ok, err)
	}
}

const failureCLI = `#!/bin/sh
if [ "$1 $2" = "auth login" ]; then
    echo https://claude.example/authorize
    read -r code
    [ "$code" = test-code ]
    exit $?
fi
[ "$1" = --version ] && { echo "2.1.0 (Claude Code)"; exit 0; }
[ -n "$HANDLINE_AGENT" ] || exit 1
root='%s'
hl='%s'
transcript="$CLAUDE_CONFIG_DIR/projects/session.jsonl"
mkdir -p "$CLAUDE_CONFIG_DIR/projects" "$CLAUDE_CONFIG_DIR/sessions"
: > "$transcript"
printf '{"cwd":"%%s","sessionId":"session-%%s","status":"busy","updatedAt":1}\n' "$PWD" "$HANDLINE_AGENT" > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
hook() {
    printf '{"session_id":"session-%%s","transcript_path":"%%s","error":"%%s","source":"startup"}\n' "$HANDLINE_AGENT" "$transcript" "$2" | "$hl" hook "$1"
}
hook SessionStart
hook UserPromptSubmit
touch "$root/$HANDLINE_AGENT.started"
if [ "$HANDLINE_AGENT" = typist ]; then
    (
        while [ ! -f "$root/task" ]; do sleep 0.1; done
        read -r task < "$root/task"
        "$hl" task start "$task"
        while [ ! -f "$root/fail-login" ]; do sleep 0.1; done
        hook StopFailure authentication_failed
        while [ ! -f "$root/resume-work" ]; do sleep 0.1; done
        hook UserPromptSubmit
        "$hl" task comment "$task" add 'Resumed the held task' && touch "$root/work-resumed"
        hook Stop
        while [ ! -f "$root/fail-billing" ]; do sleep 0.1; done
        hook UserPromptSubmit
        hook StopFailure billing_error
    ) &
fi
exec cat > /dev/null
`

func TestRunnerTurnLoginFailureRecoversInTheSameTerminal(t *testing.T) {
	t.Parallel()
	cluster, board, root, repo := chatRowsCluster(t)
	master, remote := cluster.Master, cluster.Runners[0]
	localNode, remoteNode := joined.NodeIDOf(master.Home), joined.NodeIDOf(remote.Home)
	put(t, filepath.Join(root, "claude"), fmt.Sprintf(failureCLI, root, filepath.Join(Build(t), "hl")), 0o755)

	var account string
	waitFor(t, "the runner's login on the board", func() bool {
		return board.QueryRow("SELECT name FROM accounts WHERE name = 'main'").Scan(&account) == nil
	})
	localFolder, err := paths.AccountFolderIn(board, account)
	if err != nil || localFolder == "" {
		t.Fatalf("the local account folder: %q, %v", localFolder, err)
	}
	localConfig := filepath.Join(paths.AccountsDir(master.Home), localFolder, ".claude")
	remoteConfig := filepath.Join(paths.AccountsDir(remote.Home), "main", ".claude")
	// The fake CLI uses an empty marker for credential presence. Its web login never changes the marker's timestamp.
	for _, config := range []string{localConfig, remoteConfig} {
		marker := filepath.Join(config, ".credentials.json")
		put(t, marker, "", 0o600)
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(marker, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := board.Exec("INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(92, 'local', ?, 1, ?)", repo, localNode); err != nil {
		t.Fatal(err)
	}
	if _, err := board.Exec("INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(92, 92, 'local-agent', 'p1', 1, 'terminal')"); err != nil {
		t.Fatal(err)
	}

	start := func(agent string) {
		t.Helper()
		var attempts int
		waitFor(t, agent+" to start", func() bool {
			if _, err := os.Stat(filepath.Join(root, agent+".started")); err == nil {
				return true
			}
			attempts++
			_, err := master.Call("session.start", map[string]any{"agent": agent, "repo": repo, "request_id": fmt.Sprintf("start-%s-%d", agent, attempts)})
			if attempts == 1 {
				t.Logf("start %s: %v", agent, err)
			}
			return false
		})
	}
	start("typist")
	handle := func() string {
		t.Helper()
		var handle string
		if err := board.QueryRow("SELECT handle FROM node_sessions WHERE agent = 'a91' AND node = ?", remoteNode).Scan(&handle); err != nil {
			t.Fatal(err)
		}
		return handle
	}
	original := handle()
	task, err := master.Call("task.new", map[string]any{"owner": "typist", "title": "resume held work", "request_id": "held-work"})
	if err != nil || task["task"] == nil {
		t.Fatalf("open work: %v, %v", task, err)
	}
	put(t, filepath.Join(root, "task"), fmt.Sprintf("T%v\n", task["task"]), 0o600)
	waitFor(t, "the runner's agent to hold work", func() bool {
		state, _ := db.GetAgentState(board, "a91")
		return state != nil && fmt.Sprint(state.CurrentTask.Int64) == fmt.Sprint(task["task"])
	})
	put(t, filepath.Join(root, "fail-login"), "", 0o600)
	waitFor(t, "the login failure to stall the live terminal", func() bool {
		state, _ := db.GetAgentState(board, "a91")
		return state != nil && state.State == states.Stalled && state.StallKind.String == "login"
	})
	waitFor(t, "the runner's login refusal to reach the master", func() bool {
		return strings.Contains(fmt.Sprint(blockersOf(cluster, remoteNode)), "Claude login refused")
	})
	start("local-agent")
	localState, err := db.GetAgentState(board, "a92")
	if err != nil || localState == nil || localState.Account.String != account {
		t.Fatalf("local launch should use %s: %+v, %v", account, localState, err)
	}

	login, err := master.Call("account.login", map[string]any{"account": account, "machine": remoteNode, "request_id": "retry-login"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := master.Call("account.login_code", map[string]any{"login_id": login["login_id"], "code": "test-code", "request_id": "retry-code"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the login stall lifted with the task still held", func() bool {
		state, _ := db.GetAgentState(board, "a91")
		return state != nil && state.State == states.Idle && fmt.Sprint(state.CurrentTask.Int64) == fmt.Sprint(task["task"])
	})
	put(t, filepath.Join(root, "resume-work"), "", 0o600)
	waitFor(t, "the recovered terminal to continue the held task", func() bool {
		_, err := os.Stat(filepath.Join(root, "work-resumed"))
		return err == nil
	})
	if got := handle(); got != original {
		t.Fatalf("the runner reopened the terminal: %s became %s", original, got)
	}

	put(t, filepath.Join(root, "fail-billing"), "", 0o600)
	waitFor(t, "the runner's billing failure to stall the account on the master", func() bool {
		stall := (team.Accounts{Home: master.Home}).Stalled(account)
		return stall != nil && stall.Error == "billing_error"
	})
	if (team.Accounts{Home: master.Home}).MayStart(account) {
		t.Fatal("the account was still available on the master after the runner's billing error")
	}
	waitFor(t, "the billed account to stop runner placement", func() bool {
		return strings.Contains(fmt.Sprint(blockersOf(cluster, remoteNode)), "None of their accounts can start here")
	})
}
