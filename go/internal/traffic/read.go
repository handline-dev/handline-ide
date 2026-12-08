package traffic

import (
	"database/sql"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// Read is the totals of the hours from the one since falls in, one row per device and traffic, and the first of those hours
// counted (zero for none).
func Read(db *sql.DB, since time.Time) (rows []dbpkg.TrafficHour, first time.Time, err error) {
	rows, err = dbpkg.TrafficSince(db, since.Unix()/3600*3600)
	if err != nil {
		return nil, time.Time{}, err
	}
	var low int64
	for _, r := range rows {
		if low == 0 || r.Hour < low {
			low = r.Hour
		}
	}
	if low != 0 {
		first = time.Unix(low, 0).UTC()
	}
	return rows, first, nil
}

// MaxDays bounds the days traffic.get reads back.
const MaxDays = 366

// Handler is traffic.get: the totals of the last days (7 when not given), from what was written by the last minute.
func Handler(db *sql.DB, now func() time.Time) func(c *rpc.Conn, p map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		days := int64(7)
		if v, has := p["days"]; has {
			n, ok := rpc.AsInt(v)
			if !ok || n < 1 || n > MaxDays {
				return nil, rpc.BadRequestError("days is a whole number from 1 to 366", "days", rpc.InvalidParams)
			}
			days = n
		}
		rows, first, err := Read(db, now().Add(-time.Duration(days)*24*time.Hour))
		if err != nil {
			return nil, err
		}
		out := []map[string]any{}
		for _, r := range rows {
			out = append(out, map[string]any{"device": r.Device, "traffic": r.Traffic, "msgs_in": r.MsgsIn, "msgs_out": r.MsgsOut,
				"bytes_in": r.BytesIn, "bytes_out": r.BytesOut, "peak_bps": r.PeakBps})
		}
		var since any
		if !first.IsZero() {
			since = first.Format(time.RFC3339)
		}
		return map[string]any{"days": days, "since": since, "rows": out}, nil
	}
}
