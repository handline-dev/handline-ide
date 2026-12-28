package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/joined"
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
