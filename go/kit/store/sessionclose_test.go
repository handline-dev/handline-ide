package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

func TestSessionCloseMigrationKeepsLivePidsAndRestartDebts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.sqlite")
	board, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := board.Close(); err != nil {
		t.Fatal(err)
	}
	undo(t, path, 293, "ALTER TABLE session_ends DROP COLUMN pid", "ALTER TABLE session_ends DROP COLUMN pid_start",
		"ALTER TABLE session_ends DROP COLUMN start", "ALTER TABLE session_ends DROP COLUMN next_account", "ALTER TABLE session_ends DROP COLUMN next_device", "ALTER TABLE session_ends DROP COLUMN next_model", "ALTER TABLE session_ends DROP COLUMN resume_session", "ALTER TABLE session_ends DROP COLUMN began", "ALTER TABLE session_ends DROP COLUMN cut_off", "ALTER TABLE session_ends DROP COLUMN applied", "ALTER TABLE session_ends DROP COLUMN launch_rev")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []sqltext.SQL{
		"INSERT INTO agent_state(agent,state,updated,terminal,closed_at,wake_at) VALUES('pending','IDLE',1,'pane',NULL,NULL), ('handoff','HANDOFF',1,'pane2',NULL,NULL), ('parked','PARKED',1,'',5,999), ('restart','IDLE',1,'',5,NULL), ('move','IDLE',1,'',5,NULL), ('both','IDLE',1,'',5,NULL), ('expired','IDLE',1,'',200,NULL), ('login','IDLE',1,'',5,NULL)",
		"INSERT INTO session_ends(agent,id,step,step_at,why,asked_by,next,record_gap) VALUES('handoff','old','saving_note',1,'context','daemon','fresh','')",
		"INSERT INTO cursors(name,row_id,updated) VALUES('close_pending:pending',123,10), ('close_pending:pending:start',20,10), ('close_pending:pending:since',30,10), ('close_pending:handoff',456,10), ('close_pending:handoff:start',40,10), ('close_pending:handoff:since',50,10), ('close_pending:handoff:told',60,10), ('close_pending:parked',789,10)",
		`INSERT INTO meta(name,value,updated) VALUES('close_pending:pending:resume','session',10), ('close_pending:pending:restart','{"by":"p1","fresh":true}',10)`,
		`INSERT INTO meta(name,value,updated) VALUES('close_pending:empty:resume','leftover',10)`,
		`INSERT INTO events(ts,agent,kind,payload) VALUES(100,'restart','restart_owed','{"by":"p1","fresh":true}'), (101,'move','move_owed','{"by":"p1","to":"account"}'), (102,'both','move_owed','{"by":"p1","to":"account"}'), (103,'both','restart_owed','{"by":"p1","fresh":false}'), (104,'expired','move_owed','{"by":"p1","to":"account"}'), (105,'login','move_owed','{"to":"account","trigger":"login"}')`,
	} {
		if _, err := old.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	board, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer board.Close()
	assertKeptCloses(t, board)
	assertKeptDebts(t, board)
	assertNothingLeftOver(t, board)
}

type queried interface {
	QueryRow(query string, args ...any) *sql.Row
}

func assertKeptCloses(t *testing.T, board queried) {
	t.Helper()
	var step, next, session, start, resume string
	var pid, pidStart, deadline int64
	if err := board.QueryRow("SELECT step,next,session_id,start,pid,pid_start,deadline,resume_session FROM session_ends WHERE agent='pending'").Scan(&step, &next, &session, &start, &pid, &pidStart, &deadline, &resume); err != nil {
		t.Fatal(err)
	}
	if step != "ending" || next != "fresh" || session != "session" || resume != "session" || start == "" || pid != 123 || pidStart != 20 || deadline != 21630 {
		t.Fatalf("pending: %s %s %s %s %d %d %d", step, next, session, start, pid, pidStart, deadline)
	}
	var until int64
	if err := board.QueryRow("SELECT step,next,next_until,pid FROM session_ends WHERE agent='parked'").Scan(&step, &next, &until, &pid); err != nil || step != "ending" || next != "nothing" || until != 0 || pid != 789 {
		t.Fatalf("parked: %s %s %d %d, %v", step, next, until, pid, err)
	}
	var id string
	if err := board.QueryRow("SELECT id,step,next,pid,pid_start,deadline FROM session_ends WHERE agent='handoff'").Scan(&id, &step, &next, &pid, &pidStart, &deadline); err != nil || id != "old" || step != "ending" || next != "wait" || pid != 456 || pidStart != 40 || deadline != 0 {
		t.Fatalf("handoff: %s %s %s %d %d %d, %v", id, step, next, pid, pidStart, deadline, err)
	}
}

func assertKeptDebts(t *testing.T, board queried) {
	t.Helper()
	var step, next, account, start string
	if err := board.QueryRow("SELECT step,next,next_account FROM session_ends WHERE agent='move'").Scan(&step, &next, &account); err != nil || step != "starting" || account != "account" || next != "fresh" {
		t.Fatalf("move: %s %s %s, %v", step, next, account, err)
	}
	if err := board.QueryRow("SELECT step,next,start FROM session_ends WHERE agent='restart'").Scan(&step, &next, &start); err != nil || step != "starting" || next != "fresh" || start == "" {
		t.Fatalf("restart: %s %s %s, %v", step, next, start, err)
	}
	if err := board.QueryRow("SELECT next_account,start FROM session_ends WHERE agent='both'").Scan(&account, &start); err != nil || account != "account" || start == "" {
		t.Fatalf("combined debts: %s %s, %v", account, start, err)
	}
	var moved, recovered string
	if err := board.QueryRow("SELECT (SELECT why FROM session_ends WHERE agent='move'), (SELECT why FROM session_ends WHERE agent='login')").Scan(&moved, &recovered); err != nil || moved != "move" || recovered != "login" {
		t.Fatalf("causes: %s %s, %v", moved, recovered, err)
	}
}

func assertNothingLeftOver(t *testing.T, board queried) {
	t.Helper()
	var left int
	if err := board.QueryRow("SELECT COUNT(*) FROM cursors WHERE name LIKE 'close_pending:%'").Scan(&left); err != nil || left != 0 {
		t.Fatalf("old cursors: %d, %v", left, err)
	}
	if err := board.QueryRow("SELECT COUNT(*) FROM session_ends WHERE agent='empty'").Scan(&left); err != nil || left != 0 {
		t.Fatalf("empty leftover created an end: %d, %v", left, err)
	}
	if err := board.QueryRow("SELECT COUNT(*) FROM session_ends WHERE agent='expired'").Scan(&left); err != nil || left != 0 {
		t.Fatalf("a move from before the close was revived: %d, %v", left, err)
	}
}
