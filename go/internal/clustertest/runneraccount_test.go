package clustertest

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// An account logged in on a person's own machine only, the runner, is logged in: accounts.list shows it so, an agent there is moved to
// it, its usage is read there when asked, and no alert asks for its login, the master started again while the runner is away included.
func TestAnAccountLoggedInOnARunnerOnlyIsLoggedIn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stub, asked := filepath.Join(dir, "claude"), filepath.Join(dir, "asked")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"$CLAUDE_CONFIG_DIR\" >> '"+asked+"'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := Start(t, Opts{Flags: []string{"-claude", stub}})
	runner := joined.NodeIDOf(c.Runners[0].Home)
	folder := filepath.Join(paths.AccountsDir(c.Runners[0].Home), paths.Unregistered, "solo", ".claude")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"solo@example.com"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Master.Call("account.add", map[string]any{"account": "nowhere", "request_id": "ra-add"}); err != nil {
		t.Fatal(err)
	}
	account := func(name string) map[string]any {
		got, err := c.Master.Call("accounts.list", map[string]any{"usage": true})
		if err != nil {
			return nil
		}
		rows, _ := got["accounts"].([]any)
		for _, x := range rows {
			if a, _ := x.(map[string]any); a["name"] == name {
				return a
			}
		}
		return nil
	}
	waitFor(t, "the account logged in on the runner", func() bool { return account("solo")["login_state"] == "ok" })
	a := account("solo")
	if machines, _ := a["machines"].([]any); !slices.Equal(machines, []any{runner}) || a["not_picked"] != nil {
		t.Fatalf("on %v, not picked %v", a["machines"], a["not_picked"])
	}
	if a := account("nowhere"); a["login_state"] != "needs_login" {
		t.Fatalf("an account logged in nowhere: %v", a)
	}

	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	for _, s := range []string{
		fmt.Sprintf("INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(90, 'shop', '%s', 1, '%s')", dir, runner),
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(90, 90, 'bob', 'p1', 1)",
		"INSERT INTO agent_state(agent, state, updated, closed_at) VALUES('a90', 'IDLE', 1, 1)",
	} {
		if _, err := q.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	got, err := c.Master.Call("agent.move", map[string]any{"agent": "bob", "account": "solo", "request_id": "ra-move"})
	if said, _ := got["said"].(string); err != nil || !strings.Contains(said, "its next wake starts it on solo") {
		t.Fatalf("the move: %v %v", got, err)
	}

	reads := func() int {
		b, _ := os.ReadFile(asked)
		return strings.Count(string(b), filepath.Join("solo", ".claude"))
	}
	waitFor(t, "a first read of its usage on the runner", func() bool { return reads() > 0 })
	before := reads()
	if _, err := c.Master.Call("account.read_usage", map[string]any{"account": "solo", "request_id": "ra-read"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the read asked for", func() bool { return reads() > before })

	if err := c.Runners[0].Stop(); err != nil {
		t.Fatal(err)
	}
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	need := func(name string) bool {
		_, ok, err := db.Meta(q, db.LoginNeedPrefix+name)
		return err == nil && ok
	}
	waitFor(t, "the login watch's alert for the account logged in nowhere", func() bool { return need("nowhere") })
	if need("solo") || account("solo")["login_state"] != "ok" {
		t.Fatalf("with its machine away since the master started: alert %v, %v", need("solo"), account("solo")["login_state"])
	}
}
