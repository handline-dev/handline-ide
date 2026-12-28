// Package storetest opens a migrated database for a test without migrating it again: the schema is built once per test binary and each
// test gets a copy of the bytes. The migrations are most of a database-backed test's time.
package storetest

import (
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

var (
	once     sync.Once
	template []byte
	templErr error
)

// Owner is the display name of the owner every test database has, p1.
const Owner = "Owner"

// ownerKey is the owner's person key.
const ownerKey = "p1"

// migrated is a new database as the daemon's first start leaves it: schema at the latest version and the owner, p1, made; WAL
// checkpointed away by the close.
func migrated() ([]byte, error) {
	once.Do(func() {
		dir, err := os.MkdirTemp("", "storetest")
		if err != nil {
			templErr = err
			return
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "db.sqlite")
		d, err := store.Open(path)
		if err != nil {
			templErr = err
			return
		}
		if _, templErr = actor.EnsureOwner(d, func() string { return Owner }); templErr != nil {
			d.Close()
			return
		}
		if templErr = d.Close(); templErr == nil {
			template, templErr = os.ReadFile(path)
		}
	})
	return template, templErr
}

// OpenAt is store.Open(path): when no database is at path yet, the migrated template is copied there first (its folder made), so the
// schema is already at the latest version; one that exists is opened as it is. It returns the connection and the error as store.Open
// does, and is not closed for the caller. The owner's store is attached (Usage).
func OpenAt(t testing.TB, path string) (*sql.DB, error) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		if err := Seed(path); err != nil {
			return nil, err
		}
	}
	d, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	Usage(t, d)
	return d, nil
}

// Seed puts the migrated template at path, its folder made, unless a database is there already: for a caller that opens the file
// itself (a daemon serving it) and would otherwise migrate it from nothing.
func Seed(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	b, err := migrated()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Open is a new database in the test's temp dir, closed when the test ends.
func Open(t testing.TB) *sql.DB {
	t.Helper()
	d, err := OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// Main is a package's TestMain for tests that run in parallel: the process environment is set once, not by t.Setenv in each test. The
// variables in blank are cleared (the founder is the caller, whatever session runs the suite) and HANDLINE_TEST_ROOT is a stand-in user
// home for the protected store. onStart, if set, runs before the tests.
func Main(m *testing.M, blank []string, onStart func()) {
	for _, k := range blank {
		os.Setenv(k, "")
	}
	root, err := os.MkdirTemp("", "testroot")
	if err != nil {
		panic(err)
	}
	os.Setenv("HANDLINE_TEST_ROOT", root)
	if onStart != nil {
		onStart()
	}
	code := m.Run()
	os.RemoveAll(root)
	os.Exit(code)
}

// Stmt is a statement with its arguments, for a list of seed statements some of which bind a value.
type Stmt struct {
	Text sqltext.SQL
	Args []any
}

// Q is the statement text with its arguments.
func Q(text sqltext.SQL, args ...any) Stmt { return Stmt{text, args} }

// String is the statement's text, for a failure message.
func (s Stmt) String() string { return string(s.Text) }

// Exec runs q, with its arguments, on d, failing the test when it fails.
func Exec(t testing.TB, d interface {
	Exec(string, ...any) (sql.Result, error)
}, q sqltext.SQL, args ...any) {
	t.Helper()
	if _, err := d.Exec(string(q), args...); err != nil {
		t.Fatal(err)
	}
}

// ExecAll runs each statement on d in order, failing the test on the first that fails.
func ExecAll(t testing.TB, d interface {
	Exec(string, ...any) (sql.Result, error)
}, stmts ...Stmt) {
	t.Helper()
	for _, s := range stmts {
		Exec(t, d, s.Text, s.Args...)
	}
}

// ForgetShared closes the shared handle on path and lets the next Shared open a fresh one, for a test that removes its home.
func ForgetShared(path string) {
	if d, _ := store.SharedIfThere(path); d != nil {
		d.Close()
	}
	store.Lend(path, nil)
}

// Usage attaches a store of a person to d (in the test's temp dir) and returns its usage_samples table, the name a test writes a
// sample to: the board's own usage_samples is a read-only view over the attached stores. The person is the owner, p1; the same call
// again gives the same table.
func Usage(t testing.TB, d *sql.DB) sqltext.SQL {
	t.Helper()
	if err := store.AttachPerson(d, ownerKey, filepath.Join(t.TempDir(), "store.sqlite")); err != nil {
		t.Fatal(err)
	}
	return sqltext.Ident(store.PersonSchema(ownerKey)) + ".usage_samples"
}

// TokenCalls is Usage for the token log: the person store's token_calls table, which the board's token_calls view reads.
func TokenCalls(t testing.TB, d *sql.DB) sqltext.SQL {
	t.Helper()
	return sqltext.ReplaceAll(Usage(t, d), "usage_samples", "token_calls")
}

// TranscriptEvents is Usage for the transcript: the person store's transcript_events table, which the board's transcript_events view reads.
func TranscriptEvents(t testing.TB, d *sql.DB) sqltext.SQL {
	t.Helper()
	return sqltext.ReplaceAll(Usage(t, d), "usage_samples", "transcript_events")
}
