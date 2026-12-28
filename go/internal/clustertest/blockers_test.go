package clustertest

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// The agent CLIs onlyCLIs puts on the PATH: one that says nothing, and one whose usage answer is that its login is refused.
const (
	silentCLI  = "#!/bin/sh\nexit 0\n"
	refusedCLI = "#!/bin/sh\nread l\necho '" + `{"type":"control_response","response":{"subtype":"error","request_id":"req_1","error":"401 unauthorized"}}` + "'\n"
)

// onlyCLIs is a cluster whose PATH has the programs the daemon needs and the agent CLIs given, claude among them, each the script stub,
// so a test says what is installed whatever this machine has.
func onlyCLIs(t *testing.T, stub string, clis ...string) Opts {
	t.Helper()
	dir := t.TempDir()
	for _, p := range []string{"tmux", "git"} {
		at, err := exec.LookPath(p)
		if err != nil {
			t.Skip(p + " is not installed")
		}
		if err := os.Symlink(at, filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range clis {
		put(t, filepath.Join(dir, c), stub, 0o755)
	}
	return Opts{Env: []string{"PATH=" + dir + ":/usr/bin:/bin:/usr/sbin:/sbin"}, Flags: []string{"-claude", filepath.Join(dir, "claude")}}
}

// login puts an account folder of vendor, logged in, on n: files of the test's own.
func login(t *testing.T, n *cluster.Node, name, vendor string) {
	t.Helper()
	acct := filepath.Join(paths.AccountsDir(n.Home), name)
	files := map[string]string{filepath.Join(".claude", ".claude.json"): `{"oauthAccount":{"emailAddress":"` + name + `@example.com"}}`}
	if vendor == "codex" {
		files = map[string]string{"vendor": "codex", filepath.Join(".codex", "auth.json"): "{}"}
	}
	for f, body := range files {
		put(t, filepath.Join(acct, f), body, 0o600)
	}
}

// put writes body to path, its folder made first.
func put(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = os.WriteFile(path, []byte(body), mode)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// codexLogin has account cx of Codex logged in on n, in the folder a login of it there makes.
func codexLogin(t *testing.T, c *cluster.Cluster, n *cluster.Node) {
	t.Helper()
	if _, err := c.Master.Call("account.add", map[string]any{"account": "cx", "vendor": "codex", "request_id": "bl-add"}); err != nil {
		t.Fatal(err)
	}
	folder, err := team.NewLoginFolder(board(t, c), joined.NodeIDOf(n.Home), "cx")
	if err != nil || folder == "" {
		t.Fatalf("no login folder for cx: %q %v", folder, err)
	}
	login(t, n, folder, "codex")
}

// board is the master's board, which its daemon writes too.
func board(t *testing.T, c *cluster.Cluster) *sql.DB {
	t.Helper()
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	return q
}

// personStore is the store of person on the master, opened beside the daemon that writes it too.
func personStore(t *testing.T, c *cluster.Cluster, person string) *sql.DB {
	t.Helper()
	q, err := sql.Open("sqlite", "file:"+store.PersonStorePath(c.Master.Home, person)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	return q
}

// agentOn puts agent id of vendor, with no session, on a workspace of its own on machine node.
func agentOn(t *testing.T, c *cluster.Cluster, id int, vendor, node string) {
	t.Helper()
	q := board(t, c)
	for _, s := range []storetest.Stmt{storetest.Q("INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(?, 'shop' || ? || '', ?, 1, ?)", id, id, t.TempDir(), node), storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at, vendor) VALUES(?, ?, 'bob' || ? || '', 'p1', 1, ?)", id, id, id, vendor)} {
		if _, err := q.Exec(string(s.Text), s.Args...); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// blockersOf is node's blockers as "kind all agents", nil while the master has not heard it.
func blockersOf(c *cluster.Cluster, node string) []string {
	r := row(c.Master, node)
	if r == nil || r["version"] == nil {
		return nil
	}
	out := []string{}
	list, _ := r["blockers"].([]any)
	for _, v := range list {
		b, _ := v.(map[string]any)
		out = append(out, fmt.Sprint(b["kind"], " ", b["text"], " ", b["all"], " ", b["agents"]))
	}
	return out
}

// A runner with a Codex login alone is stopped by nothing while its agents are Codex, and is turned Off and On; one whose only Claude
// login was refused says so with the agent that waits for it.
func TestARunnersLoginStopsOnlyTheAgentsThatNeedIt(t *testing.T) {
	t.Parallel()
	o := onlyCLIs(t, refusedCLI, "claude", "codex")
	o.Runners = 2
	c := Start(t, o)
	cx, cl := joined.NodeIDOf(c.Runners[0].Home), joined.NodeIDOf(c.Runners[1].Home)
	codexLogin(t, c, c.Runners[0])
	login(t, c.Runners[1], "cl", "claude")
	agentOn(t, c, 91, "codex", cx)
	agentOn(t, c, 92, "claude", cl)
	is := func(node, want string) func() bool {
		return func() bool { b := blockersOf(c, node); return b != nil && fmt.Sprint(b) == want }
	}
	waitFor(t, "free Codex-only runner", is(cx, "[]"))
	waitFor(t, "refused Claude login named on the other", is(cl, "[login Claude login refused true [bob92]]"))
	for _, on := range []bool{false, true} {
		if _, err := c.Master.Call("setting.set", map[string]any{"key": "on", "device": cx, "value": on, "request_id": fmt.Sprint("bl-", on)}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "free Codex-only runner, its switch moved", func() bool { return row(c.Master, cx)["on"] == on && is(cx, "[]")() })
	}
}

// A Codex agent of the master's own workspace asks nothing of a runner without codex.
func TestAnAgentElsewhereStopsNoRunner(t *testing.T) {
	t.Parallel()
	c := Start(t, onlyCLIs(t, silentCLI, "claude"))
	node := joined.NodeIDOf(c.Runners[0].Home)
	login(t, c.Runners[0], "cl", "claude")
	agentOn(t, c, 91, "codex", joined.NodeIDOf(c.Master.Home))
	agentOn(t, c, 92, "claude", joined.NodeIDOf(c.Master.Home))
	waitFor(t, "runner stopped by nothing", func() bool { b := blockersOf(c, node); return b != nil && len(b) == 0 })
}
