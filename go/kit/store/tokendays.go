package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"

	"github.com/handline/handline/go/kit/sqltext"
)

// A token call is deleted after a while, and what it spent stays in token_days. The sum and the delete are one transaction, so a call is
// in one of the two and never both, and token_summed keeps it from being filed again.

// summedKey names a call in token_summed.
func summedKey(session, req string) int64 {
	sum := sha256.Sum256([]byte(session + "\x00" + req))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

const sumTokenDays sqltext.SQL = "INSERT INTO @store.token_days(day, account, agent, task_id, model, calls, inp, cc, cr, out, thinking, cc1h, reported_usd) " +
	"SELECT ts - ts % 86400, account, agent, COALESCE(task_id, 0), model, COUNT(*), SUM(inp), SUM(cc), SUM(cr), SUM(out), SUM(thinking), SUM(cc1h), SUM(reported_usd) " +
	"FROM @store.token_calls WHERE ts < ? GROUP BY 1, 2, 3, 4, 5 ON CONFLICT(day, account, agent, task_id, model) DO UPDATE SET " +
	"calls=calls+excluded.calls, inp=inp+excluded.inp, cc=cc+excluded.cc, cr=cr+excluded.cr, out=out+excluded.out, " +
	"thinking=thinking+excluded.thinking, cc1h=cc1h+excluded.cc1h, " +
	"reported_usd=COALESCE(reported_usd + excluded.reported_usd, reported_usd, excluded.reported_usd)"

const sumSessionDollars sqltext.SQL = "INSERT INTO @store.token_summed_usd(session, reported_usd) " +
	"SELECT session, SUM(reported_usd) FROM @store.token_calls WHERE ts < ? AND reported_usd IS NOT NULL GROUP BY session " +
	"ON CONFLICT(session) DO UPDATE SET reported_usd=reported_usd+excluded.reported_usd"

// PruneTokenCalls moves the token calls older than before into token_days, in every store attached, and reports how many.
func PruneTokenCalls(db *sql.DB, before int64) (int64, error) {
	sampleWrites.Lock()
	defer sampleWrites.Unlock()
	schemas, err := PersonSchemas(db)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, name := range schemas {
		n, err := pruneStoreCalls(db, Schema(name), before)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func pruneStoreCalls(db *sql.DB, schema sqltext.SQL, before int64) (int64, error) {
	ctx := context.Background()
	in := func(statement sqltext.SQL) sqltext.SQL { return sqltext.ReplaceAll(statement, "@store", schema) }
	var due bool // asked outside the transaction, which takes the write lock: most ticks have nothing to move
	if err := db.QueryRowContext(ctx, string(in("SELECT EXISTS (SELECT 1 FROM @store.token_calls WHERE ts < ?)")), before).Scan(&due); err != nil || !due {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	keys, err := summedKeys(tx, in("SELECT session, req FROM @store.token_calls WHERE ts < ?"), before)
	if err != nil {
		return 0, err
	}
	for _, key := range keys {
		if _, err := tx.ExecContext(ctx, string(in("INSERT OR IGNORE INTO @store.token_summed(key) VALUES(?)")), key); err != nil {
			return 0, err
		}
	}
	for _, statement := range []sqltext.SQL{sumTokenDays, sumSessionDollars} {
		if _, err := tx.ExecContext(ctx, string(in(statement)), before); err != nil {
			return 0, err
		}
	}
	res, err := tx.ExecContext(ctx, string(in("DELETE FROM @store.token_calls WHERE ts < ?")), before)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

func summedKeys(q queryer, query sqltext.SQL, before int64) ([]int64, error) {
	rows, err := q.Query(string(query), before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []int64
	for rows.Next() {
		var session, req string
		if err := rows.Scan(&session, &req); err != nil {
			return nil, err
		}
		keys = append(keys, summedKey(session, req))
	}
	return keys, rows.Err()
}
