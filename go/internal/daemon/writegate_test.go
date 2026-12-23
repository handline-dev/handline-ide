package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The local server and the runners' links share the master's one write gate, so a handover's hold refuses both and its drain counts
// the writes of both.
func TestEveryWriteOfTheMasterPassesItsOneGate(t *testing.T) {
	t.Parallel()
	dir, err := os.MkdirTemp("", "hl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	d, err := Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"),
		Auth: fakeAuth{key: "k"}, Log: t.Logf})
	if err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skipf("this environment will not bind a socket: %v", err)
		}
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if d.local.Gate != &d.master.writes || d.newServer("network").Gate != &d.master.writes || d.nodes.Gate != &d.master.writes {
		t.Fatal("a server or the runners' links has a gate of its own, or none")
	}
	if d.local.Event == nil || d.newServer("network").Event == nil {
		t.Fatal("a server keeps no events: a write's rpc_write and the founder key's trace are lost")
	}
	d.master.hold("moving")
	if err := d.master.writes.Enter(); err == nil || !strings.Contains(err.Error(), "moving") {
		t.Fatalf("a write while held: %v", err)
	}
}
