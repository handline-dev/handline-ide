package githubconn

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
)

// Get is one person's connection on one machine, or an empty state before its first report.
func Get(q db.Q, person, node string) (Row, error) {
	row, err := scan(q.QueryRow("SELECT person, node, state, conn, gh_id, login, name, attempt, attempt_at, last, since FROM github_connections WHERE person = ? AND node = ?", person, node))
	if errors.Is(err, sql.ErrNoRows) {
		return Row{Person: person, Node: node, State: NotConnected}, nil
	}
	return row, err
}

func scan(source interface{ Scan(...any) error }) (Row, error) {
	var row Row
	fields := []any{&row.Person, &row.Node, &row.State, &row.Conn, &row.ID, &row.Login, &row.Name, &row.Attempt, &row.AttemptAt, &row.Last, &row.Since}
	err := source.Scan(fields...)
	return row, err
}

// Apply reads, compares and writes the transition in one transaction.
func Apply(database *sql.DB, person, node string, event Event) (Result, error) {
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := ApplyTo(tx, person, node, event)
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}

// ApplyTo applies an event under the caller's transaction, including a heartbeat's link fence.
func ApplyTo(q db.Q, person, node string, event Event) (Result, error) {
	row, err := Get(q, person, node)
	if err != nil {
		return Result{}, err
	}
	result, err := Step(row, event)
	if err != nil {
		return result, err
	}
	if result.Row != row {
		err = put(q, result.Row)
	}
	return result, err
}

// List is all durable connection rows, including offline devices.
func List(q db.Q) ([]Row, error) {
	rows, err := q.Query("SELECT person, node, state, conn, gh_id, login, name, attempt, attempt_at, last, since FROM github_connections ORDER BY person, node")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Row
	for rows.Next() {
		row, err := scan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// OnNode is the rows a device's next complete report can update.
func OnNode(q db.Q, node string) ([]Row, error) {
	rows, err := List(q)
	if err != nil {
		return nil, err
	}
	var out []Row
	for _, row := range rows {
		if row.Node == node {
			out = append(out, row)
		}
	}
	return out, nil
}

// DeleteNode forgets states only when a device leaves the team.
func DeleteNode(q db.Q, node string) error {
	_, err := q.Exec("DELETE FROM github_connections WHERE node = ?", node)
	return err
}

// Begin mints and keeps an identity before its process is asked to start.
func Begin(database *sql.DB, person, node string, at int64) (Row, error) {
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return Row{}, err
	}
	defer func() { _ = tx.Rollback() }()
	row, err := BeginTo(tx, person, node, at)
	if err != nil {
		return Row{}, err
	}
	return row, tx.Commit()
}

// BeginTo reserves a login identity inside the caller's transaction.
func BeginTo(q db.Q, person, node string, at int64) (Row, error) {
	row, err := Get(q, person, node)
	if err != nil {
		return Row{}, err
	}
	var running int
	if err := q.QueryRow("SELECT COUNT(*) FROM github_connections WHERE person = ? AND attempt != ''", person).Scan(&running); err != nil {
		return Row{}, err
	}
	if running != 0 {
		return Row{}, errors.New("a GitHub login for this person is already in progress")
	}
	if row.Last == int64(^uint64(0)>>1) {
		return Row{}, errors.New("GitHub login identities exhausted")
	}
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return Row{}, err
	}
	id := fmt.Sprintf("%d-%s", row.Last+1, hex.EncodeToString(suffix[:]))
	result, err := Step(row, Event{Kind: Connect, Attempt: id, At: at})
	if err != nil {
		return Row{}, err
	}
	if err := put(q, result.Row); err != nil {
		return Row{}, err
	}
	return result.Row, nil
}

func put(q db.Q, row Row) error {
	_, err := q.Exec(`INSERT INTO github_connections(person,node,state,conn,gh_id,login,name,attempt,attempt_at,last,since)
		VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(person,node) DO UPDATE SET state=excluded.state, conn=excluded.conn,
		gh_id=excluded.gh_id, login=excluded.login, name=excluded.name, attempt=excluded.attempt,
		attempt_at=excluded.attempt_at, last=excluded.last, since=excluded.since`, row.Person, row.Node, row.State,
		row.Conn, row.ID, row.Login, row.Name, row.Attempt, row.AttemptAt, row.Last, row.Since)
	return err
}
