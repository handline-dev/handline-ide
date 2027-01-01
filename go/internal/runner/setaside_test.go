package runner

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// runner.set_aside reads the board this machine set aside when it was outranked, and refuses when it keeps none.
func TestRunnerReadsTheBoardItSetAside(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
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
	if err := store.AttachPerson(b, "p9", store.PersonStorePath(dir, "p9")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddRequest(b, db.NewRequest{Requester: "p9", Target: "a2", Body: "said to a2", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	b.Close()
	if _, err := joined.Step(home, joined.NewerFound, joined.With{SetAside: &joined.SetAside{Since: 100, Master: 2}}); err != nil {
		t.Fatal(err)
	}
	got, err := r.setAside(map[string]any{"table": asideboard.Tasks, "limit": 5})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if says, err := r.setAside(map[string]any{"table": asideboard.Requests, "limit": 50}); err != nil {
		t.Fatal(err)
	} else if rs := says.(map[string]any)["rows"].([]asideboard.Row); len(rs) != 1 || rs[0].Body != "said to a2" {
		t.Fatalf("the person store beside the set-aside board gave %+v, want the one message", rs)
	}
	rows := m["rows"].([]asideboard.Row)
	if m["board"] != "db.set-aside-200.sqlite" || len(rows) != 1 || rows[0].Title != "kept aside" {
		t.Fatalf("answered %+v", m)
	}
}
