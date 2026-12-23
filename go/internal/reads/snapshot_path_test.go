package reads

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotOpensAFileWhosePathHasQueryCharacters(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a?b#c", "db.sqlite")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: file}).String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { src.Close() })
	if _, err := src.Exec("CREATE TABLE stream_log(id INTEGER PRIMARY KEY); INSERT INTO stream_log VALUES(7)"); err != nil {
		t.Fatal(err)
	}
	var got int64
	if err := (&Snapshot{}).Read(src, func(_ *sql.DB, cursor int64) error { got = cursor; return nil }); err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Fatalf("cursor %d, want 7", got)
	}
}
