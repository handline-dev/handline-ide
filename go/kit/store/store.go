// Package store opens the daemon's sqlite database and brings its schema up from the steps in migrations/, the first of which is the
// whole base (docs/design/people-workspaces.md).
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"modernc.org/sqlite" // pure Go: the build needs no C toolchain

	"github.com/handline/handline/go/kit/sqltext"
)

//go:embed migrations
var migrationFiles embed.FS

const (
	migrateWait   = 60 * time.Second
	busyTimeoutMS = 10000 // a locked database is waited on up to 10s before the call fails
	// cacheKiB is each connection's page cache. The default (2 MB) holds a sliver of a database of hundreds of MB, so every read of a list
	// went back to the file for its pages, a syscall each, and that was most of the daemon's read time.
	cacheKiB = 65536
	// mmapBytes of the file are read through a memory map. In WAL any commit by another connection empties every other connection's
	// page cache at its next read, so on a busy board most reads start cold whatever cacheKiB is; the map serves those pages from the
	// OS's file cache without a read syscall and a copy each. It is the most SQLite maps (SQLITE_MAX_MMAP_SIZE).
	mmapBytes = 0x7fff0000
	// maxIdle connections stay open between reads, for idleFor: the default of 2 closed most of a burst's connections, and each one
	// opened again parsed the schema and started with an empty cache. A warm pool can hold up to maxIdle caches (512 MB), for CPU.
	maxIdle = 8
	idleFor = time.Minute
)

// ErrSchema means the database cannot be used by this code as it stands.
var ErrSchema = errors.New("schema")

// ErrNewer is the ErrSchema case where the database is ahead of this code by a step that is not additive: the fix is to update
// handline, not to touch the board. An error that is ErrNewer is also ErrSchema.
var ErrNewer = errors.New("database newer than this code")

type migration struct {
	version  int
	name     string
	additive bool
	sql      sqltext.SQL
}

// additiveMark is an additive step's first line: a step that only adds, so code one step behind may still use the database.
const additiveMark = "-- additive"

// migrations are the steps in migrations/, one NNNN_name.sql file each, by number: the base first, then one number after another
// (tools/go_schema.py checks the same).
func migrations() ([]migration, error) {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries { // ReadDir sorts by name, and the zero-padded number leads the name
		file := e.Name()
		num, name, ok := strings.Cut(strings.TrimSuffix(file, ".sql"), "_")
		version, err := strconv.Atoi(num)
		if !strings.HasSuffix(file, ".sql") || !ok || err != nil || len(num) != 4 || strings.Trim(num, "0123456789") != "" || name == "" {
			return nil, fmt.Errorf("migrations/%s: a step is named NNNN_name.sql", file)
		}
		if want := baseVersion + len(out); version != want {
			return nil, fmt.Errorf("migrations/%s: step %d is numbered %d", file, want, version)
		}
		body, err := sqltext.Embedded(migrationFiles, "migrations/"+file)
		if err != nil {
			return nil, err
		}
		first, _, _ := strings.Cut(string(body), "\n")
		out = append(out, migration{version, name, strings.TrimRight(first, "\r") == additiveMark, body})
	}
	if len(out) == 0 || out[0].name != baseName {
		return nil, fmt.Errorf("migrations: the first step is %d_%s", baseVersion, baseName)
	}
	return out, nil
}

// LatestVersion is the schema version this code knows.
func LatestVersion() int {
	ms, err := migrations()
	if err != nil || len(ms) == 0 {
		return 0
	}
	return ms[len(ms)-1].version
}

// Open opens the database (WAL, synchronous NORMAL, foreign keys, a 10 s busy timeout) and brings it to the latest step under a lock
// file, so two processes opening a new database at once make it once. A database ahead of this code is used only when every step it
// does not know only added; the old layout, and a database with tables but no steps, are refused. A database behind this code that a
// daemon is serving (Serve) is refused, not migrated: the daemon's code would no longer match its board.
func Open(path string) (*sql.DB, error) {
	return open(path, false)
}

// Serving is the serve lock a daemon holds on its board while it serves it; the zero value holds nothing.
type Serving struct{ f *os.File }

// Release lets the board go, after the daemon's last use of it.
func (s *Serving) Release() {
	if s != nil && s.f != nil {
		s.f.Close()
		s.f = nil
	}
}

// Serve is Open for the daemon that will serve the board: it waits for the serve lock, migrates, and holds the lock until Release, so
// no other process migrates the board under it.
func Serve(path string) (*sql.DB, *Serving, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, nil, err
	}
	f, err := takeLock(path + ".serve-lock")
	if err != nil {
		return nil, nil, err
	}
	db, err := open(path, true)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return db, &Serving{f}, nil
}

// open opens path; serving is whether the caller holds its serve lock. Any other opener takes the serve lock shared, which keeps a
// daemon from starting to serve the board while it migrates and fails while one serves it: the board is then migrated by no one else.
func open(path string, serving bool) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	server := ""
	if !serving {
		f, holder, err := tryLock(path+".serve-lock", syscall.LOCK_SH)
		if err != nil {
			return nil, err
		}
		if f != nil {
			defer f.Close()
		} else {
			server = holder
		}
	}
	var lock *os.File
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if server != "" {
			return nil, served(path, 0, LatestVersion(), server)
		}
		if lock, err = takeLock(path + ".migrate-lock"); err != nil {
			return nil, err
		}
		defer lock.Close() // closing the file drops the flock
		if err := create(path); err != nil {
			return nil, err
		}
	}
	g := &guard{}
	db := sql.OpenDB(guardedConnector{drv: &sqlite.Driver{}, dsn: dsn(path), g: g})
	register(db, g)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxIdleTime(idleFor)
	if err := bringUp(db, path, lock != nil, server); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// dsn is the connection string: one connection per pragma set, since modernc applies _pragma to every connection the pool opens.
// AutoCheckpointPages leaves the WAL's checkpoints to the board's copy (Litestream checkpoints at 1000 pages) rather than every writer.
func dsn(path string) string {
	return sqltext.FileDSN(path, "_pragma=busy_timeout("+strconv.Itoa(busyTimeoutMS)+")&_pragma=journal_mode(WAL)"+
		"&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=cache_size(-"+strconv.Itoa(cacheKiB)+")"+
		"&_pragma=mmap_size("+strconv.Itoa(mmapBytes)+")"+
		"&_pragma=wal_autocheckpoint("+strconv.Itoa(AutoCheckpointPages)+")&_txlock=immediate")
}

// AutoCheckpointPages is the WAL size, in pages, at which a writer checkpoints by itself: above the 1000 the board's copy checkpoints
// at, as Litestream asks of the app beside it.
const AutoCheckpointPages = 10000

// create makes an empty WAL database at path under the migrate lock: made aside and renamed in, so no opener sees it before it is WAL
// (two connections switching one file to WAL at once fail SQLITE_BUSY). Another process may have made it while this one waited.
func create(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	tmp := path + ".new"
	for _, f := range []string{tmp, tmp + "-wal", tmp + "-shm"} { // a crashed create's, which sqlite would replay
		os.Remove(f)
	}
	d, err := sql.Open("sqlite", sqltext.FileDSN(tmp, "_pragma=journal_mode(WAL)"))
	if err == nil {
		err = d.Ping()
		d.Close()
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func version(db *sql.DB) (int, error) {
	var v int
	err := db.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_version").Scan(&v)
	if err != nil && strings.Contains(err.Error(), "no such table") {
		return 0, nil
	}
	return v, err
}

func tooNew(path string, have, latest int) error {
	return fmt.Errorf("%w: %w: %s is at schema version %d, newer than the %d this code knows: update handline before using it",
		ErrSchema, ErrNewer, path, have, latest)
}

func hasAdditiveColumn(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) (bool, error) {
	rows, err := q.Query("PRAGMA table_info(schema_version)")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == "additive" {
			return true, nil
		}
	}
	return false, rows.Err()
}

// newerStepsOnlyAdd is true when every step this code does not know was recorded as additive: it only added
// tables and columns, so this code, which names none of them, runs on the database as it is. A step recorded
// without the mark, or a database with no marks at all, is not trusted.
func newerStepsOnlyAdd(db *sql.DB, latest int) (bool, error) {
	if ok, err := hasAdditiveColumn(db); err != nil || !ok {
		return false, err
	}
	var n int
	err := db.QueryRow("SELECT COUNT(*) FROM schema_version WHERE version > ? AND additive = 0", latest).Scan(&n)
	return n == 0, err
}

// The base is step 100, not 1, and is not additive: the old layout ran steps 1 to 51, so an old binary finds the new base newer than it
// knows and refuses it rather than running its own steps on top. A database with any step below the base is the old layout, which this
// code never reads.
const (
	baseVersion = 100
	baseName    = "base"
)

func refuseOldLayout(db *sql.DB, path string) error {
	var n int
	err := db.QueryRow("SELECT COUNT(*) FROM schema_version WHERE version < ?", baseVersion).Scan(&n)
	if err != nil && strings.Contains(err.Error(), "no such table") {
		return nil
	}
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: %s is the old layout, which this daemon does not read: move the home aside and start a new one", ErrSchema, path)
	}
	return nil
}

func served(path string, have, latest int, server string) error {
	return fmt.Errorf("%w: %s is at schema version %d, behind the %d this code knows, and a daemon (pid %s) is serving it: "+
		"only the daemon that serves a board migrates it", ErrSchema, path, have, latest, server)
}

// bringUp brings db to the latest step; locked is whether the caller holds the migrate lock already, server the pid of the daemon
// serving the board when that is another process.
func bringUp(db *sql.DB, path string, locked bool, server string) error {
	ms, err := migrations()
	if err != nil {
		return err
	}
	latest := ms[len(ms)-1].version
	if err := refuseOldLayout(db, path); err != nil {
		return err
	}
	if have, err := version(db); err != nil {
		return err
	} else if have == latest {
		return nil
	} else if have > latest {
		if ok, err := newerStepsOnlyAdd(db, latest); err != nil {
			return err
		} else if !ok {
			return tooNew(path, have, latest)
		}
		return nil
	}
	if server != "" {
		have, _ := version(db)
		return served(path, have, latest, server)
	}
	if !locked {
		lock, err := takeLock(path + ".migrate-lock")
		if err != nil {
			return err
		}
		defer lock.Close() // closing the file drops the flock
	}
	have, err := version(db)
	if err != nil {
		return err
	}
	if have > latest {
		if ok, err := newerStepsOnlyAdd(db, latest); err != nil {
			return err
		} else if !ok {
			return tooNew(path, have, latest)
		}
		return nil // another process brought it ahead while this one waited for the lock
	}
	if have == 0 {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master").Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: %s predates schema versions, which this daemon does not read: move the home aside and start a new one", ErrSchema, path)
		}
	}
	if have > 0 {
		copyBoard(db, path, have)
	}
	for _, m := range ms {
		if m.version <= have {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(context.Background(), string(m.sql)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS schema_version (version INTEGER PRIMARY KEY, " +
			"name TEXT NOT NULL, applied_at INTEGER NOT NULL, additive INTEGER NOT NULL DEFAULT 0)"); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.Exec("INSERT INTO schema_version(version, name, applied_at, additive) VALUES(?, ?, ?, ?)",
			m.version, m.name, time.Now().Unix(), m.additive); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// keepCopies is how many copies taken before a migration stay beside the board.
const keepCopies = 2

// copyBoard writes one copy of the board, as it is at schema version have, next to it before steps run on it, and keeps the latest
// keepCopies of them. The way back is to stop the app and put a copy in place of db.sqlite. It never stops the start: a copy that is
// skipped for lack of room, or fails, is logged and the migration goes on.
func copyBoard(db *sql.DB, path string, have int) {
	info, err := os.Stat(path)
	if err != nil {
		log.Printf("store: no copy before the migration of %s: %v", path, err)
		return
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(filepath.Dir(path), &fs); err != nil {
		log.Printf("store: no copy before the migration of %s: %v", path, err)
		return
	}
	if free := int64(fs.Bavail) * int64(fs.Bsize); free < 2*info.Size() {
		log.Printf("store: copy before the migration of %s skipped: %d bytes free, under twice its %d", path, free, info.Size())
		return
	}
	name := fmt.Sprintf("%s.v%d.copy", path, have)
	tmp := name + ".new"
	os.Remove(tmp)
	if _, err := db.ExecContext(context.Background(), "VACUUM INTO ?", tmp); err != nil {
		os.Remove(tmp)
		log.Printf("store: copy before the migration of %s failed: %v", path, err)
		return
	}
	if err := os.Rename(tmp, name); err != nil {
		os.Remove(tmp)
		log.Printf("store: copy before the migration of %s failed: %v", path, err)
		return
	}
	pruneCopies(path)
}

// pruneCopies removes all but the latest keepCopies copies, the highest schema versions.
func pruneCopies(path string) {
	files, _ := filepath.Glob(path + ".v*.copy")
	byVersion := map[int]string{}
	var versions []int
	for _, f := range files {
		v, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(f, path+".v"), ".copy"))
		if err != nil {
			continue
		}
		byVersion[v] = f
		versions = append(versions, v)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(versions)))
	for i, v := range versions {
		if i >= keepCopies {
			os.Remove(byVersion[v])
		}
	}
}

// takeLock waits up to migrateWait for the lock file, so two processes exclude each other.
func takeLock(file string) (*os.File, error) {
	deadline := time.Now().Add(migrateWait)
	for {
		f, holder, err := tryLock(file, syscall.LOCK_EX)
		if f != nil || err != nil {
			return f, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%w: %s has been busy for %.0fs, held by pid %s: wait for it, or end it and try again",
				ErrSchema, file, migrateWait.Seconds(), holder)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// tryLock takes the lock file (how: LOCK_EX or LOCK_SH) without waiting, an exclusive one with this pid written in it; nil and the
// holder's pid when another process holds it.
func tryLock(file string, how int) (*os.File, string, error) {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, "", err
	}
	if err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB); err != nil {
		f.Close()
		if err != syscall.EWOULDBLOCK {
			return nil, "", err
		}
		holder := "another process"
		if b, _ := os.ReadFile(file); len(strings.TrimSpace(string(b))) > 0 {
			holder = strings.TrimSpace(string(b))
		}
		return nil, holder, nil
	}
	if how == syscall.LOCK_EX {
		f.Truncate(0)
		f.WriteString(strconv.Itoa(os.Getpid()))
	}
	return f, "", nil
}
