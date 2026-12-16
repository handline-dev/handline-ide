package db

import (
	"context"
	"database/sql"
	"errors"
)

// MacAskAnswered is the event written in an agent's own chat for each macOS permission window of its command that is no longer up.
const MacAskAnswered = "macos_answered"

// MacAsk is the macOS permission windows one command raised on a machine, as that machine's watcher tells them (macask.Row).
type MacAsk struct {
	Node    string
	Ref     string
	Agent   string
	Command string
	Since   int64
	Ended   bool
	Items   []MacAskItem
}

// MacAskItem is one window: what it asks for and its state (waiting, allowed, denied, answered) since At.
type MacAskItem struct {
	Msg, Service, Name, State string
	At                        int64
}

// KeepMacAsk writes what a machine told of a row: the task its agent holds is the one of the first telling. An item no longer waiting
// writes MacAskAnswered in the agent's chat, once.
func KeepMacAsk(d *sql.DB, a MacAsk) error {
	ctx := context.Background()
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM macos_asks WHERE node = ? AND ref = ?", a.Node, a.Ref).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		var task sql.NullInt64
		if a.Agent != "" {
			tid, held, err := CurrentTask(tx, a.Agent)
			if err != nil {
				return err
			}
			task = sql.NullInt64{Int64: tid, Valid: held && tid != 0}
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO macos_asks(node, ref, agent, task_id, command, since, ended) VALUES(?,?,?,?,?,?,?)",
			a.Node, a.Ref, nullStr(a.Agent), task, a.Command, a.Since, a.Ended)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if _, err := tx.ExecContext(ctx, "UPDATE macos_asks SET ended = ? WHERE id = ?", a.Ended, id); err != nil {
			return err
		}
	}
	for _, it := range a.Items {
		var was string
		err := tx.QueryRowContext(ctx, "SELECT state FROM macos_ask_items WHERE ask_id = ? AND msg = ?", id, it.Msg).Scan(&was)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if was == it.State || was != "" && was != "waiting" { // how a window went is final: an older copy told late changes nothing
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO macos_ask_items(ask_id, msg, service, name, state, at) VALUES(?,?,?,?,?,?) "+
			"ON CONFLICT(ask_id, msg) DO UPDATE SET state = excluded.state, at = excluded.at", id, it.Msg, it.Service, it.Name, it.State, it.At); err != nil {
			return err
		}
		if it.State != "waiting" && a.Agent != "" {
			if _, err := addEvent(tx, a.Agent, "", MacAskAnswered, "", it.At, []KV{{"ask", id}, {"name", it.Name}, {"state", it.State}, {"node", a.Node}}); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// MacAskKnown is whether the board has machine node's row ref.
func MacAskKnown(q Q, node, ref string) (bool, error) {
	var n int
	err := q.QueryRow("SELECT COUNT(*) FROM macos_asks WHERE node = ? AND ref = ?", node, ref).Scan(&n)
	return n > 0, err
}
