package team

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// TaskPlace is the open task an agent holds now, as placement reads it: its device (the machine its session starts on, "" until placed)
// and who opened it. Task is 0 when the agent holds none.
type TaskPlace struct {
	Task             int64
	Device, OpenedBy string
	RunAs            string // the person who took it over, "" for none
}

// TaskPlaceOf is the open task agent (its key) holds now.
func TaskPlaceOf(q db.Q, agent string) (TaskPlace, error) {
	var t TaskPlace
	err := q.QueryRow("SELECT t.id, COALESCE(t.device, ''), t.opened_by, COALESCE(t.run_as, '') FROM agent_state s JOIN tasks t ON t.id = s.current_task "+
		"WHERE s.agent = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL", agent).Scan(&t.Task, &t.Device, &t.OpenedBy, &t.RunAs)
	if errors.Is(err, sql.ErrNoRows) {
		return TaskPlace{}, nil
	}
	return t, err
}

// HasTerminal is whether agent (its key) has a terminal open now.
func HasTerminal(q db.Q, agent string) bool {
	var terminal sql.NullString
	return q.QueryRow("SELECT terminal FROM agent_state WHERE agent = ?", agent).Scan(&terminal) == nil && terminal.String != ""
}

// SessionNodeOf is the machine agent's (its key) session runs on, "" for none or this one.
func SessionNodeOf(q db.Q, agent string) (string, error) {
	return textOf(q, "SELECT node FROM agent_state WHERE agent = ?", agent)
}

// NodeOfDevice is the node id of the machine device (its id) is, "" for a device that is no machine.
func NodeOfDevice(q db.Q, device string) (string, error) {
	return textOf(q, "SELECT id FROM nodes WHERE device = ?", device)
}

// textOf is the one text column query reads for arg, "" for no row or NULL.
func textOf(q db.Q, query sqltext.SQL, arg string) (string, error) {
	var text sql.NullString
	err := q.QueryRow(string(query), arg).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return text.String, err
}
