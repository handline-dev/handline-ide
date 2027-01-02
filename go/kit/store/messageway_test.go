package store

import (
	"path/filepath"
	"testing"
)

// A message that was typed and never seen to arrive goes on as written, one only handed over waits again, and the old ledger is gone.
func TestTheMessageWayMigrationKeepsWhatWasTyped(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	board, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	board.Close()
	undo(t, p, 295, "ALTER TABLE wake_launches ADD COLUMN shown_before INTEGER", "ALTER TABLE wake_launches ADD COLUMN notices TEXT",
		"INSERT INTO board_requests(id, ts, requester, target, body, kind, state, delivered_at, typed_at, landed_at) VALUES"+
			"(1, 1, 'a1', 'a2', 'typed', 'say', 'queued', 5, 5, NULL), (2, 1, 'a1', 'a2', 'handed over', 'say', 'queued', 5, NULL, NULL), "+
			"(3, 1, 'a1', 'a2', 'landed', 'say', 'landed', 5, 5, 6), (4, 1, 'a1', 'p1', 'to a person', 'say', 'queued', 5, NULL, NULL), "+
			"(5, 1, 'a1', 'a3', 'a start under way', 'say', 'queued', 5, NULL, NULL)",
		"INSERT INTO wake_launches(agent, id, request, moved, at, notices) VALUES('a3', 'w', 5, '', 5, '[]')",
		"INSERT INTO cursors(name, row_id, updated) VALUES('send:a2:request:1', 1, 5), ('restart-arrived:a2:request:1', 1, 5), ('notify:a2', 1, 5)")
	db, want := reopened(t, p)
	defer db.Close()
	want("SELECT group_concat(id || ':' || COALESCE(sending, '-') || ':' || COALESCE(send_op, '-') || ':' || COALESCE(delivered_at, '-'), ' ') FROM (SELECT * FROM board_requests ORDER BY id)",
		"1:sent:request:1:5 2:-:-:- 3:-:-:5 4:-:-:5 5:sent:wake:5:5")
	want("SELECT group_concat(name) FROM cursors", "notify:a2")
}
