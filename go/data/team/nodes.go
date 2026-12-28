package team

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// NodesByJoin is every machine's node id in the order they joined.
func NodesByJoin(q db.Q) ([]string, error) {
	return textColumn(q, "SELECT id FROM nodes ORDER BY joined_at, id")
}

// textColumn is the one text column query selects, row by row.
func textColumn(q db.Q, query sqltext.SQL) ([]string, error) {
	rows, err := q.Query(string(query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// PersonKeys is every person's key (p2), removed ones too.
func PersonKeys(q db.Q) ([]string, error) {
	return textColumn(q, "SELECT 'p' || id FROM people ORDER BY id")
}

// AgentKeysNotOf is the key of every agent whose owner is not person.
func AgentKeysNotOf(q db.Q, person string) ([]string, error) {
	rows, err := q.Query("SELECT id FROM agents WHERE owner != ? ORDER BY id", person)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, actor.Key(actor.Agent, id))
	}
	return out, rows.Err()
}

// MachinePerson is the person machine (a node id) is: its node's, else the install's owner; "" before the first start made one.
func MachinePerson(q db.Q, machine string) (string, error) {
	var id sql.NullInt64
	err := q.QueryRow("SELECT person FROM nodes WHERE id = ?", machine).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if id.Valid {
		return actor.Key(actor.Person, id.Int64), nil
	}
	owner, err := actor.Owner(q)
	if errors.Is(err, actor.ErrNoOwner) {
		return "", nil
	}
	return owner, err
}
