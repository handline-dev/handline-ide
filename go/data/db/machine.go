package db

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/kit/joined"
)

// MachineIDKey is the meta row the machine's id was kept in before it had its own file; NodeID seeds the file from it.
const MachineIDKey = "machine_id"

// NodeID is this machine's id (joined.NodeID), made at the daemon's start. A home that had one in meta keeps it, and the meta row
// goes, so a copy of the board made later seeds no other machine with it.
func NodeID(home string, q Q) (string, error) {
	id, err := joined.NodeID(home, func() (string, error) { v, _, err := Meta(q, MachineIDKey); return v, err })
	if err != nil {
		return "", err
	}
	_, err = q.Exec("DELETE FROM meta WHERE name = ?", MachineIDKey)
	return id, err
}

// KeepOwnNode writes this machine's row in nodes: its owner (the first owner person) and last_seen now; joined_at stays what the first
// write gave it.
func KeepOwnNode(q Q, id string, now int64) error {
	_, err := q.Exec(`INSERT INTO nodes(id, person, joined_at, last_seen)
		VALUES(?, (SELECT MIN(id) FROM people WHERE role = 'owner'), ?, ?)
		ON CONFLICT(id) DO UPDATE SET last_seen = excluded.last_seen`,
		id, now, now)
	return err
}

// NodeName is a machine's one name, its device's. A node row with no device is only ever the master's own before it has one: it is
// named own, the name the computer gives itself (sysres.MachineName). "" when there is no such node.
func NodeName(q Q, node, own string) (string, error) {
	var name sql.NullString
	err := q.QueryRow("SELECT d.name FROM nodes n LEFT JOIN devices d ON d.id = n.device WHERE n.id = ?", node).Scan(&name)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", err
	case !name.Valid:
		return own, nil
	}
	return name.String, nil
}

// RenameDevice gives device id name unless another device has it, as letters go regardless of case: found is false when there is no
// such device, taken when another one has the name.
func RenameDevice(q Q, id, name string) (found, taken bool, err error) {
	r, err := q.Exec(`UPDATE devices SET name = ? WHERE id = ?
		AND NOT EXISTS (SELECT 1 FROM devices o WHERE o.name = ? COLLATE NOCASE AND o.id <> ?)`, name, id, name, id)
	if err != nil {
		return false, false, err
	}
	if n, _ := r.RowsAffected(); n > 0 {
		return true, false, nil
	}
	var here int
	if err := q.QueryRow("SELECT COUNT(*) FROM devices WHERE id = ?", id).Scan(&here); err != nil {
		return false, false, err
	}
	return here > 0, here > 0, nil
}

// AccountDevice is device id's id at the account server, "" while it has none.
func AccountDevice(q Q, id string) (acct string, err error) {
	err = q.QueryRow("SELECT COALESCE(MAX(account_device), '') FROM devices WHERE id = ?", id).Scan(&acct)
	return acct, err
}

// SetAccountDevice keeps acct as device id's id at the account server; an error when there is no such device.
func SetAccountDevice(q Q, id, acct string) error {
	r, err := q.Exec("UPDATE devices SET account_device = ? WHERE id = ?", acct, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return errors.New("no such device: " + id)
	}
	return nil
}
