package store

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// The old copies a move had still to remove (meta rows) become moves that are done, with the machines and the paths they kept.
func TestTheOldCopiesStillToRemoveBecomeMovesThatAreDone(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	var step migration
	for _, m := range ms {
		if m.name == "actions" {
			step = m
		}
	}
	for _, q := range []sqltext.SQL{
		"DROP TABLE actions",
		"INSERT INTO workspaces(id, name, folder, machine, created_at) VALUES(7, 'shop', '/w/shop', 'n2', 0)",
		`INSERT INTO meta(name, value, updated) VALUES('workspace_moved:7:n1', '{"paths":["/w/shop","/w/shop.worktrees.noindex/a"],"keep":["/w/shop/data"],"at":50}', 60)`,
		"INSERT INTO meta(name, value, updated) VALUES('workspace_moved:8:n1', 'not json', 60)",
		step.sql,
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(q, err)
		}
	}
	var subject, state, stage, from, to, old, keep string
	var started int64
	if err := db.QueryRow(`SELECT subject, state, stage, json_extract(facts, '$.from'), json_extract(facts, '$.to'), json_extract(facts, '$.old_copy'),
		json_extract(facts, '$.old_keep'), started_at FROM actions WHERE kind = 'move'`).Scan(&subject, &state, &stage, &from, &to, &old, &keep, &started); err != nil {
		t.Fatal(err)
	}
	if subject != "w7" || state != "done" || stage != "done" || from != "n1" || to != "n2" || started != 50 ||
		old != `["/w/shop","/w/shop.worktrees.noindex/a"]` || keep != `["/w/shop/data"]` {
		t.Fatalf("%s %s %s %s %s %s %s %d", subject, state, stage, from, to, old, keep, started)
	}
	var left int
	if err := db.QueryRow("SELECT COUNT(*) FROM meta WHERE name LIKE 'workspace_moved:%'").Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d %v", left, err)
	}
}
