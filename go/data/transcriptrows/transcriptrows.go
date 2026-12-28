// Package transcriptrows holds the statements that write and number an agent's transcript rows across the person stores.
package transcriptrows

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// TranscriptCursor is the holder cursor of agent in any store: the highest when an earlier owner's store holds one too. found is false for none.
func TranscriptCursor(q *sql.Tx, agent string) (holder string, seq int64, found bool, err error) {
	err = q.QueryRowContext(context.Background(), "SELECT holder, seq FROM transcript_cursors WHERE agent = ? ORDER BY seq DESC LIMIT 1", agent).Scan(&holder, &seq)
	if err == sql.ErrNoRows {
		return "", 0, false, nil
	}
	return holder, seq, err == nil, err
}

// TranscriptTop is the largest seq agent has in any of stores (person store schema names), 0 for none: an agent that switched to another
// person's account has rows in the store before, and its numbering goes on from there.
func TranscriptTop(q *sql.Tx, stores []string, agent string) (seq int64, err error) {
	var tops []sqltext.SQL
	var args []any
	for _, name := range stores {
		tops = append(tops, "SELECT MAX(seq) AS seq FROM "+store.Schema(name)+".transcript_events WHERE agent = ?")
		args = append(args, agent)
	}
	err = q.QueryRowContext(context.Background(), string("SELECT COALESCE(MAX(seq), 0) FROM ("+sqltext.Join(tops, " UNION ALL ")+")"), args...).Scan(&seq)
	return seq, err
}

// InsertTranscript stores one transcript row in the store schema.
func InsertTranscript(q *sql.Tx, schema sqltext.SQL, id int64, agent string, seq, at int64, kind string, item any, body string) error {
	_, err := q.ExecContext(context.Background(), string(sqltext.ReplaceAll("INSERT INTO @store.transcript_events(id, agent, seq, at, kind, item, body) VALUES(?,?,?,?,?,?,?)", "@store", schema)),
		id, agent, seq, at, kind, item, body)
	return err
}

// PruneTranscript deletes agent's rows up to seq upto in every one of stores.
func PruneTranscript(q *sql.Tx, stores []string, agent string, upto int64) error {
	for _, name := range stores {
		if _, err := q.ExecContext(context.Background(), string("DELETE FROM "+store.Schema(name)+".transcript_events WHERE agent = ? AND seq <= ?"), agent, upto); err != nil {
			return err
		}
	}
	return nil
}

// SaveTranscriptCursor keeps agent's one holder cursor in schema: the one another store holds goes.
func SaveTranscriptCursor(q *sql.Tx, stores []string, schema sqltext.SQL, agent, holder string, seq int64) error {
	for _, name := range stores {
		if store.Schema(name) == schema {
			continue
		}
		if _, err := q.ExecContext(context.Background(), string("DELETE FROM "+store.Schema(name)+".transcript_cursors WHERE agent = ?"), agent); err != nil {
			return err
		}
	}
	_, err := q.ExecContext(context.Background(), string(sqltext.ReplaceAll("INSERT INTO @store.transcript_cursors(agent, holder, seq) VALUES(?,?,?) ON CONFLICT(agent) DO UPDATE SET holder=excluded.holder, seq=excluded.seq", "@store", schema)), agent, holder, seq)
	return err
}
