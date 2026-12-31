package db

import (
	"database/sql"
	"errors"
)

// DeviceOfNode is the device row of node, "" when the node has none.
func DeviceOfNode(q Q, node string) (device string, err error) {
	err = q.QueryRow("SELECT COALESCE((SELECT device FROM nodes WHERE id = ?), '')", node).Scan(&device)
	return device, err
}

// DeviceRemoval is whether device is no longer paired, and the name it had when it was removed ("" when that was not kept).
func DeviceRemoval(q Q, device string) (gone bool, name string, err error) {
	var present int
	if err := q.QueryRow("SELECT COUNT(*) FROM devices WHERE id = ?", device).Scan(&present); err != nil || present > 0 {
		return false, "", err
	}
	err = q.QueryRow("SELECT name FROM removed_devices WHERE device = ?", device).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return true, name, err
}

// PruneRemovedDevices forgets the devices removed at or before the given time (unix seconds).
func PruneRemovedDevices(q Q, through int64) error {
	_, err := q.Exec("DELETE FROM removed_devices WHERE removed_at <= ?", through)
	return err
}
