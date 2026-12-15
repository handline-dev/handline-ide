package cmdruns

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/storetest"
)

// A person's command keeps the end of its window's rows, at most maxOutput characters, read OutputRows deep; another run keeps none and is
// told with its last TailRows.
func TestAPersonsCommandKeepsTheEndOfItsRows(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	mine, _ := db.AddRequest(q, db.NewRequest{Requester: actor.OwnerKey, Target: "bob", Body: "!make", Kind: "say", State: "done"})
	theirs, _ := db.AddRequest(q, db.NewRequest{Requester: "bob", Target: actor.OwnerKey, Body: "!make", Kind: "say"})
	a, _ := Start(q, BangBlock(mine), "%1", "bob", "make", 1000)
	b, _ := Start(q, BangBlock(theirs), "%2", "bob", "make", 1000)
	panes := map[string]term.PaneRun{"%1": {Tag: a.Tag(), Dead: true, DeadTime: 1001}, "%2": {Tag: b.Tag(), Dead: true, DeadTime: 1001}}
	var asked []int
	rows := append([]string{strings.Repeat("x", maxOutput)}, "last row")
	tail := func(_ string, n int) []string { asked = append(asked, n); return rows }
	if err := Settle(q, answer(panes), 1002, Telling(tail)); err != nil {
		t.Fatal(err)
	}
	got, _ := OfBlocks(q, Block{Message: mine})
	if out := []rune(got[0].Output); len(out) != maxOutput || !strings.HasSuffix(got[0].Output, "x\nlast row") {
		t.Fatalf("kept %d characters", len(out))
	}
	other, _ := OfBlocks(q, Block{Message: theirs})
	var told int
	if err := q.QueryRow("SELECT COUNT(*) FROM requests WHERE requester = ? AND target = 'bob'", db.NoticeRequester).Scan(&told); err != nil {
		t.Fatal(err)
	}
	if other[0].Output != "" || told != 1 || len(asked) != 2 || asked[0] != OutputRows {
		t.Fatalf("output %q told %d asked %v", other[0].Output, told, asked)
	}
}

// A stopped command is carried as stopped, with no rows.
func TestAStoppedPersonsCommandIsCarriedAsStopped(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	rid, _ := db.AddRequest(q, db.NewRequest{Requester: actor.OwnerKey, Target: "bob", Body: "!sleep 9", Kind: "say", State: "done"})
	if _, err := Start(q, BangBlock(rid), "%1", "bob", "sleep 9", 1000); err != nil {
		t.Fatal(err)
	}
	if err := Settle(q, answer(map[string]term.PaneRun{}), 1002, Telling(nil)); err != nil {
		t.Fatal(err)
	}
	if err := Carry(q, "alice", 7); err != nil {
		t.Fatal(err)
	}
	if err := Carry(q, "bob", 8); err != nil {
		t.Fatal(err)
	}
	if other, _ := Carried(q, 7); other != "" {
		t.Fatalf("another agent's message carries it: %q", other)
	}
	if got, _ := Carried(q, 8); got != "Before this, the founder ran in your worktree: `sleep 9`, stopped" {
		t.Fatalf("%q", got)
	}
}
