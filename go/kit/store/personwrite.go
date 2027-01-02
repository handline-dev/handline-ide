package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/handline/handline/go/kit/sqltext"
)

// The writes of the rows a person's store holds. Each names its store in Go: the owner of the account the row is of is asked of the
// board (accounts.owner), and the row goes to that owner's schema, which the machine must hold (PersonSchemaOf).

type queryExecer interface {
	queryer
	Exec(string, ...any) (sql.Result, error)
}

var sampleWrites sync.Mutex // the next id is read and used in two statements: writers go one at a time

// storeOf is the quoted schema of the store of the owner of account acct.
func storeOf(q queryer, what, acct string) (sqltext.SQL, error) {
	var owner string
	if err := q.QueryRow("SELECT owner FROM accounts WHERE name = ?", acct).Scan(&owner); err != nil {
		return "", fmt.Errorf("%s of %s: %w", what, acct, err)
	}
	schema, err := PersonSchemaOf(q, owner)
	if err != nil {
		return "", fmt.Errorf("%s of %s: %w", what, acct, err)
	}
	return schema, nil
}

// LockWrites holds the writes that number their rows across the stores one at a time (the next id is read and used in separate
// statements): the writer of a batch of transcript rows takes it before it begins its transaction.
func LockWrites() (unlock func()) {
	sampleWrites.Lock()
	return sampleWrites.Unlock
}

// installOwner is the person who owns the install (actor.Owner), the owner of an agent that has none of its own.
const installOwner = "(SELECT 'p' || id FROM people WHERE role = 'owner' AND removed_at IS NULL ORDER BY id LIMIT 1)"

// AgentSchema is the quoted schema of the store of the person whose account runs agent's session, else of the agent's own owner; an
// agent with neither, or whose person's store this machine does not hold, fails (ErrNoPersonStore).
func AgentSchema(q queryer, agent string) (sqltext.SQL, error) {
	var owner sql.NullString
	if err := q.QueryRow("SELECT COALESCE((SELECT a.owner FROM agent_state s JOIN accounts a ON a.name = s.account WHERE s.agent = ?), "+
		"(SELECT g.owner FROM agents g WHERE 'a' || g.id = ?), "+installOwner+")", agent, agent).Scan(&owner); err != nil {
		return "", fmt.Errorf("the person of %s: %w", agent, err)
	}
	if !owner.Valid || owner.String == "" {
		return "", fmt.Errorf("the person of %s: no owner", agent)
	}
	schema, err := PersonSchemaOf(q, owner.String)
	if err != nil {
		return "", fmt.Errorf("%s: %w", agent, err)
	}
	return schema, nil
}

// NextID is one past the highest id of table in every store attached, so ids rise across stores and a reader that goes on from the last
// id it saw misses no row of another person's.
func NextID(q queryer, table sqltext.SQL) (int64, error) {
	schemas, err := PersonSchemas(q)
	if err != nil {
		return 0, err
	}
	var tops []sqltext.SQL
	for _, name := range schemas {
		tops = append(tops, "SELECT MAX(id) AS id FROM "+Schema(name)+"."+table)
	}
	var id int64
	err = q.QueryRow(string("SELECT COALESCE(MAX(id), 0) + 1 FROM (" + sqltext.Join(tops, " UNION ALL ") + ")")).Scan(&id)
	return id, err
}

// NextIDExpr is a scalar subquery, one past the highest id of table in every store attached, for a writer that takes the id in the same
// statement that inserts the row (it takes no lock: a caller outside a transaction holds LockWrites around the statement, so two writers do not read one maximum).
func NextIDExpr(q queryer, table sqltext.SQL) (sqltext.SQL, error) {
	schemas, err := PersonSchemas(q)
	if err != nil {
		return "", err
	}
	var tops []sqltext.SQL
	for _, name := range schemas {
		tops = append(tops, "SELECT MAX(id) AS id FROM "+Schema(name)+"."+table)
	}
	if len(tops) == 0 {
		return "", ErrNoPersonStore
	}
	return "(SELECT COALESCE(MAX(id), 0) + 1 FROM (" + sqltext.Join(tops, " UNION ALL ") + "))", nil
}

// ExecEach runs statement in every store attached, with @store its quoted schema, and adds up the rows each changed: a row is in one
// store, and the writer that knows the row's id and not its store tries them all.
func ExecEach(q queryExecer, statement sqltext.SQL, args ...any) (int64, error) {
	schemas, err := PersonSchemas(q)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, name := range schemas {
		res, err := q.Exec(string(sqltext.ReplaceAll(statement, "@store", Schema(name))), args...)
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

// WriteUsageSample adds one usage sample of account acct to the store of the account's owner, which must be attached.
func WriteUsageSample(q queryExecer, acct string, ts int64, collected any, windows string, loggedOut bool, extra any) error {
	sampleWrites.Lock()
	defer sampleWrites.Unlock()
	schema, err := storeOf(q, "usage sample", acct)
	if err != nil {
		return err
	}
	id, err := NextID(q, "usage_samples")
	if err != nil {
		return err
	}
	_, err = q.Exec(string(sqltext.ReplaceAll("INSERT INTO @store.usage_samples(id, account, ts, collected_at, windows, logged_out, extra) VALUES(?,?,?,?,?,?,?)",
		"@store", schema)), id, acct, ts, collected, windows, loggedOut, extra)
	return err
}

// TokenCall is one API response's spend as the token log keeps it.
type TokenCall struct {
	Account, Session, Req   string
	TS                      int64
	Model, Cwd              string
	Side                    int
	Inp, CC, CR, Out, Think int64
	CC1h                    int64
	Agent                   string
	Task                    any // the task id, nil for none
	Node                    string
	ReportedUSD             *float64 // nil when the call reports none
}

// WriteTokenCall files c in the store of c.Account's owner, which must be attached. One request is written as several lines while it
// streams, the later ones with more output: a row filed already keeps the largest of each. A response read again from another account's
// folder (an account move copies the conversation) keeps the account, agent and task it was first filed with. The reported dollars of the
// row are what c reports less what the session's other responses reported. A call already summed into token_days is not filed again.
func WriteTokenCall(q queryExecer, c TokenCall) error {
	sampleWrites.Lock()
	defer sampleWrites.Unlock()
	schema, err := storeOf(q, "token call", c.Account)
	if err != nil {
		return err
	}
	id, err := NextID(q, "token_calls")
	if err != nil {
		return err
	}
	_, err = q.Exec(string(sqltext.ReplaceAll("INSERT INTO @store.token_calls(id, account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, cc1h, agent, task_id, node, reported_usd) "+
		"SELECT ?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,? - COALESCE((SELECT SUM(reported_usd) FROM @store.token_calls WHERE session = ? AND req <> ?), 0) "+
		"- COALESCE((SELECT reported_usd FROM @store.token_summed_usd WHERE session = ?), 0) "+
		"WHERE NOT EXISTS (SELECT 1 FROM @store.token_summed WHERE key = ?) ON CONFLICT(session, req) DO UPDATE SET "+
		"out=MAX(out, excluded.out), thinking=MAX(thinking, excluded.thinking), "+
		"inp=MAX(inp, excluded.inp), cc=MAX(cc, excluded.cc), cr=MAX(cr, excluded.cr), cc1h=MAX(cc1h, excluded.cc1h), "+
		"task_id=CASE WHEN agent = '' THEN excluded.task_id ELSE task_id END, agent=CASE WHEN agent = '' THEN excluded.agent ELSE agent END, "+
		"node=CASE WHEN node = '' THEN excluded.node ELSE node END", "@store", schema)),
		id, c.Account, c.Session, c.Req, c.TS, c.Model, c.Cwd, c.Side, c.Inp, c.CC, c.CR, c.Out, c.Think, c.CC1h, c.Agent, c.Task, c.Node, c.ReportedUSD, c.Session, c.Req,
		c.Session, summedKey(c.Session, c.Req))
	return err
}

// PruneUsageSamples deletes the usage samples older than before from every store attached, and reports how many.
func PruneUsageSamples(q queryExecer, before int64) (int64, error) {
	return prune(q, "usage_samples", before)
}

func prune(q queryExecer, table sqltext.SQL, before int64) (int64, error) {
	schemas, err := PersonSchemas(q)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, name := range schemas {
		res, err := q.Exec(string(sqltext.ReplaceAll(sqltext.ReplaceAll("DELETE FROM @store.@table WHERE ts < ?", "@store", Schema(name)), "@table", table)), before)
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

// RequestTables are the board's table of requests and each store's, as q's connection holds them: the view requests reads them all, but
// its MAX(id) reads every row, where each table gives its newest id from the end of its key.
func RequestTables(q queryer) ([]sqltext.SQL, error) {
	schemas, err := PersonSchemas(q)
	if err != nil {
		return nil, err
	}
	tables := []sqltext.SQL{"main.board_requests"}
	for _, name := range schemas {
		tables = append(tables, Schema(name)+".requests")
	}
	return tables, nil
}

// newestRequestExpr is a scalar subquery of the highest request id of the board's table and every store, 0 for none.
func newestRequestExpr(q queryer) (sqltext.SQL, error) {
	tables, err := RequestTables(q)
	if err != nil {
		return "", err
	}
	var tops []sqltext.SQL
	for _, t := range tables {
		tops = append(tops, "COALESCE((SELECT MAX(id) FROM "+t+"), 0)")
	}
	return "MAX(" + sqltext.Join(append(tops, "0"), ", ") + ")", nil
}

// NewestRequest is the highest request id of the board's table and every store, 0 for none.
func NewestRequest(q queryer) (int64, error) {
	expr, err := newestRequestExpr(q)
	if err != nil {
		return 0, err
	}
	var id int64
	err = q.QueryRow(string("SELECT " + expr)).Scan(&id)
	return id, err
}

// TakeRequestID is a new request id: one past the highest of the board's table and every store, and past any id the board's table has
// used. The id of a request is one count across the places a request can be held, and it is taken here, in a write to the board, so two
// writers (one to the board, one to a store) never take the same one: the write lock of the board is held to the end of the caller's
// transaction, and an id taken outside one is still past every id taken before.
func TakeRequestID(q queryer) (int64, error) {
	expr, err := newestRequestExpr(q)
	if err != nil {
		return 0, err
	}
	var id int64
	err = q.QueryRow(string("UPDATE main.request_counter SET last = MAX(" + expr +
		", last, COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'board_requests'), 0)) + 1 RETURNING last")).Scan(&id)
	return id, err
}

// NewRequestTable is the table a new request is written to: a say between a person and an agent (either way) goes to that person's
// store, every other request, and a say of a person this machine holds no store of, to the board's table.
func NewRequestTable(q queryer, requester, target, kind string) (sqltext.SQL, error) {
	person := ""
	switch {
	case kind != "say":
	case isKey(requester, 'p') && isKey(target, 'a'):
		person = requester
	case isKey(target, 'p') && isKey(requester, 'a'):
		person = target
	}
	if person == "" {
		return "main.board_requests", nil
	}
	schema, err := PersonSchemaOf(q, person)
	if errors.Is(err, ErrNoPersonStore) {
		return "main.board_requests", nil
	}
	if err != nil {
		return "", err
	}
	return schema + ".requests", nil
}

// isKey is whether key is a key of the kind a letter names followed by digits (a person's p1, an agent's a1), as the board's own SQL
// tests it (actor.PersonSQL): this package cannot import actor, whose tests import it.
func isKey(key string, kind byte) bool {
	return len(key) > 1 && key[0] == kind && key[1] >= '0' && key[1] <= '9'
}

// Counts is how many changes each table has had, the board's and every store's added up (CountsSQL). The stores and their counts are read
// on one connection, so a store attached between the two reads is on both or neither.
func Counts(db *sql.DB) (map[string]int64, error) {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	schemas, err := texts(conn.QueryContext(ctx, PersonSchemasQuery))
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, string(CountsSQL(schemas)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var name string
		var n int64
		if err := rows.Scan(&name, &n); err != nil {
			return nil, err
		}
		out[name] = n
	}
	return out, rows.Err()
}

// ExecRequests runs statement, with @requests the table of requests, on the board's table and then on each store's, and adds up the rows
// they changed: a request is held in one place, and the writer that knows its id and not the place tries each. It is the one way to
// write a request that is already there.
func ExecRequests(q queryExecer, statement sqltext.SQL, args ...any) (sql.Result, error) {
	tables, err := RequestTables(q)
	if err != nil {
		return nil, err
	}
	var total int64
	for _, table := range tables {
		res, err := q.Exec(string(sqltext.ReplaceAll(statement, "@requests", table)), args...)
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		total += n
	}
	return changed(total), nil
}

// changed is the result of a write that went to several places: the rows it changed in all.
type changed int64

func (changed) LastInsertId() (int64, error) {
	return 0, errors.New("store: a write to several places has no last insert id")
}
func (n changed) RowsAffected() (int64, error) { return int64(n), nil }
