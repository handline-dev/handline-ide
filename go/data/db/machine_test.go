package db

import (
	"os"
	"testing"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestANodeIDIsMadeOnceKeptInItsFileAndSeededFromTheOldMetaRow(t *testing.T) {
	q, home := open(t), t.TempDir()
	a, err := NodeID(home, q)
	if err != nil || len(a) != 16 {
		t.Fatalf("%q %v", a, err)
	}
	if b, _ := NodeID(home, q); b != a {
		t.Fatalf("a second ask made another: %q %q", a, b)
	}
	if st, err := os.Stat(joined.NodeIDFile(home)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", st, err)
	}

	home = t.TempDir()
	if err := SetMeta(q, machineIDKey, "abababababababab"); err != nil {
		t.Fatal(err)
	}
	if id, _ := NodeID(home, q); id != "abababababababab" {
		t.Fatalf("the id daemon.status showed changed: %q", id)
	}
	if _, ok, _ := Meta(q, machineIDKey); ok {
		t.Fatal("the meta row that seeded it is still there")
	}
	if id := joined.NodeIDOf(home); id != "abababababababab" {
		t.Fatalf("the file is not what is kept: %q", id)
	}
	if id := joined.NodeIDOf(t.TempDir()); id != "" {
		t.Fatalf("a home with none read as %q", id)
	}
}

func TestTheOwnNodeRowIsWrittenOnceUnderTheOwnerAndKeepsItsJoinTime(t *testing.T) {
	q := open(t)
	if err := KeepOwnNode(q, "n1", 10); err != nil {
		t.Fatal(err)
	}
	if err := KeepOwnNode(q, "n1", 20); err != nil {
		t.Fatal(err)
	}
	var n int
	var owner, person, joined, seen int64
	q.QueryRow("SELECT COUNT(*) FROM nodes").Scan(&n)
	q.QueryRow("SELECT id FROM people WHERE role = 'owner'").Scan(&owner)
	if err := q.QueryRow("SELECT person, joined_at, last_seen FROM nodes WHERE id = 'n1'").Scan(&person, &joined, &seen); err != nil {
		t.Fatal(err)
	}
	if n != 1 || person != owner || joined != 10 || seen != 20 {
		t.Fatalf("%d %d/%d %d %d", n, person, owner, joined, seen)
	}
}

// A node is named by its device; the master's own row before it has one by the computer's name; no row by none.
func TestANodeIsNamedByItsDevice(t *testing.T) {
	q := open(t)
	if err := KeepOwnNode(q, "n1", 10); err != nil {
		t.Fatal(err)
	}
	if got, err := NodeName(q, "n1", "Computer"); err != nil || got != "Computer" {
		t.Fatalf("own row with no device: %q %v", got, err)
	}
	for _, s := range []sqltext.SQL{"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_a', 'p1', 'Studio', 'h', 1)",
		"UPDATE nodes SET device = 'dev_a' WHERE id = 'n1'"} {
		if _, err := q.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := NodeName(q, "n1", "Computer"); got != "Studio" {
		t.Fatalf("with a device: %q", got)
	}
	if got, err := NodeName(q, "gone", "Computer"); err != nil || got != "" {
		t.Fatalf("no row: %q %v", got, err)
	}
}

// An agent mid-turn counts on the machine its session was placed on; one placed on none counts on this machine only.
func TestMidTurnOnCountsOpenRunningSessionsByMachine(t *testing.T) {
	q := open(t)
	on := func(node string, self bool) bool {
		t.Helper()
		got, err := MidTurnOn(q, node, self)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	const here, elsewhere = true, false
	if on("m0", here) {
		t.Fatal("no agent at all")
	}
	if _, err := q.Exec("INSERT INTO agent_state(agent, state, updated) VALUES('a1', 'RUNNING', 1)"); err != nil {
		t.Fatal(err)
	}
	if !on("m0", here) || on("r1", elsewhere) {
		t.Fatal("a session placed on no machine runs on this one only")
	}
	if _, err := q.Exec("UPDATE agent_state SET node = 'r1'"); err != nil {
		t.Fatal(err)
	}
	if on("m0", here) || !on("r1", elsewhere) {
		t.Fatal("a session on r1")
	}
	for _, change := range []sqltext.SQL{"UPDATE agent_state SET state = 'IDLE'", "UPDATE agent_state SET state = 'RUNNING', closed_at = 5"} {
		if _, err := q.Exec(string(change)); err != nil {
			t.Fatal(err)
		}
		if on("r1", elsewhere) {
			t.Fatalf("after %s", change)
		}
	}
}
