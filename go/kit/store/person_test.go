package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// Moving usage out of the board: each account's rows go to its owner's store with their ids, a row of an account the board no longer
// lists is left behind, and the board keeps no usage_samples of its own afterwards.
func TestTheStepMovesTheBoardsUsageToTheStoresOfTheAccountOwners(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	stepBack(t, p)
	undo(t, p, 257, "CREATE TABLE usage_samples (id INTEGER PRIMARY KEY, account TEXT NOT NULL, ts INTEGER NOT NULL, collected_at INTEGER, "+
		"windows TEXT, logged_out INTEGER NOT NULL DEFAULT 0, extra TEXT)", "ALTER TABLE nodes DROP COLUMN door_signer") // the usage step, and the door step after it
	db, want := reopened(t, p, "INSERT INTO accounts(name, owner, created_at) VALUES('a', 'p1', 0), ('b', 'p2', 0)",
		"INSERT INTO usage_samples(id, account, ts, windows) VALUES(1, 'a', 10, '[]'), (2, 'b', 20, '[]'), (3, 'gone', 30, '[]'), (4, 'a', 40, '[]')")
	defer db.Close()
	want("SELECT COUNT(*) FROM main.sqlite_master WHERE name = 'usage_samples'", "0")
	want("SELECT group_concat(id || account, ' ') FROM (SELECT * FROM usage_samples ORDER BY id)", "1a 2b 4a")
	own, err := PersonSchemaOf(db, "p2")
	if err != nil {
		t.Fatal(err)
	}
	want("SELECT group_concat(id, ' ') FROM "+own+".usage_samples", "2")
}

// A person without a store here has no schema to write to; one beyond the cap is left out.
func TestAPersonWithoutAStoreHereFailsALookupAndTheCapLeavesTheNextOut(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := PersonSchemaOf(db, "p1"); err == nil {
		t.Fatal("no store attached, but a schema was named")
	}
	dir := t.TempDir()
	for i := range MaxPersonStores + 1 {
		person := "p" + string(rune('a'+i))
		if err := AttachPerson(db, person, filepath.Join(dir, person+".sqlite")); err != nil {
			t.Fatal(err)
		}
	}
	got, err := PersonSchemas(db)
	if err != nil || len(got) != MaxPersonStores {
		t.Fatalf("%d schemas attached (%v), want %d", len(got), err, MaxPersonStores)
	}
}

// Moving the token log out of the board: each account's rows go to its owner's store, the board's row number becomes the view's rowid,
// and the board keeps no token_calls of its own afterwards.
func TestTheStepMovesTheBoardsTokenLogToTheStoresOfTheAccountOwners(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	stepBack(t, p)
	const call = "INSERT INTO token_calls(rowid, account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, agent, task_id) VALUES"
	db, want := reopened(t, p, "INSERT INTO accounts(name, owner, created_at) VALUES('a', 'p1', 0), ('b', 'p2', 0)",
		call+"(1, 'a', 's1', 'r1', 10, 'm', '', 5, 0, 0, 1, 0, 'bob', 7), (2, 'b', 's2', 'r1', 20, 'm', '', 6, 0, 0, 2, 0, '', NULL), "+
			"(3, 'gone', 's3', 'r1', 30, 'm', '', 1, 0, 0, 0, 0, '', NULL), (9, 'a', 's1', 'r2', 40, 'm', '', 7, 0, 0, 3, 0, 'bob', 8)")
	defer db.Close()
	want("SELECT COUNT(*) FROM main.sqlite_master WHERE name = 'token_calls'", "0")
	want("SELECT group_concat(rowid || account || req, ' ') FROM (SELECT * FROM token_calls ORDER BY ts, rowid)", "1ar1 2br1 9ar2")
	want("SELECT COALESCE(task_id, 0) || agent FROM token_calls WHERE rowid = 9", "8bob")
}

// Moving the transcript out of the board: an agent's rows go to the store of the person whose account runs its session, else of the
// agent's own owner, with their row numbers; those of an agent with neither are left behind; the board keeps no transcript afterwards.
func TestTheStepMovesTheBoardsTranscriptToTheStoreOfTheAgentsPerson(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	stepBack(t, p)
	const event = "INSERT INTO transcript_events(agent, seq, at, kind, item, body) VALUES"
	db, want := reopened(t, p, "INSERT INTO accounts(name, owner, created_at) VALUES('a', 'p1', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'lead', 'p2', 0), (2, 1, 'second', 'p2', 0)",
		"INSERT INTO agent_state(agent, state, updated, account) VALUES('a1', 'IDLE', 1, 'a')",
		event+"('a1', 1, 10, 'text', 7, '{}'), ('a2', 1, 20, 'text', NULL, '{}'), ('a9', 1, 30, 'text', NULL, '{}'), ('a1', 2, 40, 'tool_use', NULL, '{}')",
		"INSERT INTO transcript_cursors(agent, holder, seq) VALUES('a1', 'h', 5), ('a9', 'h', 6)",
		"INSERT INTO session_starts(id, agent, ts, cause, resumed, text, prompt) VALUES(7, 'a1', 1, 'wake', 0, '', ''), (8, 'a2', 2, 'wake', 0, '', ''), (9, 'a9', 3, 'wake', 0, '', '')",
		"INSERT INTO prompt_blocks(id, agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES(4, 'a1', 'dialog', 'f', 't', '{}', 'd', 1, 1), (5, 'a9', 'dialog', 'f', 't', '{}', 'd', 1, 1)")
	defer db.Close()
	want("SELECT COUNT(*) FROM main.sqlite_master WHERE name IN ('transcript_events', 'transcript_cursors', 'session_starts', 'prompt_blocks')", "0")
	want("SELECT COUNT(*) FROM main.table_changes WHERE name IN ('session_starts', 'prompt_blocks')", "0")
	want("SELECT group_concat(id || agent, ' ') FROM prompt_blocks", "4a1")
	want("SELECT group_concat(id || agent, ' ') FROM (SELECT * FROM session_starts ORDER BY id)", "7a1 8a2")
	want("SELECT group_concat(agent || seq, ' ') FROM (SELECT * FROM transcript_events ORDER BY rowid)", "a11 a21 a12")
	want("SELECT COUNT(*) FROM transcript_cursors", "1")
	one, err := PersonSchemaOf(db, "p1")
	if err != nil {
		t.Fatal(err)
	}
	two, err := PersonSchemaOf(db, "p2")
	if err != nil {
		t.Fatal(err)
	}
	want("SELECT group_concat(agent || seq, ' ') FROM "+one+".transcript_events", "a11 a12")
	want("SELECT group_concat(agent || seq, ' ') FROM "+two+".transcript_events", "a21")
	got, err := AgentSchema(db, "a2")
	if err != nil || got != two {
		t.Fatalf("the store of a2: %q (%v), want %q", got, err, two)
	}
	if got, err = AgentSchema(db, "a1"); err != nil || got != one {
		t.Fatalf("the store of a1: %q (%v), want %q", got, err, one)
	}
}

// A call is filed in its account owner's store, keeps the largest of what a streaming request wrote, and ids rise across stores.
func TestATokenCallIsFiledInItsOwnersStore(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []sqltext.SQL{"INSERT INTO accounts(name, owner, created_at) VALUES('a', 'p1', 0), ('b', 'p2', 0)"} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	for _, person := range []string{"p1", "p2"} {
		if err := AttachPerson(db, person, PersonStorePath(t.TempDir(), person)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []TokenCall{{Account: "a", Session: "s", Req: "r", TS: 1, Out: 3}, {Account: "b", Session: "t", Req: "r", TS: 2, Out: 1},
		{Account: "a", Session: "s", Req: "r", TS: 1, Out: 5}, {Account: "a", Session: "s", Req: "r", TS: 1, Out: 2}} {
		if err := WriteTokenCall(db, c); err != nil {
			t.Fatal(err)
		}
	}
	var got string
	if err := db.QueryRow("SELECT group_concat(rowid || account || out, ' ') FROM (SELECT * FROM token_calls ORDER BY rowid)").Scan(&got); err != nil || got != "1a5 2b1" {
		t.Fatalf("%q (%v)", got, err)
	}
}

// reopened writes the statements into a board a step was undone on, opens it again so the steps run, attaches the stores of p1 and p2,
// and answers it with a check of one value of a query.
func reopened(t *testing.T, p string, statements ...sqltext.SQL) (*sql.DB, func(query sqltext.SQL, text string)) {
	t.Helper()
	raw, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range statements {
		if _, err := raw.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"p1", "p2"} {
		if err := AttachPerson(db, person, PersonStorePath(filepath.Dir(p), person)); err != nil {
			t.Fatal(err)
		}
	}
	return db, func(query sqltext.SQL, text string) {
		t.Helper()
		var got string
		if err := db.QueryRow(string(query)).Scan(&got); err != nil || got != text {
			t.Fatalf("%s: %q (%v), want %q", query, got, err, text)
		}
	}
}

// A read-only pool opened beside the board's has the stores the board has, and the views over them.
func TestAReaderPoolSeesTheStoresOfTheBoard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := AttachPerson(db, "p1", PersonStorePath(t.TempDir(), "p1")); err != nil {
		t.Fatal(err)
	}
	one, err := PersonSchemaOf(db, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(sqltext.ReplaceAll("INSERT INTO @store.prompt_blocks(id, agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES(1, 'a1', 'dialog', 'f', 't', '{}', 'd', 1, 1)", "@store", one))); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenReader(db, sqltext.FileDSN(path, "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var n int
	if err := reader.QueryRow("SELECT COUNT(*) FROM prompt_blocks").Scan(&n); err != nil || n != 1 {
		t.Fatalf("the reader counts %d question(s): %v", n, err)
	}
}

// The board's requests are board_requests behind the view requests, which reads the stores' beside them: a write that knows the id and
// not the place changes the row wherever it is, and a new id is past every place's.
func TestRequestsAreReadWhereverTheyAreHeldAndWrittenByTheirID(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := AttachPerson(db, "p1", PersonStorePath(t.TempDir(), "p1")); err != nil {
		t.Fatal(err)
	}
	one, err := PersonSchemaOf(db, "p1")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []sqltext.SQL{
		"INSERT INTO board_requests(id, ts, requester, target, body) VALUES(3, 1, 'a1', 'a2', 'on the board')",
		sqltext.ReplaceAll("INSERT INTO @store.requests(id, ts, requester, target, body) VALUES(9, 1, 'p1', 'a2', 'in the store')", "@store", one),
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	var got string
	if err := db.QueryRow("SELECT group_concat(id || body, ', ') FROM (SELECT * FROM requests ORDER BY id)").Scan(&got); err != nil || got != "3on the board, 9in the store" {
		t.Fatalf("the view reads %q: %v", got, err)
	}
	for _, id := range []int{3, 9} {
		res, err := ExecRequests(db, "UPDATE @requests SET body = 'edited' WHERE id = ?", id)
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			t.Fatalf("request %d: %d rows changed", id, n)
		}
	}
	if next, err := TakeRequestID(db); err != nil || next != 10 {
		t.Fatalf("the next id is %d: %v", next, err)
	}
	if next, err := TakeRequestID(db); err != nil || next != 11 {
		t.Fatalf("the id after it is %d: %v", next, err)
	}
}

// A say between a person and an agent is written to the person's store, in either direction; any other request, and a say of a person
// this machine holds no store of, to the board's table.
func TestANewRequestIsWrittenToTheStoreOfThePersonItsChatIsOf(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := AttachPerson(db, "p1", PersonStorePath(t.TempDir(), "p1")); err != nil {
		t.Fatal(err)
	}
	one, err := PersonSchemaOf(db, "p1")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ requester, target, kind, want string }{
		{"p1", "a1", "say", string(one) + ".requests"},
		{"a1", "p1", "say", string(one) + ".requests"},
		{"p1", "a1", "task", "main.board_requests"},
		{"a1", "a2", "say", "main.board_requests"},
		{"p2", "a1", "say", "main.board_requests"}, // no store of p2 here
		{"sys", "p1", "say", "main.board_requests"},
	} {
		if got, err := NewRequestTable(db, c.requester, c.target, c.kind); err != nil || string(got) != c.want {
			t.Errorf("%s to %s (%s): %q (%v), want %q", c.requester, c.target, c.kind, got, err, c.want)
		}
	}
}

// The step copies each person's says with agents to their store with their ids and takes them off the board; other requests stay.
func TestTheStepMovesAPersonsSaysWithAgentsToTheirStore(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	stepBack(t, p)
	const say = "INSERT INTO requests(id, ts, requester, target, body, kind) VALUES"
	db, want := reopened(t, p, say+"(1, 1, 'p1', 'a1', 'ana says', 'say'), (2, 2, 'a1', 'p1', 'agent answers ana', 'say'), (3, 3, 'p2', 'a1', 'ben says', 'say'), "+
		"(4, 4, 'a1', 'a2', 'agent to agent', 'say'), (5, 5, 'p1', 'a1', 'a task', 'task'), (6, 6, 'sys', 'p1', 'a notice', 'say')")
	defer db.Close()
	want("SELECT group_concat(id, ' ') FROM (SELECT id FROM board_requests ORDER BY id)", "4 5 6")
	want("SELECT group_concat(id, ' ') FROM (SELECT id FROM requests ORDER BY id)", "1 2 3 4 5 6")
	one, err := PersonSchemaOf(db, "p1")
	if err != nil {
		t.Fatal(err)
	}
	want("SELECT group_concat(id, ' ') FROM (SELECT id FROM "+one+".requests ORDER BY id)", "1 2")
	two, err := PersonSchemaOf(db, "p2")
	if err != nil {
		t.Fatal(err)
	}
	want("SELECT group_concat(id, ' ') FROM "+two+".requests", "3")
	if id, err := TakeRequestID(db); err != nil || id != 7 {
		t.Fatalf("the next id is %d: %v", id, err)
	}
}
