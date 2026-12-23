package daemon

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/store"
)

// The first start makes the owner p1; a home whose owner came out another key starts too, since no write names a person by that key.
func TestTheDaemonStartsWhateverKeyTheOwnerHas(t *testing.T) {
	t.Parallel()
	open := func() *sql.DB {
		t.Helper()
		d, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}
	name := func() string { return "Owner" }
	fresh := open()
	if err := ensureOwner(fresh, name); err != nil {
		t.Fatalf("a fresh home: %v", err)
	}
	if k, _ := actor.Owner(fresh); k != actor.OwnerKey {
		t.Fatalf("the first owner is %s", k)
	}
	other := open()
	if _, err := other.Exec("INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if err := ensureOwner(other, name); err != nil {
		t.Fatalf("a home whose owner is p2: %v", err)
	}
	if k, _ := actor.Owner(other); k != "p2" {
		t.Fatalf("the owner is %s", k)
	}
}
