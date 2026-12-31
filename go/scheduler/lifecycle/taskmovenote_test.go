package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/workrefs"
)

func TestMoveNoteReportsAResolvedRestoreFailure(t *testing.T) {
	const failed = true
	const restored = false
	m, _, _ := newManager(t)
	if _, err := m.Q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)"); err != nil {
		t.Fatal(err)
	}
	row, _, err := actions.Begin(m.Q, actions.KindTaskMove, "t1", "one", "wait", map[string]any{"from": "source", "to": "target", "claim": 0}, 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = actions.End(m.Q, row.ID, actions.Done, "Moved from source to target. Uncommitted edits came along.", 2)
	if err != nil {
		t.Fatal(err)
	}
	pin := workrefs.Pin{Task: 1, Claim: 2, Edits: "snapshot", EditsRef: workrefs.EditsRef(1, 0)}
	if got := m.taskMoveNote(pin, failed); got != "Uncommitted edits stayed on source." {
		t.Fatalf("failure %q", got)
	}
	if got := m.taskMoveNote(pin, failed); got != "Uncommitted edits stayed on source." {
		t.Fatalf("retry %q", got)
	}
	var count int
	if err := m.Q.QueryRow("SELECT COUNT(*) FROM task_comments WHERE task_id = 1").Scan(&count); err != nil || count != 1 {
		t.Fatalf("comments %d: %v", count, err)
	}
	if got := m.taskMoveNote(pin, restored); !strings.Contains(got, "came along") {
		t.Fatalf("recovery %q", got)
	}
	if err := m.Q.QueryRow("SELECT COUNT(*) FROM task_comments WHERE task_id = 1").Scan(&count); err != nil || count != 2 {
		t.Fatalf("comments %d: %v", count, err)
	}
	cleared := workrefs.Pin{Task: 1, Claim: 1}
	if got := m.taskMoveNote(cleared, restored); got != "Uncommitted edits were not carried from source." {
		t.Fatalf("cleared snapshot: %q", got)
	}
}
