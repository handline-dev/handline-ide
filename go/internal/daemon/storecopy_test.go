package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/store"
)

// A machine of the owner's keeps a copy of every person's store, each in that person's folder; another person's personal machine
// keeps its own person's store and no other's.
func TestAPersonStoreIsCopiedToTheOwnersMachineInItsPersonsFolderAndToItsPersonsOwnMachineOnly(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth, cfg.BoardCopy = fakeAuth{key: "k", agent: "a"}, true
	master, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(master.Close)
	start := func(home string, m joined.Master) *runner.Runner { return startRunner(t, master, home, m) }
	if _, err := master.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"p1", "p2"} {
		if err := store.AttachPerson(master.db, p, store.PersonStorePath(cfg.Home, p)); err != nil {
			t.Fatal(err)
		}
	}
	master.stores.Sync(cfg.Home, store.AttachedPersons(master.db), func(p string) string { return store.PersonStorePath(cfg.Home, p) }, t.Logf)

	home, node, m := joinRunner(t, master)
	owners := start(home, m)
	linkedRunner(t, master, node)
	held := func(r *runner.Runner, home, person string) bool {
		if err := r.Pull(); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(filepath.Join(boardcopy.StoreDir(home, person), ".mirror"))
		return err == nil
	}
	for _, p := range []string{"p1", "p2"} {
		for end := time.Now().Add(hangWait); !held(owners, home, p); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("the owner's runner never held a copy of %s's store", p)
			}
		}
		dest := filepath.Join(t.TempDir(), "store.sqlite")
		for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
			err := boardcopy.Restore(boardcopy.StoreDir(home, p), dest)
			if err == nil {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("the copy of %s's store does not restore: %v", p, err)
			}
			_ = owners.Pull()
		}
		if _, ok := boardcopy.MatchedAt(home, p); !ok {
			t.Fatalf("the owner's copy of %s's store says no age after it held all", p)
		}
	}

	kimHome, kimNode, km := joinPerson(t, master, "p2")
	if err := os.MkdirAll(boardcopy.StoreDir(kimHome, "p1"), 0o700); err != nil { // as if it had held one
		t.Fatal(err)
	}
	kims := start(kimHome, km)
	waitLinked(t, master, kimNode)
	for end := time.Now().Add(hangWait); !held(kims, kimHome, "p2"); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("Kim's own machine never held a copy of Kim's store")
		}
	}
	if _, err := os.Stat(boardcopy.StoreDir(kimHome, "p1")); err == nil {
		t.Fatal("Kim's machine keeps a copy of another person's store")
	}
	if _, ok := boardcopy.MatchedAt(kimHome, "p2"); !ok {
		t.Fatal("Kim's copy of their own store says no age after it held all")
	}
}
