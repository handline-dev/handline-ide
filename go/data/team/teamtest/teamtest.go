// Package teamtest seeds a test home's workspaces and agents as rows. An agent is named by its workspace and name, ws/agent; a bare
// ws is that workspace's lead, named lead, as the word ws names it (addr.Resolve).
package teamtest

import (
	"context"
	"database/sql"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// DB is home's database, made from the test template (with the owner, p1) when it has none yet. Its shared handle is closed when the
// test ends.
func DB(t testing.TB, home string) *sql.DB {
	t.Helper()
	path := paths.DBFile(home)
	if _, err := os.Stat(path); err != nil {
		d, err := storetest.OpenAt(t, path)
		if err != nil {
			t.Fatal(err)
		}
		d.Close()
	}
	d, err := store.Shared(path)
	if err != nil {
		t.Fatal(err)
	}
	storetest.Usage(t, d) // the owner's store, where the people's records go
	// Closed once, by the first caller's cleanup, which runs after the cleanups registered later (a rig's waits for its work).
	if _, again := closing.LoadOrStore(path, true); !again {
		t.Cleanup(func() { storetest.ForgetShared(path); closing.Delete(path) })
	}
	return d
}

// closing is the homes whose database a test closes at its end.
var closing sync.Map

// Seed registers each agent in home, leads first, with the defaults a new agent gets.
func Seed(t testing.TB, home string, agents ...string) *sql.DB {
	t.Helper()
	d := DB(t, home)
	sorted := append([]string(nil), agents...)
	sort.SliceStable(sorted, func(i, j int) bool { return !strings.Contains(sorted[i], "/") && strings.Contains(sorted[j], "/") })
	for _, n := range sorted {
		ws, agent := split(t, n)
		if err := add(d, ws, agent); err != nil {
			t.Fatalf("seed %s: %v", n, err)
		}
		if err := os.MkdirAll(paths.AgentDir(home, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

// split is the workspace and agent name of a seeded name; agent is "" for a bare ws, its lead.
func split(t testing.TB, name string) (ws, agent string) {
	t.Helper()
	if strings.Contains(name, ".") {
		t.Fatalf("teamtest: %q: name an agent as ws/agent", name)
	}
	ws, agent, _ = strings.Cut(name, "/")
	return ws, agent
}

func add(d *sql.DB, ws, agent string) error {
	if _, err := d.Exec("INSERT OR IGNORE INTO workspaces(name, folder, session_mode, created_at) VALUES(?, '', 'chat', 0)", ws); err != nil {
		return err
	}
	var wsID int64
	var lead sql.NullInt64
	if err := d.QueryRow("SELECT id, lead FROM workspaces WHERE name = ?", ws).Scan(&wsID, &lead); err != nil {
		return err
	}
	isLead := agent == ""
	if isLead {
		if lead.Valid {
			return nil
		}
		agent = "lead"
	}
	res, err := d.ExecContext(context.Background(), "INSERT OR IGNORE INTO agents(workspace, name, owner, model, effort, created_at) "+
		"VALUES(?, ?, 'p1', 'sonnet', 'medium', 0)",
		wsID, agent)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 && isLead {
		id, _ := res.LastInsertId()
		_, err = d.Exec("UPDATE workspaces SET lead = ? WHERE id = ?", id, wsID)
	}
	return err
}

// settable are the agents columns Set can set, besides repo.
var settable = []sqltext.SQL{"vendor", "model", "effort", "mode", "account", "schedules", "sandbox", "sandbox_allow", "context_tokens", "role",
	"session_mode", "enabled", "chrome", "mcp_config", "compact_at_task_end", "look", "owner", "folder"}

// Set seeds agent (when it is not there yet) and sets its settings, given as key, value pairs of agents columns: repo is its
// workspace's folder, role its task role; a nil value is the default.
func Set(t testing.TB, home, agent string, kv ...any) {
	t.Helper()
	d := Seed(t, home, agent)
	if len(kv)%2 != 0 {
		t.Fatalf("teamtest.Set %s: an odd number of key, value arguments", agent)
	}
	ws, name := split(t, agent)
	where := sqltext.SQL("workspace = (SELECT id FROM workspaces WHERE name = ?) AND name = ?")
	args := []any{ws, name}
	if name == "" {
		where = "id = (SELECT lead FROM workspaces WHERE name = ?)"
		args = []any{ws}
	}
	for i := 0; i < len(kv); i += 2 {
		k, v := kv[i].(string), kv[i+1]
		if b, ok := v.(bool); ok {
			v = map[bool]int{true: 1, false: 0}[b]
		}
		var err error
		switch k {
		case "repo":
			_, err = d.Exec("UPDATE workspaces SET folder = ? WHERE name = ?", v, ws)
		default:
			i := slices.IndexFunc(settable, func(col sqltext.SQL) bool { return string(col) == k })
			if i < 0 {
				t.Fatalf("teamtest.Set %s: no settable column %s", agent, k)
			}
			_, err = d.ExecContext(context.Background(), string("UPDATE agents SET "+settable[i]+" = ? WHERE "+where), append([]any{v}, args...)...)
		}
		if err != nil {
			t.Fatalf("teamtest.Set %s %s: %v", agent, k, err)
		}
	}
}

// AccountDir gives the account named name a row in home's database, when it has none, and is its folder (paths.AccountDir), which
// the caller makes.
func AccountDir(t testing.TB, home, name string) string {
	t.Helper()
	if _, err := DB(t, home).Exec("INSERT INTO accounts(name, owner, created_at) VALUES(?, 'p1', 0) ON CONFLICT(name) DO NOTHING", name); err != nil {
		t.Fatal(err)
	}
	return paths.AccountDir(home, name)
}

// Account gives the account named name a row in home's database, when it has none, and is name: its folder is then by key.
func Account(t testing.TB, home, name string) string {
	t.Helper()
	AccountDir(t, home, name)
	return name
}

// Key is the key of the agent name names in home (ws/agent, or ws for its lead); a word no agent has (human, nobody) comes back as it is, and
// human is the owner's key, p1.
func Key(t testing.TB, home, name string) string {
	t.Helper()
	DB(t, home)
	return paths.WhoKey(home, name)
}

// WorkspaceKey is the key of the workspace named name in home.
func WorkspaceKey(t testing.TB, home, name string) string {
	t.Helper()
	k, err := paths.WorkspaceKeyIn(DB(t, home), name)
	if err != nil || k == "" {
		t.Fatalf("no workspace %s: %v", name, err)
	}
	return k
}

// Names is each agent's key in home by the name Seed takes for it: ws for a workspace's lead, ws/agent for any other. Empty when home
// has no database.
func Names(home string) map[string]string {
	out := map[string]string{}
	d, err := store.SharedIfThere(paths.DBFile(home))
	if d == nil || err != nil {
		return out
	}
	rows, err := d.Query(`SELECT CASE WHEN w.lead = a.id THEN w.name ELSE w.name || '/' || a.name END, 'a' || a.id
		FROM agents a JOIN workspaces w ON w.id = a.workspace`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n, k string
		if rows.Scan(&n, &k) == nil {
			out[n] = k
		}
	}
	return out
}
