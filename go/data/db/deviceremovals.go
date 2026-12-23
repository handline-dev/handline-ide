package db

import (
	"context"
	"database/sql"
	"errors"

	"github.com/handline/handline/go/protocol/devices"
)

// RecordPersonDeviceRemovals snapshots the facts in the same transaction that takes the person off the board.
func RecordPersonDeviceRemovals(tx *sql.Tx, kept devices.Kept, person, remover string, at int64) error {
	if kept == nil || remover == "" || remover == person {
		return nil
	}
	rows, err := tx.QueryContext(context.Background(), "SELECT id, token_hash FROM devices")
	if err != nil {
		return err
	}
	defer rows.Close()
	var pairings []struct{ id, hash string }
	for rows.Next() {
		var pairing struct{ id, hash string }
		if err := rows.Scan(&pairing.id, &pairing.hash); err != nil {
			return err
		}
		if devices.PairingBelongsTo(kept, pairing.id, pairing.hash, person) {
			pairings = append(pairings, pairing)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, pairing := range pairings {
		if err := recordDeviceRemoval(tx, pairing.id, pairing.hash, person, remover, at); err != nil {
			return err
		}
	}
	return nil
}

func (s DeviceStore) RecordRemoval(id, hash, person, remover string, at int64) error {
	return recordDeviceRemoval(s.DB, id, hash, person, remover, at)
}

func recordDeviceRemoval(db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, device, hash, person, remover string, at int64) error {
	_, err := db.ExecContext(context.Background(), `INSERT INTO device_removals(token_hash, device, person, node, machine, account_device, remover, by_name, removed_at)
		SELECT d.token_hash, d.id, ?, n.id, n.machine, d.account_device, ?, COALESCE(p.display_name, ''), ?
		FROM devices d LEFT JOIN nodes n ON n.device = d.id LEFT JOIN people p ON 'p' || p.id = ?
		WHERE d.id = ? AND d.token_hash = ?
		ON CONFLICT(token_hash) DO NOTHING`, person, remover, at, remover, device, hash)
	return err
}

func clearDeviceRemovals(tx *sql.Tx, device devices.Device, person, replaces string) error {
	_, err := tx.ExecContext(context.Background(), `DELETE FROM device_removals WHERE (device = NULLIF(?1, '') AND person = ?5)
		OR machine = NULLIF(?2, '') OR account_device = NULLIF(?3, '')
		OR (node = NULLIF(?4, '') AND (machine IS NULL OR ?2 = '' OR machine = ?2))`,
		replaces, device.Machine, device.AccountDevice, device.Node, person)
	return err
}

func (s DeviceStore) Removal(hash string, after int64) (by string, at int64, err error) {
	err = s.DB.QueryRowContext(context.Background(), "SELECT by_name, removed_at FROM device_removals WHERE token_hash = ? AND removed_at > ?", hash, after).Scan(&by, &at)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return by, at, err
}

func (s DeviceStore) PruneRemovals(through int64) error {
	_, err := s.DB.ExecContext(context.Background(), "DELETE FROM device_removals WHERE removed_at <= ?", through)
	return err
}

// RemovedDoor is where a device that was removed was paired: Address is "" for one paired before addresses were kept, Machine says it
// was a joined machine.
type RemovedDoor struct {
	Address string
	Machine bool
}

// RemovedDoors is the doors of the devices removed after the given time (unix seconds). Removing a device writes one, by a trigger, so
// every way a device goes leaves it.
func (s DeviceStore) RemovedDoors(after int64) ([]RemovedDoor, error) {
	rows, err := s.DB.QueryContext(context.Background(), "SELECT address, machine FROM removed_doors WHERE removed_at > ?", after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RemovedDoor
	for rows.Next() {
		var door RemovedDoor
		if err := rows.Scan(&door.Address, &door.Machine); err != nil {
			return nil, err
		}
		out = append(out, door)
	}
	return out, rows.Err()
}

// PruneRemovedDoors forgets the doors removed at or before the given time.
func (s DeviceStore) PruneRemovedDoors(through int64) error {
	_, err := s.DB.ExecContext(context.Background(), "DELETE FROM removed_doors WHERE removed_at <= ?", through)
	return err
}
