// Package deviceminutes is the device_minutes table: each device's whole-machine CPU per minute, which the master writes.
package deviceminutes

import (
	"context"
	"database/sql"
)

// Keep writes node's minute of CPU (device_minutes): its average and peak in percent of the whole machine, its cores, and
// whether it is On now (nodes.working; a device with no node row reads On).
func Keep(q *sql.DB, minute int64, node string, avg, peak float64, cores int) error {
	_, err := q.ExecContext(context.Background(), `INSERT OR REPLACE INTO device_minutes(minute, node, cpu_avg, cpu_max, cores, working)
		VALUES (?, ?, ?, ?, ?, COALESCE((SELECT working FROM nodes WHERE id = ?), 1))`,
		minute, node, avg, peak, cores, node)
	return err
}

// Prune removes the device minutes before before (epoch seconds).
func Prune(q *sql.DB, before int64) error {
	_, err := q.ExecContext(context.Background(), "DELETE FROM device_minutes WHERE minute < ?", before)
	return err
}
