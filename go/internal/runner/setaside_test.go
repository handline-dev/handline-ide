package runner

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/storetest"
)

// runner.set_aside reads the board this machine set aside when it was outranked, and refuses when it keeps none.
func TestRunnerReadsTheBoardItSetAside(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	r := &Runner{cfg: Config{Home: home, DBFile: filepath.Join(dir, "db.sqlite")}}
	if _, err := r.setAside(map[string]any{"table": asideboard.Tasks}); err == nil {
		t.Fatal("read a board with none set aside")
	}
	b, err := storetest.OpenAt(t, filepath.Join(dir, "db.set-aside-200.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.NewTask(b, "kept aside", "a2", "a1", 0, 2, "report", 0, ""); err != nil {
		t.Fatal(err)
	}
	b.Close()
	if err := joined.KeepSetAside(home, joined.SetAside{Since: 100, Master: 2}); err != nil {
		t.Fatal(err)
	}
	got, err := r.setAside(map[string]any{"table": asideboard.Tasks, "limit": 5})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	rows := m["rows"].([]asideboard.Row)
	if m["board"] != "db.set-aside-200.sqlite" || len(rows) != 1 || rows[0].Title != "kept aside" {
		t.Fatalf("answered %+v", m)
	}
}
