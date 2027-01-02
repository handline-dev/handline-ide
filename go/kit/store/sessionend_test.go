package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

func TestSessionEndMigrationKeepsPendingClosesAndTheNewestHandoff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.sqlite")
	board, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	board.Close()
	undo(t, path, 289, "DROP TABLE session_ends")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []sqltext.SQL{
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'HANDOFF', 1, 'pane')",
		"INSERT INTO cursors(name, row_id, updated) VALUES('close_pending:a1', 123, 10), ('close_pending:a1:start', 20, 10), ('close_pending:a1:since', 30, 10)",
		"INSERT INTO meta(name, value, updated) VALUES('close_pending:a1:resume', 'conversation', 10), ('close_pending:a1:restart', '{\"by\":\"daemon\"}', 10)",
		"INSERT INTO handoff(id, agent, session_id, trigger_kind, step, deadline, state, updated) VALUES('old', 'a1', 's1', 'context', 'requested', 60, 'in_flight', 10), ('new', 'a1', 's2', 'usage', 'recorded', 80, 'in_flight', 20)",
		"INSERT INTO agent_state(agent, state, updated, handoff) VALUES('requested', 'HANDOFF', 1, ''), ('missing', 'HANDOFF', 1, ''), ('partial', 'HANDOFF', 1, 'notes\n(could not read transcript)'), ('whole', 'HANDOFF', 1, 'complete notes')",
		"INSERT INTO handoff(id, agent, trigger_kind, step, state, updated) VALUES('request', 'requested', 'context', 'requested', 'in_flight', 1), ('missing', 'missing', 'context', 'recorded', 'in_flight', 1), ('partial', 'partial', 'context', 'recorded', 'in_flight', 1), ('whole', 'whole', 'context', 'recorded', 'in_flight', 1)",
	} {
		if _, err := old.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	board, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer board.Close()
	var id, step, why, next, session, terminal string
	var deadline int64
	if err := board.QueryRow("SELECT id, step, why, next, session_id, terminal, deadline FROM session_ends WHERE agent = 'a1'").Scan(&id, &step, &why, &next, &session, &terminal, &deadline); err != nil {
		t.Fatal(err)
	}
	if id != "new" || step != "ending" || why != "restart" || next != "resume" || session != "conversation" || terminal != "pane" || deadline != 21630 {
		t.Fatalf("migrated end: %q %q %q %q %q %q %d", id, step, why, next, session, terminal, deadline)
	}
	var pid, count int
	if err := board.QueryRow("SELECT pid FROM session_ends WHERE agent = 'a1'").Scan(&pid); err != nil || pid != 123 {
		t.Fatalf("pending pid=%d: %v", pid, err)
	}
	if err := board.QueryRow("SELECT COUNT(*) FROM handoff WHERE state = 'degraded' AND detail = 'went on as a session end'").Scan(&count); err != nil || count != 6 {
		t.Fatalf("handoff history count=%d: %v", count, err)
	}
	for agent, want := range map[string]sql.NullString{
		"requested": {},
		"missing":   {String: "outcome not known after an update", Valid: true},
		"partial":   {String: "could not read part of the record", Valid: true},
		"whole":     {String: "", Valid: true},
	} {
		var got sql.NullString
		if err := board.QueryRow("SELECT record_gap FROM session_ends WHERE agent = ?", agent).Scan(&got); err != nil || got != want {
			t.Errorf("%s gap=%+v, want %+v: %v", agent, got, want, err)
		}
	}
}
