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

// A shared machine keeps a copy of every person's store, each in that person's folder; an unshared machine keeps none, its own
// person's included.
func TestEveryPersonStoreIsCopiedToASharedMachineAndNoneToAnUnsharedOne(t *testing.T) {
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
	shareDevice(t, master, node)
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
	}

	kimHome, kimNode, km := joinPerson(t, master, "p2")
	if err := os.MkdirAll(boardcopy.StoreDir(kimHome, "p1"), 0o700); err != nil { // as if it had held one
		t.Fatal(err)
	}
	kims := start(kimHome, km)
	waitLinked(t, master, kimNode)
	for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
		if held(kims, kimHome, "p2") {
			t.Fatal("an unshared machine keeps a copy of its own person's store")
		}
		if _, err := os.Stat(boardcopy.StoreDir(kimHome, "p1")); os.IsNotExist(err) {
			return
		}
		if time.Now().After(end) {
			t.Fatal("an unshared machine keeps a copy of another person's store")
		}
	}
}
