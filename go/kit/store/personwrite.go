package store

import (
	"database/sql"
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

// nextID is one past the highest id of table in every store attached, so ids rise across stores and a reader that goes on from the last
// id it saw misses no row of another person's.
func nextID(q queryer, table sqltext.SQL) (int64, error) {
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

// WriteUsageSample adds one usage sample of account acct to the store of the account's owner, which must be attached.
func WriteUsageSample(q queryExecer, acct string, ts int64, collected any, windows string, loggedOut bool, extra any) error {
	sampleWrites.Lock()
	defer sampleWrites.Unlock()
	schema, err := storeOf(q, "usage sample", acct)
	if err != nil {
		return err
	}
	id, err := nextID(q, "usage_samples")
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
// row are what c reports less what the session's other responses reported.
func WriteTokenCall(q queryExecer, c TokenCall) error {
	sampleWrites.Lock()
	defer sampleWrites.Unlock()
	schema, err := storeOf(q, "token call", c.Account)
	if err != nil {
		return err
	}
	id, err := nextID(q, "token_calls")
	if err != nil {
		return err
	}
	_, err = q.Exec(string(sqltext.ReplaceAll("INSERT INTO @store.token_calls(id, account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, cc1h, agent, task_id, node, reported_usd) "+
		"VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,? - COALESCE((SELECT SUM(reported_usd) FROM @store.token_calls WHERE session = ? AND req <> ?), 0)) ON CONFLICT(session, req) DO UPDATE SET "+
		"out=MAX(out, excluded.out), thinking=MAX(thinking, excluded.thinking), "+
		"inp=MAX(inp, excluded.inp), cc=MAX(cc, excluded.cc), cr=MAX(cr, excluded.cr), cc1h=MAX(cc1h, excluded.cc1h), "+
		"task_id=CASE WHEN agent = '' THEN excluded.task_id ELSE task_id END, agent=CASE WHEN agent = '' THEN excluded.agent ELSE agent END, "+
		"node=CASE WHEN node = '' THEN excluded.node ELSE node END", "@store", schema)),
		id, c.Account, c.Session, c.Req, c.TS, c.Model, c.Cwd, c.Side, c.Inp, c.CC, c.CR, c.Out, c.Think, c.CC1h, c.Agent, c.Task, c.Node, c.ReportedUSD, c.Session, c.Req)
	return err
}

// PruneUsageSamples deletes the usage samples older than before from every store attached, and reports how many.
func PruneUsageSamples(q queryExecer, before int64) (int64, error) {
	return prune(q, "usage_samples", before)
}

// PruneTokenCalls deletes the token calls older than before from every store attached, and reports how many.
func PruneTokenCalls(q queryExecer, before int64) (int64, error) {
	return prune(q, "token_calls", before)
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
