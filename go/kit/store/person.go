package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"weak"

	"github.com/handline/handline/go/kit/sqltext"
)

// A person's own store is a second SQLite file (personmigrations/), in the person's folder on the machine that holds it. The board's
// connections attach every store this machine holds, each under its own schema (PersonSchema), and a temp view of the board's name
// (usage_samples) joins them, so a reader keeps its SQL and its joins to the board. A write names its store: the person it belongs to is
// asked of the board (accounts.owner) and the row goes to that schema, through PersonSchemaOf; a machine without that store fails.

// MaxPersonStores is how many stores one machine attaches: SQLite attaches 10 files to a connection (SQLITE_MAX_ATTACHED, which the
// SQLite built into the driver keeps). The next is left out with one line in the log, and its usage is missing from this machine's views.
const MaxPersonStores = 10

// ErrNoPersonStore is the failure of a write for a person whose store the daemon holds no attachment of.
var ErrNoPersonStore = errors.New("no store of the person is attached")

type personStore struct{ person, path string }

type personList struct {
	mu     sync.Mutex
	list   []personStore
	active atomic.Bool // the board has no usage_samples of its own, so the attached stores and their view stand in for it
	full   bool        // the cap was reached and said
}

func (l *personList) snapshot() []personStore {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]personStore(nil), l.list...)
}

// PersonSchema is the schema name a person's store is attached under: hex of the key, so any key makes a name.
func PersonSchema(person string) string { return "p_" + hex.EncodeToString([]byte(person)) }

// usageColumns are the columns of the person store's usage_samples, in the view's order.
const usageColumns sqltext.SQL = "id, account, ts, collected_at, windows, logged_out, extra"

// usageView is the temp view of the board's name over the attached stores.
func usageView(stores []personStore) sqltext.SQL {
	if len(stores) == 0 {
		return "CREATE TEMP VIEW usage_samples AS SELECT 0 AS id, '' AS account, 0 AS ts, NULL AS collected_at, NULL AS windows, " +
			"0 AS logged_out, NULL AS extra WHERE 0"
	}
	var parts []sqltext.SQL
	for _, s := range stores {
		parts = append(parts, "SELECT "+usageColumns+" FROM "+sqltext.Ident(PersonSchema(s.person))+".usage_samples")
	}
	return "CREATE TEMP VIEW usage_samples AS " + sqltext.Join(parts, " UNION ALL ")
}

// setUp attaches the person stores to a new connection and makes the view over them. Until the board has dropped its own usage_samples
// (migration step 257) the board's table is what readers use, and nothing is attached or made.
func (g *guard) setUp(conn driver.Conn) error {
	ex, ok := conn.(driver.ExecerContext)
	if !ok {
		return nil
	}
	if !g.persons.active.Load() {
		return nil
	}
	var stores []personStore
	for _, s := range g.persons.snapshot() {
		if _, err := ex.ExecContext(context.Background(), "ATTACH DATABASE ? AS "+string(sqltext.Ident(PersonSchema(s.person))),
			[]driver.NamedValue{{Ordinal: 1, Value: sqltext.FileDSN(s.path, "")}}); err != nil {
			log.Printf("store: the store of %s is not attached to a connection, so its usage is missing there: %v", s.person, err) // one broken store does not stop the board
			continue
		}
		stores = append(stores, s)
	}
	_, err := ex.ExecContext(context.Background(), string(usageView(stores)), nil)
	return err
}

// AttachPerson makes person's store at path (its folder made, the schema brought to the latest step) and attaches it to every connection
// of db, now and later: the connections open now are let go as they are returned. It is a no-op for a person already attached. Beyond
// MaxPersonStores one line is logged and the store is left out.
func AttachPerson(db *sql.DB, person, path string) error {
	v, ok := guards.Load(weak.Make(db))
	if !ok {
		return errors.New("store: not a database this package opened")
	}
	g := v.(*guard)
	l := &g.persons
	l.mu.Lock()
	for _, s := range l.list {
		if s.person == person {
			l.mu.Unlock()
			return nil
		}
	}
	if len(l.list) >= MaxPersonStores {
		if !l.full {
			l.full = true
			log.Printf("store: %d person stores are attached, the most one machine holds: %s's is left out, and its usage is missing from this machine's views", MaxPersonStores, person)
		}
		l.mu.Unlock()
		return nil
	}
	l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	own, err := open(path, notServing, personSet)
	if err != nil {
		return fmt.Errorf("open the store of %s: %w", person, err)
	}
	own.Close()
	l.mu.Lock()
	for _, s := range l.list { // another call may have attached it, or filled the last place, while the file was opened
		if s.person == person {
			l.mu.Unlock()
			return nil
		}
	}
	if len(l.list) >= MaxPersonStores {
		l.mu.Unlock()
		return nil
	}
	l.list = append(l.list, personStore{person, path})
	sort.Slice(l.list, func(i, j int) bool { return l.list[i].person < l.list[j].person })
	l.mu.Unlock()
	g.gen.Add(1)
	return nil
}

type queryer interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

// PersonSchemas are the schemas of the person stores q's connection has attached, by name.
func PersonSchemas(q queryer) ([]string, error) {
	return texts(q.Query("SELECT name FROM pragma_database_list WHERE name LIKE 'p\\_%' ESCAPE '\\' ORDER BY name"))
}

// texts is the one text column of rows, all of it read and the rows closed.
func texts(rows *sql.Rows, err error) (out []string, _ error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		out = append(out, text)
	}
	return out, rows.Err()
}

// PersonSchemaOf is the quoted schema of person's store on q's connection; ErrNoPersonStore when this machine does not hold it.
func PersonSchemaOf(q queryer, person string) (sqltext.SQL, error) {
	var n int
	if err := q.QueryRow("SELECT COUNT(*) FROM pragma_database_list WHERE name = ?", PersonSchema(person)).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("%w: %s", ErrNoPersonStore, person)
	}
	return sqltext.Ident(PersonSchema(person)), nil
}

// Schema is the quoted form of a schema name PersonSchemas gave.
func Schema(name string) sqltext.SQL { return sqltext.Ident(name) }

// PersonStorePath is the file of person's store under home: in the person's own folder (paths.PersonDir).
func PersonStorePath(home, person string) string {
	return filepath.Join(home, "people", person, "store.sqlite")
}

// hooks are the Go parts of a set's steps, by step number.
func (set schemaSet) hooks() map[int]func(*sql.DB, string) error {
	if set == boardSet {
		return map[int]func(*sql.DB, string) error{257: moveUsageSamples}
	}
	return nil
}

const moveUsage sqltext.SQL = `INSERT OR IGNORE INTO moving.usage_samples(id, account, ts, collected_at, windows, logged_out, extra)
	SELECT u.id, u.account, u.ts, u.collected_at, u.windows, u.logged_out, u.extra FROM main.usage_samples u
	JOIN main.accounts a ON a.name = u.account WHERE a.owner = ?`

// moveUsageSamples copies the board's usage_samples to the store of each account's owner, before the step drops the table. Rows of an
// account the board no longer lists have no owner and are left behind. It can run again after a stop: rows copied already are kept as they
// are (the same ids).
func moveUsageSamples(db *sql.DB, boardPath string) error {
	home := filepath.Dir(boardPath)
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	owners, err := texts(conn.QueryContext(ctx, "SELECT DISTINCT a.owner FROM main.accounts a JOIN main.usage_samples u ON u.account = a.name"))
	if err != nil {
		return err
	}
	for _, owner := range owners {
		path := PersonStorePath(home, owner)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		own, err := open(path, notServing, personSet)
		if err != nil {
			return fmt.Errorf("open the store of %s: %w", owner, err)
		}
		own.Close()
		if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS moving", sqltext.FileDSN(path, "")); err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, string(moveUsage), owner)
		if _, derr := conn.ExecContext(ctx, "DETACH DATABASE moving"); err == nil {
			err = derr
		}
		if err != nil {
			return fmt.Errorf("move the usage of %s: %w", owner, err)
		}
	}
	return nil
}

// AttachOwners attaches the store of every account's owner: the people whose accounts this machine samples hold their usage here.
func AttachOwners(db *sql.DB, home string) error {
	owners, err := texts(db.QueryContext(context.Background(), "SELECT DISTINCT owner FROM accounts ORDER BY owner"))
	if err != nil {
		return err
	}
	for _, owner := range owners {
		if err := AttachPerson(db, owner, PersonStorePath(home, owner)); err != nil {
			return err
		}
	}
	return nil
}

// AttachOwnerOf attaches the store of the owner of account acct, for an account added since the daemon started.
func AttachOwnerOf(db *sql.DB, home, acct string) error {
	var owner string
	if err := db.QueryRowContext(context.Background(), "SELECT owner FROM accounts WHERE name = ?", acct).Scan(&owner); err != nil {
		return err
	}
	return AttachPerson(db, owner, PersonStorePath(home, owner))
}

type queryExecer interface {
	queryer
	Exec(string, ...any) (sql.Result, error)
}

var sampleWrites sync.Mutex // the next id is read and used in two statements: writers go one at a time

// WriteUsageSample adds one usage sample of account acct to the store of the account's owner, which must be attached
// (PersonSchemaOf). The id is one past the highest of every store attached, so ids rise across stores and a reader that goes on
// from the last id it saw misses no row of another person's.
func WriteUsageSample(q queryExecer, acct string, ts int64, collected any, windows string, loggedOut bool, extra any) error {
	sampleWrites.Lock()
	defer sampleWrites.Unlock()
	var owner string
	if err := q.QueryRow("SELECT owner FROM accounts WHERE name = ?", acct).Scan(&owner); err != nil {
		return fmt.Errorf("usage sample of %s: %w", acct, err)
	}
	schema, err := PersonSchemaOf(q, owner)
	if err != nil {
		return fmt.Errorf("usage sample of %s: %w", acct, err)
	}
	schemas, err := PersonSchemas(q)
	if err != nil {
		return err
	}
	var tops []sqltext.SQL
	for _, name := range schemas {
		tops = append(tops, "SELECT MAX(id) AS id FROM "+Schema(name)+".usage_samples")
	}
	var id int64
	if err := q.QueryRow(string("SELECT COALESCE(MAX(id), 0) + 1 FROM (" + sqltext.Join(tops, " UNION ALL ") + ")")).Scan(&id); err != nil {
		return err
	}
	_, err = q.Exec(string(sqltext.ReplaceAll("INSERT INTO @store.usage_samples(id, account, ts, collected_at, windows, logged_out, extra) VALUES(?,?,?,?,?,?,?)",
		"@store", schema)), id, acct, ts, collected, windows, loggedOut, extra)
	return err
}

// PruneUsageSamples deletes the usage samples older than before from every store attached, and reports how many.
func PruneUsageSamples(q queryExecer, before int64) (int64, error) {
	schemas, err := PersonSchemas(q)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, name := range schemas {
		res, err := q.Exec(string(sqltext.ReplaceAll("DELETE FROM @store.usage_samples WHERE ts < ?", "@store", Schema(name))), before)
		if err != nil {
			return total, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
