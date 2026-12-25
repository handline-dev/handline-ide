package daemon

import (
	"errors"
	"testing"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// The chats kept on a machine are its person's own files: an owner reads any machine's, a member only those of a machine of their own,
// an agent only those of the person it works for, and the daemon's own read is not asked. A refused caller is refused each read.
func TestChatsAreReadByTheirMachinesPersonAndAnOwner(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // the owner's read below lists this folder's chats, none, never the real ones
	d := startNet(t)
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	kimKey, code := member(t, d, "Kim")
	kim := helloAs(t, d, joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	mine := rpcAs(kim, "device.pair", `{"request_id":"kim-pair"}`)["result"].(map[string]any)
	if r := joinAs(t, d, mine["code"].(string), "kim-box", "server", "n-kim"); r["result"] == nil {
		t.Fatalf("Kim's box joins: %v", r)
	}
	for _, q := range []sqltext.SQL{"INSERT INTO workspaces(id, name, folder, created_at) VALUES(91, 'shop', '/nowhere/shop', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(91, 91, 'bob', 'p1', 1)"} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.db.Exec("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(92, 91, 'kai', ?, 1)", kimKey); err != nil {
		t.Fatal(err)
	}

	self := joined.NodeIDOf(d.cfg.Home)
	device := func(person, role string) *rpc.Conn {
		return &rpc.Conn{Caller: rpc.Caller{Kind: "device", Key: person, Person: person, Role: role}}
	}
	agent := func(key string) *rpc.Conn {
		return &rpc.Conn{Caller: rpc.Caller{Kind: "agent", Key: key, Role: "agent"}}
	}
	for _, c := range []struct {
		who     string
		conn    *rpc.Conn
		machine string
		may     bool
	}{
		{"the daemon", nil, "", true}, {"the daemon", nil, "n-kim", true},
		{"an owner's device", device("p1", "owner"), "", true}, {"an owner's device", device("p1", "owner"), "n-kim", true},
		{"a member's device", device(kimKey, "member"), "", false}, {"a member's device", device(kimKey, "member"), self, false},
		{"a member's device", device(kimKey, "member"), "n-kim", true}, {"a member's device", device(kimKey, "member"), "n-none", false},
		{"the owner's agent", agent("a91"), "", true}, {"the owner's agent", agent("a91"), self, true},
		{"the owner's agent", agent("a91"), "n-kim", false},
		{"a member's agent", agent("a92"), "", false}, {"a member's agent", agent("a92"), "n-kim", true},
		{"a member's agent", agent("a92"), "n-none", false},
	} {
		err := d.chatsRefusal(c.conn, c.machine)
		var e *rpc.Error
		if !errors.As(err, &e) {
			e = nil
		}
		if c.may != (err == nil) || err != nil && (e == nil || e.Data["gate"] != "owner") {
			t.Errorf("%s reading the chats on %q: %v, want allowed %v", c.who, c.machine, err, c.may)
		}
	}

	for method, params := range map[string]string{"chats.list": `{}`, "chats.read": `{"id":"abcd1234"}`, "chats.search": `{"words":["key"]}`} {
		if r := rpcAs(kim, method, params); gate(r) != "owner" {
			t.Errorf("%s as Kim, of the main computer's chats: %v", method, r)
		}
	}
	if r := rpcAs(kim, "chats.list", `{"machine":"n-kim"}`); r["error"] == nil || gate(r) == "owner" {
		t.Errorf("Kim's own machine's chats, the machine not linked: %v", r)
	}
	if r := rpcAs(owner, "chats.list", `{}`); r["result"] == nil {
		t.Errorf("the owner lists the main computer's chats: %v", r)
	}
}
