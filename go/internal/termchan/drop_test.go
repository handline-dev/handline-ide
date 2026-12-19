package termchan

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/protocol/rpc"
)

func ownerConn() *rpc.Conn {
	return &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "person", Info: map[string]any{"kind": "person", "name": "casey"}}}
}

func dropAll(t *testing.T, e *Env, c *rpc.Conn, handle, name, body string) (string, error) {
	t.Helper()
	got, err := e.Drop(c, handle, drops.Chunk{Name: name, Bytes: int64(len(body)), Data: []byte(body)})
	if err != nil {
		return "", err
	}
	p, _ := got["path"].(string)
	return p, nil
}

// The owner's file dropped on a shell here is kept in this machine's drops folder and its path answered; a member, an agent's own
// terminal and a command that has ended are refused.
func TestADropOnAShellHereIsKeptAndOnlyTheOwnersIsTaken(t *testing.T) {
	r, h, _ := shellRig(t)
	got, _ := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	sh := got.(map[string]any)["terminal"].(string)
	p, err := dropAll(t, r.e, ownerConn(), sh, "AuthKey.p8", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "secret" || !strings.HasPrefix(p, r.e.Drops.Dir) || !strings.HasSuffix(p, "/AuthKey.p8") {
		t.Fatalf("kept at %s: %q", p, b)
	}
	if _, err := dropAll(t, r.e, person("kim"), sh, "a", "x"); gate(t, err) != "role" {
		t.Fatalf("a member's drop: %v", err)
	}
	var re *rpc.Error
	if _, err := dropAll(t, r.e, ownerConn(), "%1", "a", "x"); !errors.As(err, &re) || re.Data["what"] != "terminal" {
		t.Fatalf("a drop on an agent's own terminal: %v", err)
	}
	h.ended = map[string]term.PaneRun{sh: {Dead: true}}
	if _, err := dropAll(t, r.e, ownerConn(), sh, "a", "x"); gate(t, err) != "state" {
		t.Fatalf("a drop on a window whose command ended: %v", err)
	}
	h.ended = nil
	_, err = r.e.Drop(ownerConn(), sh, drops.Chunk{Name: "big.mov", Bytes: drops.MaxBytes + 1, Data: []byte("x")})
	if gate(t, err) != "limit" || !strings.Contains(err.Error(), "100.0 MB") {
		t.Fatalf("over the cap: %v", err)
	}
}

// A window's drops go when shell.close closes it, and the sweep (the daemon's start, each look after) removes those of a window gone.
func TestADropGoesWithItsWindow(t *testing.T) {
	r, h, _ := shellRig(t)
	open := func() string {
		got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)["terminal"].(string)
	}
	a, b := open(), open()
	pa, _ := dropAll(t, r.e, ownerConn(), a, "a", "a")
	pb, _ := dropAll(t, r.e, ownerConn(), b, "b", "b")
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": a}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pa); !os.IsNotExist(err) {
		t.Fatal("a closed shell's drop stays")
	}
	delete(h.panes, b) // it ended while the daemon was down
	h.ended = map[string]term.PaneRun{}
	r.e.SweepDrops()
	if _, err := os.Stat(pb); !os.IsNotExist(err) {
		t.Fatal("the drop of a window gone stays after the sweep")
	}
}

// A run's drop is masked in the output its agent is told, which is read once its command ends: it stays until the window closes.
func TestARunsDropIsMaskedAndGoesWhenItEnds(t *testing.T) {
	r, h, _ := shellRig(t)
	got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "./send.sh", "block": "12:1"})
	if err != nil {
		t.Fatal(err)
	}
	run := got.(map[string]any)["terminal"].(string)
	key := "key file\nfake key text for the mask test, line one\nend of key"
	p, err := dropAll(t, r.e, ownerConn(), run, "AuthKey.p8", key)
	if err != nil {
		t.Fatal(err)
	}
	h.out = []string{"fake key text for the mask test, line one", "sent"}
	if tail := r.e.Tail(run, 10); strings.Contains(strings.Join(tail, "\n"), "fake key text") || tail[1] != "sent" {
		t.Fatalf("the tail an agent is told: %q", tail)
	}
	h.ended = map[string]term.PaneRun{run: {Dead: true}}
	r.e.SweepDrops()
	if _, err := os.Stat(p); err != nil {
		t.Fatal("the drop of a run whose output is not told yet was removed")
	}
	if tail := r.e.Tail(run, 10); strings.Contains(strings.Join(tail, "\n"), "fake key text") {
		t.Fatalf("the tail once the command ended: %q", tail)
	}
	delete(h.panes, run)
	r.e.SweepDrops()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("the drop of a run window closed stays")
	}
}

// A drop on a runner's window goes to that runner over its link, as one call per chunk, and its answer comes back as it is.
func TestADropOnARunnersWindowGoesToTheRunner(t *testing.T) {
	r, _, _ := shellRig(t)
	rl := &callRelay{reply: map[string]any{"accepted": true, "upload": "u", "received": int64(1), "path": "/there/a"}}
	r.e.Relay = rl
	got, err := r.e.Drop(ownerConn(), "n1:%7", drops.Chunk{Name: "a", Bytes: 1, Data: []byte("a")})
	if err != nil || got["path"] != "/there/a" || rl.node != "n1" || rl.method != "runner.drop" || rl.params["handle"] != "%7" || rl.params["data"] != "YQ==" {
		t.Fatalf("sent %s %s %v; got %v %v", rl.node, rl.method, rl.params, got, err)
	}
	rl.err = errors.New("node n1 is not linked to this main computer")
	if _, err := r.e.Drop(ownerConn(), "n1:%7", drops.Chunk{Name: "a", Bytes: 1, Data: []byte("a")}); gate(t, err) != "state" {
		t.Fatalf("a runner not reached: %v", err)
	}
}

// terminal.where names the machine of a window and whether it is the caller's.
func TestTerminalWhere(t *testing.T) {
	r, _, _ := shellRig(t)
	r.e.Where = func(_ *rpc.Conn, node string) (string, bool, error) { return "machine of " + node, node == "", nil }
	got, err := r.e.where(person("casey"), map[string]any{"terminal": "%1"})
	if m, _ := got.(map[string]any); err != nil || m["machine"] != "machine of " || m["here"] != true || m["terminal"] != "%1" {
		t.Fatalf("a window here: %v %v", got, err)
	}
	if _, err := r.e.where(person("casey"), map[string]any{"terminal": "%9"}); err == nil {
		t.Fatal("a handle the host does not list")
	}
}

type callRelay struct {
	node, method string
	params       map[string]any
	reply        map[string]any
	err          error
}

func (c *callRelay) Stream(string, string, map[string]any, func(map[string]any), func()) (map[string]any, string, func(), error) {
	return nil, "", nil, errors.New("no stream")
}

func (c *callRelay) Call(node, method string, params map[string]any) (map[string]any, error) {
	c.node, c.method, c.params = node, method, params
	return c.reply, c.err
}
