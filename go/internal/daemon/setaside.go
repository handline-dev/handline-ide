package daemon

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
)

// joinedKey is the meta row a board made for a joined master keeps the join's time in: a board without it, on a home that joined, is
// the one it ran alone on.
const joinedKey = "master_joined_at"

// SetBoardAside runs before the board opens, with the daemon's singleton held. On a home that joined a master (hl device join), the
// board it ran alone on is checkpointed and moved aside, unchanged (db.set-aside-<unix>.sqlite next to it), so a fresh one opens. On a
// home that joined none, a board left from a join is replaced by the one set aside (putBack).
func SetBoardAside(home, file string, now time.Time) error {
	m, ok := joined.Of(home)
	if !ok {
		return putBack(file)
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
	var at string
	err = raw.QueryRow("SELECT value FROM meta WHERE name = ?", joinedKey).Scan(&at)
	if err == nil && at == strconv.FormatInt(m.At, 10) {
		return raw.Close()
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		raw.Close()
		return fmt.Errorf("read the board before setting it aside: %w", err)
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
	if err := os.Link(file, aside); err != nil { // never over a board set aside before
		return err
	}
	if err := os.Remove(file); err != nil {
		return err
	}
	for _, f := range []string{file + "-wal", file + "-shm"} {
		os.Remove(f) // empty after the checkpoint
	}
	return nil
}

// putBack gives a home that left its master the board it set aside: when its board is missing (a runner keeps none) or is one it
// opened while joined (marked), that board is dropped and the newest set-aside board without the mark moves back, unchanged. With
// none set aside, a fresh board opens. A board without the mark is the home's own and stays. Each step leaves a state the next start
// carries on from.
func putBack(file string) error {
	marked, err := joinedBoard(file)
	if err != nil {
		return err
	}
	if marked {
		if err := os.Remove(file); err != nil { // its log goes next
			return err
		}
	} else if _, err := os.Stat(file); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, f := range []string{file + "-wal", file + "-shm"} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	aside, err := setAside(filepath.Dir(file))
	if err != nil {
		return err
	}
	for _, a := range aside {
		marked, err := joinedBoard(a) // its close folds any log into it, so the file alone is the board
		if err != nil {
			return err
		}
		if !marked {
			return os.Rename(a, file)
		}
	}
	return nil
}

// joinedBoard says whether the board at file carries the join mark; false when there is no board there.
func joinedBoard(file string) (bool, error) {
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	raw, err := sql.Open("sqlite", "file:"+file+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return false, err
	}
	var at string
	err = raw.QueryRow("SELECT value FROM meta WHERE name = ?", joinedKey).Scan(&at)
	cerr := raw.Close()
	if errors.Is(err, sql.ErrNoRows) {
		return false, cerr
	}
	if err != nil {
		return false, fmt.Errorf("read the board %s: %w", filepath.Base(file), err)
	}
	return true, cerr
}

// setAside is the boards set aside in dir, newest first.
func setAside(dir string) ([]string, error) {
	names, err := filepath.Glob(filepath.Join(dir, "db.set-aside-*.sqlite"))
	if err != nil {
		return nil, err
	}
	type board struct {
		path string
		at   int64
	}
	var boards []board
	for _, n := range names {
		at, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(n), "db.set-aside-"), ".sqlite"), 10, 64)
		if err == nil {
			boards = append(boards, board{n, at})
		}
	}
	sort.Slice(boards, func(i, j int) bool { return boards[i].at > boards[j].at })
	out := make([]string, len(boards))
	for i, b := range boards {
		out[i] = b.path
	}
	return out, nil
}

// markJoined keeps the join's time on the board a joined home opened, so the next start leaves it where it is.
func markJoined(home string, q dbpkg.Q) error {
	m, ok := joined.Of(home)
	if !ok {
		return nil
	}
	return dbpkg.SetMeta(q, joinedKey, strconv.FormatInt(m.At, 10))
}
