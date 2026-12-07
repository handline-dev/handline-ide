package daemon

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/handline/handline/go/kit/joined"
)

// SetBoardAside runs before the board opens, with the daemon's singleton held. On a home that joined a master (hl device join), the
// board it ran alone on is checkpointed and moved aside, unchanged (db.set-aside-<unix>.sqlite next to it), and its name recorded when
// the join recorded the board as the home's own (joined.OwnBoard), so PutBoardBack finds it at leave.
func SetBoardAside(home, file string, now time.Time) error {
	if _, ok := joined.Of(home); !ok {
		return nil
	}
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	raw, err := sql.Open("sqlite", "file:"+file+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	var busy, pages, done int
	err = raw.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &pages, &done)
	if cerr := raw.Close(); err == nil {
		err = cerr
	}
	if err == nil && busy != 0 {
		err = errors.New("a reader holds it")
	}
	if err != nil {
		return fmt.Errorf("checkpoint the board before setting it aside: %w", err)
	}
	aside := filepath.Join(filepath.Dir(file), "db.set-aside-"+strconv.FormatInt(now.Unix(), 10)+".sqlite")
	v, recorded := joined.BoardOf(home)
	switch kept := filepath.Join(filepath.Dir(file), v); {
	case recorded && asideName(v) && sameFile(file, kept): // set aside before a start cut off: only the board's own name goes
	case recorded && (v == joined.OwnBoard || asideName(v) && !exists(kept)): // the home's own board, recorded before it moves
		if err := joined.KeepBoard(home, filepath.Base(aside)); err != nil {
			return err
		}
		fallthrough
	default:
		if err := os.Link(file, aside); err != nil { // never over a board set aside before
			return err
		}
	}
	if err := os.Remove(file); err != nil {
		return err
	}
	for _, f := range []string{file + "-wal", file + "-shm"} {
		os.Remove(f) // empty after the checkpoint
	}
	return nil
}

// PutBoardBack runs before the board opens, with the daemon's singleton held. On a home that keeps no master's credential (it left),
// the board its join set aside comes back, unchanged, as the record of its own board names it; the record goes. Nothing moves while a
// credential is kept, readable or not, when db.sqlite is another board, or when the recorded file is gone: a fresh board opens. A start
// cut off halfway finishes at the next one.
func PutBoardBack(home, file string, log func(string, ...any)) error {
	if home == "" || joined.Holds(home) {
		return nil
	}
	v, ok := joined.BoardOf(home)
	if !ok {
		return nil
	}
	aside := filepath.Join(filepath.Dir(file), v)
	if !asideName(v) {
		log("board: this home joined with no board of its own set aside: nothing to put back")
		return joined.ForgetBoard(home)
	}
	asideInfo, err := os.Stat(aside)
	if errors.Is(err, fs.ErrNotExist) {
		log("board: the board this home set aside, %s, is not there: nothing to put back", v)
		return joined.ForgetBoard(home)
	} else if err != nil {
		return err
	}
	switch info, err := os.Stat(file); {
	case errors.Is(err, fs.ErrNotExist):
		for _, s := range []string{"-wal", "-shm"} { // a board's journal with no board is not this board's
			if err := os.Remove(file + s); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		for _, s := range []string{"-wal", "-shm", ""} { // the board last: until it is there, the next start does this again
			if err := os.Link(aside+s, file+s); err != nil && (s == "" || !errors.Is(err, fs.ErrNotExist)) {
				return fmt.Errorf("put the board back: %w", err)
			}
		}
	case err != nil:
		return err
	case !os.SameFile(info, asideInfo):
		log("board: this home has a board other than the one it set aside, %s: it stays, and so does %s", filepath.Base(file), v)
		return joined.ForgetBoard(home)
	}
	for _, s := range []string{"-wal", "-shm", ""} {
		if err := os.Remove(aside + s); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	log("board: this home left its master: the board it set aside, %s, is back", v)
	return joined.ForgetBoard(home)
}

// asideName is whether v names a board SetBoardAside set aside: a file next to the board, never the board itself.
func asideName(v string) bool {
	ok, _ := filepath.Match("db.set-aside-*.sqlite", v)
	return ok && filepath.Base(v) == v
}

func exists(file string) bool {
	_, err := os.Lstat(file)
	return !errors.Is(err, fs.ErrNotExist)
}

// sameFile is whether a and b are one file.
func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}
