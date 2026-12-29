// Package storecopyrows holds the statements that read a restored copy of a person's store: a chat read of a machine that cannot reach
// the main computer.
package storecopyrows

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/kit/sqltext"
	_ "github.com/handline/handline/go/kit/store" // registers the sqlite driver
)

// Limit is how many of an agent's newest rows of each kind a read gives.
const Limit = 200

// Say is a message between a person and an agent.
type Say struct {
	ID, TS                int64
	From, To, Body, State string
}

// Row is a row of an agent's transcript.
type Row struct {
	ID, Seq, At int64
	Kind, Body  string
}

// Chat is what a copy holds of the chat of person with agent.
type Chat struct {
	Says       []Say
	Transcript []Row
}

// Read opens the restored store file at path read-only and reads the chat of person with agent from it, oldest first.
func Read(path, person, agent string) (Chat, error) {
	db, err := sql.Open("sqlite", sqltext.FileDSN(path, "mode=ro"))
	if err != nil {
		return Chat{}, err
	}
	defer db.Close()
	var chat Chat
	rs, err := db.QueryContext(context.Background(),
		"SELECT id, ts, requester, target, body, state FROM requests WHERE kind = 'say' AND "+
			"((requester = ? AND target = ?) OR (requester = ? AND target = ?)) ORDER BY id DESC LIMIT ?",
		person, agent, agent, person, Limit)
	if err != nil {
		return Chat{}, err
	}
	defer rs.Close()
	for rs.Next() {
		var s Say
		if err := rs.Scan(&s.ID, &s.TS, &s.From, &s.To, &s.Body, &s.State); err != nil {
			return Chat{}, err
		}
		chat.Says = append([]Say{s}, chat.Says...)
	}
	if err := rs.Err(); err != nil {
		return Chat{}, err
	}
	tr, err := db.QueryContext(context.Background(),
		"SELECT id, seq, at, kind, body FROM transcript_events WHERE agent = ? ORDER BY id DESC LIMIT ?", agent, Limit)
	if err != nil {
		return Chat{}, err
	}
	defer tr.Close()
	for tr.Next() {
		var r Row
		if err := tr.Scan(&r.ID, &r.Seq, &r.At, &r.Kind, &r.Body); err != nil {
			return Chat{}, err
		}
		chat.Transcript = append([]Row{r}, chat.Transcript...)
	}
	return chat, tr.Err()
}
