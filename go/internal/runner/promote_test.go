package runner

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/storetest"
)

// A board set aside in the same second, or only its journal, keeps its name: the next takes a free one.
func TestABoardSetAsideInTheSameSecondKeepsItsName(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(100, 0)
	if got := freeAside(dir, now); got != filepath.Join(dir, "db.set-aside-100.sqlite") {
		t.Fatalf("first: %s", got)
	}
	for _, f := range []string{"db.set-aside-100.sqlite", "db.set-aside-100-1.sqlite-wal"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := freeAside(dir, now); got != filepath.Join(dir, "db.set-aside-100-2.sqlite") {
		t.Fatalf("taken: %s", got)
	}
}

// A runner asks the doors of the owner's other machines pinned to each one's identity key beside its certificate, as the master's
// heartbeat answer listed them, and not the door of its own machine.
func TestARunnerAsksTheOtherDoorsPinnedToTheirIdentityKeys(t *testing.T) {
	home := t.TempDir()
	list := `[{"node":"self","addr":"10.0.0.1:7443","fp":"c1","sg":"k1"},{"node":"other","addr":"10.0.0.2:7443","fp":"c2","sg":"k2"}]`
	if err := os.WriteFile(DoorsFile(home), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(joined.NodeIDFile(home), []byte("self"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home}}
	got := r.otherDoors()
	if len(got) != 1 || got[0].Node != "other" || got[0].FP != "c2" || got[0].Signer != "k2" {
		t.Fatalf("asked %+v", got)
	}
}

// A takeover restores each person's store from the copy in that person's folder to the store file there, and sets aside one that was there.
func TestATakeoverRestoresEachPersonsStoreFromItsCopy(t *testing.T) {
	home := t.TempDir()
	path := func(person string) string { return filepath.Join(home, "people", person, "store.sqlite") }
	if err := os.MkdirAll(filepath.Dir(path("p2")), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := storetest.OpenAt(t, path("p2"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO meta(name, value, updated) VALUES('kept', 'x', 0)"); err != nil {
		t.Fatal(err)
	}
	var copies boardcopy.Stores
	copies.Sync(home, []string{"p2"}, path, t.Logf)
	probe := filepath.Join(t.TempDir(), "probe.sqlite")
	for end := time.Now().Add(15 * time.Second); boardcopy.Restore(boardcopy.StoreDir(home, "p2"), probe) != nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the store's copy never held a restorable change")
		}
	}
	db.Close()
	if err := copies.Stop(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", "-wal", "-shm"} { // this machine held no store of its own: only the copy
		os.Remove(path("p2") + s)
	}
	(&Runner{cfg: Config{Home: home, Log: t.Logf}}).restoreStores()
	restored, err := sql.Open("sqlite", path("p2"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var n int
	if err := restored.QueryRow("SELECT COUNT(*) FROM meta WHERE name = 'kept'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("the restored store holds %d kept rows: %v", n, err)
	}
}
