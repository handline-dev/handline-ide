package daemon

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/storetest"
)

// boardHome is a home with a board holding mine, its founder's store cleaned after the test.
func boardHome(t *testing.T, mine string) (home, file string) {
	t.Helper()
	home = t.TempDir()
	file = filepath.Join(home, "db.sqlite")
	t.Cleanup(func() {
		_ = joined.Forget(home)
		_ = joined.ForgetBoard(home)
	})
	if mine != "" {
		boardAt(t, file, mine)
	}
	return home, file
}

func boardAt(t *testing.T, file, mine string) {
	t.Helper()
	d, err := storetest.OpenAt(t, file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("INSERT INTO meta(name, value, updated) VALUES('mine', ?, 0)", mine); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

func joinAt(t *testing.T, home string) {
	t.Helper()
	if err := joined.Keep(home, joined.Master{Addrs: []string{"master:1"}, Token: "hld_x", Device: "dev_1", At: 7}); err != nil {
		t.Fatal(err)
	}
}

func asideIn(home string) []string {
	got, _ := filepath.Glob(filepath.Join(home, "db.set-aside-*.sqlite"))
	return got
}

func putBack(t *testing.T, home, file string) {
	t.Helper()
	if err := PutBoardBack(home, file, t.Logf); err != nil {
		t.Fatal(err)
	}
}

// A home that joined, as the join records its board as its own, and left gets back the board it set aside, byte for byte; the record
// goes, and the start after moves nothing.
func TestAHomeThatLeftGetsBackTheBoardItsJoinSetAside(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "own")
	must(t, joined.KeepBoard(home, joined.OwnBoard))
	joinAt(t, home)
	if err := SetBoardAside(home, file, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	aside := asideIn(home)
	if v, _ := joined.BoardOf(home); len(aside) != 1 || v != filepath.Base(aside[0]) {
		t.Fatalf("set aside %v, recorded %q", aside, v)
	}
	before, _ := os.ReadFile(aside[0])
	putBack(t, home, file) // still joined: nothing moves
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("a board came back while the home is joined")
	}
	must(t, joined.Forget(home))
	for range 2 {
		putBack(t, home, file)
		if after, _ := os.ReadFile(file); !bytes.Equal(before, after) || len(asideIn(home)) != 0 {
			t.Fatal("the board put back is not the one set aside, unchanged, or it is still aside")
		}
	}
	if _, ok := joined.BoardOf(home); ok {
		t.Fatal("the record stayed")
	}
}

// A master outranked by another (becomeRunner, which steps to joined) records nothing: the cluster's board it set aside never comes back, even when its
// credential goes.
func TestAnOutrankedMastersBoardIsNotPutBack(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "cluster")
	outranked := &joined.Master{Addrs: []string{"master:1"}, Token: "hld_x", Device: "dev_1", At: 7}
	if _, err := joined.Step(home, joined.NewerFound, joined.With{Join: outranked}); err != nil {
		t.Fatal(err)
	}
	must(t, joined.Finish(home))
	if err := SetBoardAside(home, file, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	must(t, joined.Forget(home))
	putBack(t, home, file)
	if _, err := os.Stat(file); !os.IsNotExist(err) || len(asideIn(home)) != 1 {
		t.Fatalf("the cluster's board came back: %v", err)
	}
}

// A home that never joined, whose board was deleted to start fresh, gets no older board back.
func TestAHomeThatNeverJoinedGetsNothingBack(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "old")
	must(t, os.Rename(file, filepath.Join(home, "db.set-aside-100.sqlite")))
	putBack(t, home, file)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("an old board came back")
	}
}

// A start cut off after the board was linked back finishes at the next: the set-aside name and the record go, the board stays.
func TestAPutBackCutOffAfterTheLinkFinishes(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "own")
	aside := filepath.Join(home, "db.set-aside-100.sqlite")
	must(t, os.Link(file, aside))
	must(t, joined.KeepBoard(home, filepath.Base(aside)))
	before, _ := os.ReadFile(file)
	putBack(t, home, file)
	if after, _ := os.ReadFile(file); !bytes.Equal(before, after) || len(asideIn(home)) != 0 {
		t.Fatal("the board changed, or its set-aside name stayed")
	}
	if _, ok := joined.BoardOf(home); ok {
		t.Fatal("the record stayed")
	}
}

// A credential kept but not parseable moves nothing; a board other than the recorded one stays, and so does the set-aside one.
func TestNothingMovesForAnUnreadableCredentialOrAnotherBoard(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "own")
	aside := filepath.Join(home, "db.set-aside-100.sqlite")
	must(t, os.Rename(file, aside))
	must(t, joined.KeepBoard(home, filepath.Base(aside)))
	if err := protected.New(home).Put("master", "credential", "{not json"); err != nil {
		t.Fatal(err)
	}
	putBack(t, home, file)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("a board came back under a kept credential")
	}
	if _, ok := joined.BoardOf(home); !ok {
		t.Fatal("the record went under a kept credential")
	}

	must(t, joined.Forget(home))
	boardAt(t, file, "fresh")
	putBack(t, home, file)
	if _, err := os.Stat(aside); err != nil || len(asideIn(home)) != 1 {
		t.Fatal("the set-aside board went")
	}
	if _, ok := joined.BoardOf(home); ok {
		t.Fatal("the record stayed beside another board")
	}
}

// A set-aside cut off after its link finishes at the next start under the name it recorded; a record naming a file that is gone (cut off
// before the link) names the new one; a record naming another board set aside stays as it is.
func TestASetAsideCutOffFinishesUnderItsRecordedName(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "own")
	joinAt(t, home)
	aside := filepath.Join(home, "db.set-aside-100.sqlite")
	must(t, os.Link(file, aside))
	must(t, joined.KeepBoard(home, filepath.Base(aside)))
	if err := SetBoardAside(home, file, time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	if v, _ := joined.BoardOf(home); len(asideIn(home)) != 1 || v != filepath.Base(aside) || exists(file) {
		t.Fatalf("set aside %v, recorded %q", asideIn(home), v)
	}

	must(t, os.Rename(aside, file))
	must(t, joined.KeepBoard(home, "db.set-aside-150.sqlite"))
	if err := SetBoardAside(home, file, time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	if v, _ := joined.BoardOf(home); v != "db.set-aside-200.sqlite" || !exists(filepath.Join(home, v)) {
		t.Fatalf("recorded %q", v)
	}

	boardAt(t, file, "cluster")
	if err := SetBoardAside(home, file, time.Unix(300, 0)); err != nil {
		t.Fatal(err)
	}
	if v, _ := joined.BoardOf(home); v != "db.set-aside-200.sqlite" || len(asideIn(home)) != 2 {
		t.Fatalf("recorded %q, set aside %v", v, asideIn(home))
	}
}

// A record that names no set-aside board (the board itself, a folder) moves nothing and goes.
func TestARecordNamingNoSetAsideBoardMovesNothing(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "own")
	for _, v := range []string{"db.sqlite", "..", joined.OwnBoard} {
		must(t, joined.KeepBoard(home, v))
		putBack(t, home, file)
		if _, ok := joined.BoardOf(home); ok || !exists(file) {
			t.Fatalf("%q: the record stayed or the board went", v)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A home the cluster removed, once the runner leaves (runner.Leave), starts again on the board its join set aside, unchanged.
func TestAHomeTheClusterRemovedStartsAgainOnItsOwnBoard(t *testing.T) {
	t.Parallel()
	home, file := boardHome(t, "own")
	must(t, joined.KeepBoard(home, joined.OwnBoard))
	joinAt(t, home)
	must(t, SetBoardAside(home, file, time.Unix(100, 0)))
	before, _ := os.ReadFile(asideIn(home)[0])
	must(t, runner.Leave(home, ""))
	putBack(t, home, file)
	if after, _ := os.ReadFile(file); !bytes.Equal(before, after) || len(asideIn(home)) != 0 {
		t.Fatal("the home did not get its own board back")
	}
}
