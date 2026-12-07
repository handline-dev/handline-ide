package daemon

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/storetest"
)

// boardAt writes a board at file holding mine, marked as a joined home's when home has joined.
func boardAt(t *testing.T, home, file, mine string) {
	t.Helper()
	d, err := storetest.OpenAt(t, file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("INSERT INTO meta(name, value, updated) VALUES('mine', ?, 0)", mine); err != nil {
		t.Fatal(err)
	}
	if err := markJoined(home, d); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

func mineOf(t *testing.T, file string) string {
	t.Helper()
	d, err := storetest.OpenAt(t, file)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var v string
	d.QueryRow("SELECT value FROM meta WHERE name = 'mine'").Scan(&v)
	return v
}

func asideIn(home string) []string {
	got, _ := filepath.Glob(filepath.Join(home, "db.set-aside-*.sqlite"))
	return got
}

func joinAt(t *testing.T, home string, at int64) {
	t.Helper()
	t.Setenv("HANDLINE_AGENT", "")
	if err := joined.Keep(home, joined.Master{Addr: "master:1", Token: "hld_x", Device: "dev_1", At: at}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { joined.Forget(home) })
}

func startHome(t *testing.T, home, file string, at int64) {
	t.Helper()
	if err := SetBoardAside(home, file, time.Unix(at, 0)); err != nil {
		t.Fatal(err)
	}
}

// A home that joined a master and left it gets back the board it set aside, byte for byte, and the start after moves nothing.
func TestAHomeThatLeftGetsBackTheBoardItSetAside(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "db.sqlite")
	boardAt(t, home, file, "own")
	joinAt(t, home, 7)
	startHome(t, home, file, 100)
	aside := asideIn(home)
	if len(aside) != 1 {
		t.Fatalf("set aside: %v", aside)
	}
	before, _ := os.ReadFile(aside[0])
	boardAt(t, home, file, "joined")
	if err := joined.Forget(home); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		startHome(t, home, file, 200)
		if got := asideIn(home); len(got) != 0 {
			t.Fatalf("still set aside: %v", got)
		}
		if after, _ := os.ReadFile(file); !bytes.Equal(before, after) {
			t.Fatal("the board put back is not the one set aside, unchanged")
		}
	}
	if got := mineOf(t, file); got != "own" {
		t.Fatalf("the board is %q", got)
	}
}

// A runner keeps no board: a home that left with none gets back the one it set aside; with none set aside, a marked board is dropped
// for a fresh one.
func TestAHomeThatLeftWithNoBoardOrNoneSetAside(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "db.sqlite")
	boardAt(t, home, file, "own")
	joinAt(t, home, 7)
	startHome(t, home, file, 100)
	joined.Forget(home)
	startHome(t, home, file, 200)
	if got := mineOf(t, file); got != "own" {
		t.Fatalf("the board is %q", got)
	}

	other := t.TempDir()
	file = filepath.Join(other, "db.sqlite")
	joinAt(t, other, 7)
	boardAt(t, other, file, "joined")
	joined.Forget(other)
	startHome(t, other, file, 200)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the joined board was kept: %v", err)
	}
}

// A home that never joined keeps its board, and the boards beside it, as they are.
func TestAHomeThatNeverJoinedIsUntouched(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "db.sqlite")
	boardAt(t, home, file, "own")
	before, _ := os.ReadFile(file)
	startHome(t, home, file, 100)
	if after, _ := os.ReadFile(file); !bytes.Equal(before, after) || len(asideIn(home)) != 0 {
		t.Fatal("a home that never joined had its board moved or changed")
	}
}

// Of two boards set aside, the newest without the mark comes back: a newer one the home opened while joined stays aside.
func TestTheNewestUnmarkedBoardSetAsideComesBack(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "db.sqlite")
	boardAt(t, home, file, "older")
	os.Rename(file, filepath.Join(home, "db.set-aside-100.sqlite"))
	boardAt(t, home, file, "newer")
	os.Rename(file, filepath.Join(home, "db.set-aside-200.sqlite"))
	joinAt(t, home, 7)
	boardAt(t, home, file, "joined")
	os.Rename(file, filepath.Join(home, "db.set-aside-300.sqlite"))
	boardAt(t, home, file, "joined again")
	joined.Forget(home)
	startHome(t, home, file, 400)
	if got := mineOf(t, file); got != "newer" {
		t.Fatalf("the board put back is %q", got)
	}
	if got := asideIn(home); len(got) != 2 {
		t.Fatalf("set aside: %v", got)
	}
}
