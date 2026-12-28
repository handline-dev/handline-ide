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
	raw, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []sqltext.SQL{
		"INSERT INTO accounts(name, owner, created_at) VALUES('a', 'p1', 0), ('b', 'p2', 0)",
		"INSERT INTO usage_samples(id, account, ts, windows) VALUES(1, 'a', 10, '[]'), (2, 'b', 20, '[]'), (3, 'gone', 30, '[]'), (4, 'a', 40, '[]')",
	} {
		if _, err := raw.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	if db, err = Open(p); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	home := filepath.Dir(p)
	for _, person := range []string{"p1", "p2"} {
		if err := AttachPerson(db, person, PersonStorePath(home, person)); err != nil {
			t.Fatal(err)
		}
	}
	want := func(query sqltext.SQL, text string) {
		t.Helper()
		var got string
		if err := db.QueryRow(string(query)).Scan(&got); err != nil || got != text {
			t.Fatalf("%s: %q (%v), want %q", query, got, err, text)
		}
	}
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
