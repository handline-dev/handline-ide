package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestTaskPolicyMigratesEveryOldChoice(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE nodes(id TEXT PRIMARY KEY, person INTEGER, own_tasks TEXT CHECK (own_tasks IS NULL OR own_tasks IN ('first','when_full','picked')));
		INSERT INTO nodes VALUES ('a', 1, 'first'), ('b', 1, 'when_full'), ('c', 1, 'picked'), ('d', 1, NULL)`); err != nil {
		t.Fatal(err)
	}
	steps, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if step.name == "node_task_policy" {
			if _, err := db.Exec(string(step.sql)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for id, want := range map[string]string{"a": "", "b": "", "c": "standby", "d": ""} {
		var got string
		if err := db.QueryRow("SELECT COALESCE(own_tasks, '') FROM nodes WHERE id = ?", id).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: got %q, want %q: %v", id, got, want, err)
		}
	}
	if _, err := db.Exec("UPDATE nodes SET own_tasks = 'solo' WHERE id = 'a'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE nodes SET own_tasks = 'solo' WHERE id = 'b'"); err == nil {
		t.Fatal("two solo devices for one person were accepted")
	}
	if _, err := db.Exec("UPDATE nodes SET own_tasks = 'first' WHERE id = 'b'"); err == nil {
		t.Fatal("old choice was accepted")
	}
}
