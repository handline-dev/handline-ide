package daemon

import (
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// A terminal is here for a caller on the daemon's unix socket when it runs on this machine, and for a caller over the network when it
// runs on the machine that caller's device joined as; a phone, on no machine, is never here.
func TestTerminalWhereTellsTheCallersOwnMachine(t *testing.T) {
	d := startNet(t)
	for _, q := range []string{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_air', 'p1', 'MacBook Air', 'h1', 1)",
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_phone', 'p1', 'iPhone', 'h2', 1)",
		"INSERT INTO nodes(id, joined_at, working, device) VALUES('n-air', 1, 1, 'dev_air')",
	} {
		if _, err := d.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	local := &rpc.Conn{}
	air := &rpc.Conn{Remote: "100.1.2.3:5", Caller: rpc.Caller{Info: map[string]any{"device": "dev_air"}}}
	phone := &rpc.Conn{Remote: "100.1.2.4:5", Caller: rpc.Caller{Info: map[string]any{"device": "dev_phone"}}}
	for _, c := range []struct {
		conn       *rpc.Conn
		node, name string
		here       bool
	}{
		{local, "", d.ownName(), true},
		{local, "n-air", "MacBook Air", false},
		{air, "n-air", "MacBook Air", true},
		{air, "", d.ownName(), false},
		{phone, "", d.ownName(), false},
	} {
		name, here, err := d.terminalWhere(c.conn, c.node)
		if err != nil || name != c.name || here != c.here {
			t.Errorf("node %q for %q: %q %v %v, want %q %v", c.node, c.conn.Remote, name, here, err, c.name, c.here)
		}
	}
}
