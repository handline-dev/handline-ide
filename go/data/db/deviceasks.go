package db

import "database/sql"

// DeviceAskRow is one approval a person's devices were asked for a new Mac joining.
type DeviceAskRow struct {
	ID, Person, Name, Email, State string
	AtNanos                        int64
	By, Device                     string // who settled it and on which device
}

// SaveDeviceAsk keeps the row of an ask, as it is now.
func SaveDeviceAsk(q Q, r DeviceAskRow) error {
	_, err := q.Exec(`INSERT INTO device_ask_rows(id, person, name, email, state, at_ns, by_name, by_device) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET state = excluded.state, at_ns = excluded.at_ns, by_name = excluded.by_name, by_device = excluded.by_device`,
		r.ID, r.Person, r.Name, r.Email, r.State, r.AtNanos, r.By, r.Device)
	return err
}

// EndStaleDeviceAsks ends each ask still waiting, as of now: its Mac's connection went with the daemon that held it. Rows older than
// since are dropped.
func EndStaleDeviceAsks(q Q, nowNanos, sinceNanos int64) error {
	if _, err := q.Exec("DELETE FROM device_ask_rows WHERE at_ns < ?", sinceNanos); err != nil {
		return err
	}
	_, err := q.Exec("UPDATE device_ask_rows SET state = 'ended', at_ns = MIN(at_ns, ?) WHERE state = 'waiting'", nowNanos)
	return err
}

// DeviceAsks is every ask kept, the oldest first.
func DeviceAsks(q Q) ([]DeviceAskRow, error) {
	return Collect[DeviceAskRow](q.Query("SELECT id, person, name, email, state, at_ns, by_name, by_device FROM device_ask_rows ORDER BY at_ns, id"))(
		func(rows *sql.Rows) (DeviceAskRow, error) {
			var r DeviceAskRow
			return r, rows.Scan(&r.ID, &r.Person, &r.Name, &r.Email, &r.State, &r.AtNanos, &r.By, &r.Device)
		})
}
