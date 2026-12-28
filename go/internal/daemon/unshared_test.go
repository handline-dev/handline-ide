package daemon

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// node.sessions.stop is the machine's own person's, and the owner's for any machine: another person is refused and nothing is taken;
// the machine's person takes back a session whose person it no longer shares with.
func TestStopSessionsIsTheMachinesPersonsOrTheOwners(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range []sqltext.SQL{
		"INSERT INTO people(id, role, display_name, created_at) VALUES(2, 'member', 'Bo', 1), (3, 'member', 'Cy', 1), (4, 'member', 'Di', 1)",
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_n1', 'p2', 'box', 'h1', 1)",
		"INSERT INTO nodes(id, joined_at, working, device, person) VALUES('n1', 1, 1, 'dev_n1', 2)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w/shop', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'ann', 'p3', 0), (2, 1, 'ben', 'p3', 0), (3, 1, 'cat', 'p3', 0)",
		"INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('a1', 'n1', '%1', 1), ('a2', 'n1', '%2', 1), ('a3', 'n1', '%3', 1)",
	} {
		storetest.Exec(t, db, q)
	}
	reg := nodes.New(db, t.TempDir())
	reg.Self = "m0"
	reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil }
	d := &Daemon{db: db, nodes: reg, cfg: Config{Log: func(string, ...any) {}}}
	call := func(c *rpc.Conn, agent string) (any, error) {
		return d.stopSessions(c, map[string]any{"node": "n1", "agents": []any{agent}})
	}
	other := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p4", Role: "member"}}
	if _, err := call(other, "a1"); err == nil {
		t.Fatal("another person took a session back")
	}
	if on, _ := reg.SessionsOn("n1"); len(on) != 3 {
		t.Fatalf("a refused call took sessions: %v", on)
	}
	own := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p2", Role: "member"}}
	got, err := call(own, "a1")
	if err != nil || len(got.(map[string]any)["taken"].([]string)) != 1 {
		t.Fatalf("the machine's person: %v (%v)", got, err)
	}
	owner := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}}
	if got, err := call(owner, "a2"); err != nil || len(got.(map[string]any)["taken"].([]string)) != 1 {
		t.Fatalf("the owner: %v (%v)", got, err)
	}
	if on, _ := reg.SessionsOn("n1"); len(on) != 1 {
		t.Fatalf("left %v", on)
	}
}
