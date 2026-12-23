package daemon

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/cmdruns"
)

// A person's shell and a command beside an agent whose worktree is on a runner open in the runner's own terminal host: the master
// reads the command's output and its end over the link, and closes the shell there.
func TestAShellAndACommandBesideAnAgentOnARunnerOpenOnTheRunner(t *testing.T) {
	t.Parallel()
	master, node, home, _ := masterAndRunner(t)
	repo := filepath.Join(home, "project")
	wt := repo + ".worktrees.noindex/bob"
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := master.db.Exec("UPDATE workspaces SET machine = ?, folder = ?", node, repo); err != nil {
		t.Fatal(err)
	}
	bob := teamtest.Key(t, master.cfg.Home, "bob")
	if _, err := master.db.Exec(`INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'IDLE', 0, ?)
		ON CONFLICT(agent) DO UPDATE SET worktree = excluded.worktree`, bob, wt); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(hangWait) // the master reads its workspaces' folders every few seconds
	for on, _ := master.nodes.MachineOf(wt); on != node && time.Now().Before(end); on, _ = master.nodes.MachineOf(wt) {
		time.Sleep(100 * time.Millisecond)
	}
	there := agenthost.Tmux(home)
	token, _ := pair(t, master, "app")
	app := helloAs(t, master, token)
	opened := func(id int, params string) (handle, pane string) {
		t.Helper()
		r := app.askFor(`{"jsonrpc":"2.0","id":`+strconv.Itoa(id)+`,"method":"shell.open","params":`+params+`}`, float64(id))
		res, _ := r["result"].(map[string]any)
		handle, _ = res["terminal"].(string)
		n, pane, ok := term.OnRunner(handle)
		if !ok || n != node {
			t.Fatalf("shell.open %s: %v", params, r)
		}
		if !there.ListTerminals()[pane] {
			t.Fatalf("%s is not a pane of the runner's host", handle)
		}
		return handle, pane
	}

	shell, pane := opened(2, `{"agent":"bob","request_id":"sh-1"}`)
	if a, ok := there.(term.Shells).PaneShell(pane); !ok || a != bob {
		t.Fatalf("the runner's pane %s is stamped %q", pane, a)
	}
	run, _ := opened(3, `{"agent":"bob","command":"echo ran-$((40+2))","block":"12:1","request_id":"run-1"}`)
	for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
		if err := master.tchan.SettleRuns(); err != nil {
			t.Fatal(err)
		}
		runs, _ := cmdruns.OfBlocks(master.db, cmdruns.Block{Message: 12})
		if len(runs) == 1 && runs[0].Terminal == run && runs[0].State == "done" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the run on the runner never ended done: %+v", runs)
		}
	}
	if tail := strings.Join(master.tchan.Tail(run, 10), "\n"); !strings.Contains(tail, "ran-42") {
		t.Fatalf("the run's output read over the link: %q", tail)
	}
	if r := app.askFor(`{"jsonrpc":"2.0","id":4,"method":"shell.close","params":{"terminal":"`+shell+`","request_id":"close-1"}}`, 4); r["result"] == nil {
		t.Fatalf("shell.close: %v", r)
	}
	if there.ListTerminals()[pane] {
		t.Fatalf("the shell %s is still open on the runner", pane)
	}
}
