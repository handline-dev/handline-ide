package db

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/kit/joined"
)

// ClusterNameKey is the cluster's name: two random words given at the first start without one, changed by the owner.
const ClusterNameKey = "cluster_name"

// machineIDKey is the meta row the machine's id was kept in before it had its own file; NodeID seeds the file from it.
const machineIDKey = "machine_id"

// NodeID is this machine's id (joined.NodeID), made at the daemon's start. A home that had one in meta keeps it, and the meta row
// goes, so a copy of the board made later seeds no other machine with it.
func NodeID(home string, q Q) (string, error) {
	id, err := joined.NodeID(home, func() (string, error) { v, _, err := Meta(q, machineIDKey); return v, err })
	if err != nil {
		return "", err
	}
	_, err = q.Exec("DELETE FROM meta WHERE name = ?", machineIDKey)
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

// SameNodePerson is whether nodes a and b belong to the same person, a row with no person being the first owner's; false when either
// row is missing.
func SameNodePerson(q Q, a, b string) (bool, error) {
	var same bool
	err := q.QueryRow(`SELECT COALESCE(n.person, o.id) IS COALESCE(m.person, o.id)
		FROM nodes n, nodes m, (SELECT MIN(id) AS id FROM people WHERE role = 'owner') o WHERE n.id = ? AND m.id = ?`, a, b).Scan(&same)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return same, err
}

// SetNodeDoor keeps the door node serves at (its address, its certificate's fingerprint and its identity key's).
func SetNodeDoor(q Q, node, addr, fp, signer string) error {
	_, err := q.Exec(`UPDATE nodes SET door = ?, door_fp = ?, door_signer = ? WHERE id = ?
		AND (COALESCE(door, '') <> ? OR COALESCE(door_fp, '') <> ? OR COALESCE(door_signer, '') <> ?)`, addr, fp, signer, node, addr, fp, signer)
	return err
}

// KeepNodeBeat keeps what a heartbeat of node says of its row: seen now, and the door it would serve at as the master, nil for none.
func KeepNodeBeat(q Q, node string, now int64, addr, fp, signer *string) error {
	_, err := q.Exec("UPDATE nodes SET last_seen = ?, door = ?, door_fp = ?, door_signer = ? WHERE id = ?", now, addr, fp, signer, node)
	return err
}

// RaiseMasterNumber gives node the master number n, unless it has a higher one.
func RaiseMasterNumber(q Q, node string, n int64) error {
	_, err := q.Exec("UPDATE nodes SET master_number = MAX(master_number, ?) WHERE id = ?", n, node)
	return err
}

// TurnNodeOnIfNone switches node On when no machine is On; false when one was.
func TurnNodeOnIfNone(q Q, node string) (bool, error) {
	r, err := q.Exec("UPDATE nodes SET working = 1 WHERE id = ? AND NOT EXISTS (SELECT 1 FROM nodes WHERE working = 1)", node)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// NodeIDs is every machine of the cluster, linked now or not, in id order.
func NodeIDs(q Q) ([]string, error) {
	return Collect[string](q.Query("SELECT id FROM nodes ORDER BY id"))(func(rs *sql.Rows) (id string, err error) {
		return id, rs.Scan(&id)
	})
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

// renameDevice gives device id name unless another device has it, as letters go regardless of case: found is false when there is no
// such device, taken when another one has the name.
func renameDevice(q Q, id, name string) (found, taken bool, err error) {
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
