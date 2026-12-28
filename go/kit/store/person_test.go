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
