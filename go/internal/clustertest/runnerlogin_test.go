package clustertest

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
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
