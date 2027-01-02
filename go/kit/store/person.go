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
// (usage_samples, token_calls) joins them, so a reader keeps its SQL and its joins to the board. A write names its store: the person it belongs to is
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
	home   string      // the home AttachOwners attached from: a person's store made later is found there (AttachOwnerOfAgent)
}

func (l *personList) snapshot() []personStore {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]personStore(nil), l.list...)
}

// PersonSchema is the schema name a person's store is attached under: hex of the key, so any key makes a name.
func PersonSchema(person string) string { return "p_" + hex.EncodeToString([]byte(person)) }

// movedTable is a table of the board's that each person's store holds a part of: the store's columns, the select list its view gives
// them (the board's names), and a select of no rows of the same shape for a machine that holds no store.
type movedTable struct {
	name    sqltext.SQL
	columns sqltext.SQL // the store table's, in the order the copy and the view give them
	view    sqltext.SQL // what the view selects from each store
	board   sqltext.SQL // what the move reads of the board's table, as u, to fill columns: the token log's id is the board row's rowid
	empty   sqltext.SQL
	owner   sqltext.SQL // the key of the person a board row, as u, belongs to: NULL for a row with no owner left, which the move leaves behind
	base    sqltext.SQL // the board's own table of the rows no store holds, when it stays (board_requests): the view reads it beside the stores
}

// ownerOfAccount is the owner of the account a row of the board names (its account column).
const ownerOfAccount sqltext.SQL = "(SELECT a.owner FROM main.accounts a WHERE a.name = u.account)"

// ownerOfAgent is the person whose account runs the session of the agent a row names (its agent column), else the agent's own owner.
const ownerOfAgent sqltext.SQL = "COALESCE((SELECT a.owner FROM main.agent_state s JOIN main.accounts a ON a.name = s.account WHERE s.agent = u.agent), " +
	"(SELECT g.owner FROM main.agents g WHERE 'a' || g.id = u.agent))"

// ownerOfChat is the person whose chat a row of the board's requests is: its person side when it is a say between a person and an agent,
// else NULL (the row stays on the board).
const ownerOfChat sqltext.SQL = "CASE WHEN u.kind = 'say' AND u.requester GLOB 'p[0-9]*' AND u.target GLOB 'a[0-9]*' THEN u.requester " +
	"WHEN u.kind = 'say' AND u.target GLOB 'p[0-9]*' AND u.requester GLOB 'a[0-9]*' THEN u.target END"

var movedTables = []movedTable{
	{"usage_samples", "id, account, ts, collected_at, windows, logged_out, extra", "id, account, ts, collected_at, windows, logged_out, extra",
		"u.id, u.account, u.ts, u.collected_at, u.windows, u.logged_out, u.extra",
		"SELECT 0 AS id, '' AS account, 0 AS ts, NULL AS collected_at, NULL AS windows, 0 AS logged_out, NULL AS extra WHERE 0", ownerOfAccount, ""},
	// A reader orders by the board's rowid: the view names the store's id so.
	{"token_calls", "id, account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, cc1h, agent, task_id, node, reported_usd",
		"id AS rowid, account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, cc1h, agent, task_id, node, reported_usd",
		"u.rowid, u.account, u.session, u.req, u.ts, u.model, u.cwd, u.side, u.inp, u.cc, u.cr, u.out, u.thinking, u.cc1h, u.agent, u.task_id, u.node, u.reported_usd",
		"SELECT 0 AS rowid, '' AS account, '' AS session, '' AS req, 0 AS ts, '' AS model, '' AS cwd, 0 AS side, 0 AS inp, 0 AS cc, 0 AS cr, " +
			"0 AS out, 0 AS thinking, 0 AS cc1h, '' AS agent, NULL AS task_id, '' AS node, NULL AS reported_usd WHERE 0", ownerOfAccount, ""},
	// The chat feed goes on from the view's rowid, which is the store's id.
	{"transcript_events", "id, agent, seq, at, kind, item, body", "id AS rowid, agent, seq, at, kind, item, body", "u.rowid, u.agent, u.seq, u.at, u.kind, u.item, u.body",
		"SELECT 0 AS rowid, '' AS agent, 0 AS seq, 0 AS at, '' AS kind, NULL AS item, '' AS body WHERE 0", ownerOfAgent, ""},
	{"transcript_cursors", "agent, holder, seq", "agent, holder, seq", "u.agent, u.holder, u.seq",
		"SELECT '' AS agent, '' AS holder, 0 AS seq WHERE 0", ownerOfAgent, ""},
	// A session start's id names it in a transcript row's item: the store keeps the board's id.
	{"session_starts", "id, agent, ts, session_id, cause, resumed, text, prompt, actor, changed, changed_lines, launch",
		"id, agent, ts, session_id, cause, resumed, text, prompt, actor, changed, changed_lines, launch",
		"u.id, u.agent, u.ts, u.session_id, u.cause, u.resumed, u.text, u.prompt, u.actor, u.changed, u.changed_lines, ''",
		"SELECT 0 AS id, '' AS agent, 0 AS ts, NULL AS session_id, '' AS cause, 0 AS resumed, '' AS text, '' AS prompt, '' AS actor, '' AS changed, '' AS changed_lines, '' AS launch WHERE 0", ownerOfAgent, ""},
	// A question's id names it in a chat message that answered it: the store keeps the board's id.
	{"prompt_blocks", "id, agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen, gone_at, answered_at, answer_ok, answer_label, answer_note, answer_by",
		"id, agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen, gone_at, answered_at, answer_ok, answer_label, answer_note, answer_by",
		"u.id, u.agent, u.kind, u.fingerprint, u.title, u.panel, u.detail, u.answerable, u.first_seen, u.last_seen, u.gone_at, u.answered_at, u.answer_ok, u.answer_label, u.answer_note, u.answer_by",
		"SELECT 0 AS id, '' AS agent, '' AS kind, '' AS fingerprint, '' AS title, '' AS panel, '' AS detail, 1 AS answerable, 0 AS first_seen, 0 AS last_seen, NULL AS gone_at, NULL AS answered_at, NULL AS answer_ok, NULL AS answer_label, NULL AS answer_note, NULL AS answer_by WHERE 0", ownerOfAgent, ""},
	// A say between a person and an agent is kept in the store of the person (their side of the row); the board keeps every other request
	// (board_requests) and the view reads it with the stores' rows.
	{"requests", "id, ts, requester, target, body, kind, chain_depth, parent_id, chain_id, state, queue_order, delivered_at, typed_at, typed_session, landed_at, send_now, notice, read_at, state_at, edge_ok, ref, founder_auth, comment_id, quote, answers_prompt, sending, send_op, send_note, send_notices", "id, ts, requester, target, body, kind, chain_depth, parent_id, chain_id, state, queue_order, delivered_at, typed_at, typed_session, landed_at, send_now, notice, read_at, state_at, edge_ok, ref, founder_auth, comment_id, quote, answers_prompt, sending, send_op, send_note, send_notices", "u.id, u.ts, u.requester, u.target, u.body, u.kind, u.chain_depth, u.parent_id, u.chain_id, u.state, u.queue_order, u.delivered_at, u.typed_at, u.typed_session, u.landed_at, u.send_now, u.notice, u.read_at, u.state_at, u.edge_ok, u.ref, u.founder_auth, u.comment_id, u.quote, u.answers_prompt, NULL, NULL, NULL, NULL", "", ownerOfChat, "board_requests"},
}

// view is the temp view of the board's name over the attached stores.
func (t movedTable) createView(stores []personStore) sqltext.SQL {
	var parts []sqltext.SQL
	if t.base != "" {
		parts = append(parts, "SELECT "+t.view+" FROM main."+t.base)
	}
	if len(parts) == 0 && len(stores) == 0 {
		return "CREATE TEMP VIEW " + t.name + " AS " + t.empty
	}
	for _, s := range stores {
		parts = append(parts, "SELECT "+t.view+" FROM "+sqltext.Ident(PersonSchema(s.person))+"."+t.name)
	}
	return "CREATE TEMP VIEW " + t.name + " AS " + sqltext.Join(parts, " UNION ALL ")
}

// setUp attaches the person stores to a new connection and makes the view over them. Until the board has dropped its own usage_samples
// (migration step 257, and the token log's 259) the board's table is what readers use, and nothing is attached or made.
func (g *guard) setUp(conn driver.Conn) error {
	ex, ok := conn.(driver.ExecerContext)
	if !ok {
		return nil
	}
	persons := &g.shared().persons
	if !persons.active.Load() {
		return nil
	}
	var stores []personStore
	for _, s := range persons.snapshot() {
		if _, err := ex.ExecContext(context.Background(), "ATTACH DATABASE ? AS "+string(sqltext.Ident(PersonSchema(s.person))),
			[]driver.NamedValue{{Ordinal: 1, Value: sqltext.FileDSN(s.path, "")}}); err != nil {
			log.Printf("store: the store of %s is not attached to a connection, so its usage is missing there: %v", s.person, err) // one broken store does not stop the board
			continue
		}
		stores = append(stores, s)
	}
	for _, t := range movedTables {
		if _, err := ex.ExecContext(context.Background(), string(t.createView(stores)), nil); err != nil {
			return err
		}
	}
	return nil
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
		return map[int]func(*sql.DB, string) error{257: moveTable(movedTables[0]), 259: moveTable(movedTables[1]), 260: moveTable(movedTables[2]), 261: moveTable(movedTables[3]), 262: moveTable(movedTables[4]), 263: moveTable(movedTables[5]), 265: moveTable(movedTables[6])}
	}
	return nil
}

// moveTable copies the board's rows of t to the store of each account's owner, before the step drops the table. Rows of an account the
// board no longer lists have no owner and are left behind. It can run again after a stop: rows copied already are kept as they are (the
// same ids).
func moveTable(t movedTable) func(*sql.DB, string) error {
	return func(db *sql.DB, boardPath string) error {
		home := filepath.Dir(boardPath)
		ctx := context.Background()
		conn, err := db.Conn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		from := t.name // the board's table of what moves: the name a view over it and the stores does not take
		if t.base != "" {
			from = t.base
		}
		owners, err := texts(conn.QueryContext(ctx, string("SELECT DISTINCT "+t.owner+" FROM main."+from+" u WHERE "+t.owner+" IS NOT NULL")))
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
			_, err = conn.ExecContext(ctx, string("INSERT OR IGNORE INTO moving."+t.name+"("+t.columns+") SELECT "+t.board+
				" FROM main."+from+" u WHERE "+t.owner+" = ?"), owner)
			if _, derr := conn.ExecContext(ctx, "DETACH DATABASE moving"); err == nil {
				err = derr
			}
			if err != nil {
				return fmt.Errorf("move the %s of %s: %w", t.name, owner, err)
			}
		}
		return nil
	}
}

// AttachOwners attaches the store of every account's owner and of every agent's owner, and of the install's owner: the people whose accounts this machine samples hold
// their usage here, and the people whose agents it records hold their transcripts here.
func AttachOwners(db *sql.DB, home string) error {
	if v, ok := guards.Load(weak.Make(db)); ok {
		g := v.(*guard)
		g.persons.mu.Lock()
		g.persons.home = home
		g.persons.mu.Unlock()
	}
	owners, err := texts(db.QueryContext(context.Background(), "SELECT 'p' || id FROM people WHERE removed_at IS NULL UNION SELECT owner FROM accounts UNION SELECT owner FROM agents WHERE owner IS NOT NULL AND owner <> '' UNION SELECT "+installOwner+" WHERE "+installOwner+" IS NOT NULL ORDER BY 1"))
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

// AttachOwnerOfAgent attaches the store of the person whose account runs agent's session (else the agent's owner), for an agent hired or a
// person added since the daemon started. A database whose owners were not attached (AttachOwners) is left as it is.
func AttachOwnerOfAgent(db *sql.DB, agent string) error {
	v, ok := guards.Load(weak.Make(db))
	if !ok {
		return nil
	}
	l := &v.(*guard).persons
	l.mu.Lock()
	home := l.home
	l.mu.Unlock()
	if home == "" {
		return nil
	}
	var owner sql.NullString
	if err := db.QueryRowContext(context.Background(), "SELECT COALESCE((SELECT a.owner FROM agent_state s JOIN accounts a ON a.name = s.account WHERE s.agent = ?), "+
		"(SELECT g.owner FROM agents g WHERE 'a' || g.id = ?), "+installOwner+")", agent, agent).Scan(&owner); err != nil {
		return err
	}
	if !owner.Valid || owner.String == "" {
		return nil
	}
	return AttachPerson(db, owner.String, PersonStorePath(home, owner.String))
}

// AttachOwnerOf attaches the store of the owner of account acct, for an account added since the daemon started.
func AttachOwnerOf(db *sql.DB, home, acct string) error {
	var owner string
	if err := db.QueryRowContext(context.Background(), "SELECT owner FROM accounts WHERE name = ?", acct).Scan(&owner); err != nil {
		return err
	}
	return AttachPerson(db, owner, PersonStorePath(home, owner))
}

// PersonSchemasQuery lists the schemas of the person stores a connection has attached (PersonSchemas, for a caller that holds a
// connection and not a database).
const PersonSchemasQuery = "SELECT name FROM pragma_database_list WHERE name LIKE 'p\\_%' ESCAPE '\\' ORDER BY name"

// CountsSQL is the query of how many changes each table has had: the board's count (table_changes) and that of each person store, whose
// schemas are given, added up by table. A table the stores hold moves its count when a change lands in any of them.
func CountsSQL(schemas []string) sqltext.SQL {
	parts := []sqltext.SQL{"SELECT name, n FROM main.table_changes"}
	for _, name := range schemas {
		parts = append(parts, "SELECT name, n FROM "+Schema(name)+".table_changes")
	}
	return "SELECT name, SUM(n) FROM (" + sqltext.Join(parts, " UNION ALL ") + ") GROUP BY name"
}

// AttachedPersons are the people whose stores db has attached, by key.
func AttachedPersons(db *sql.DB) []string {
	v, ok := guards.Load(weak.Make(db))
	if !ok {
		return nil
	}
	var people []string
	for _, s := range v.(*guard).persons.snapshot() {
		people = append(people, s.person)
	}
	return people
}
