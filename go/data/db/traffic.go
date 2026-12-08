package db

import (
	"context"
	"database/sql"
)

// TrafficHour is one row of traffic_hours: what the network doors carried in one hour to one kind of device, of one kind of traffic.
type TrafficHour struct {
	Hour                               int64 // the hour's start in unix seconds; in TrafficSince, the first hour counted
	Device, Traffic                    string
	MsgsIn, MsgsOut, BytesIn, BytesOut int64
	PeakBps                            int64
}

// AddTrafficHours adds rows to traffic_hours in one transaction, each peak kept as the larger of the two.
func AddTrafficHours(d *sql.DB, rows []TrafficHour) error {
	ctx := context.Background()
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, r := range rows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_hours(hour, device, traffic, msgs_in, msgs_out, bytes_in, bytes_out, peak_bps)
			VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(hour, device, traffic) DO UPDATE SET msgs_in = msgs_in + excluded.msgs_in,
			msgs_out = msgs_out + excluded.msgs_out, bytes_in = bytes_in + excluded.bytes_in, bytes_out = bytes_out + excluded.bytes_out,
			peak_bps = MAX(peak_bps, excluded.peak_bps)`,
			r.Hour, r.Device, r.Traffic, r.MsgsIn, r.MsgsOut, r.BytesIn, r.BytesOut, r.PeakBps); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TrafficSince is the totals of the hours from hour on, one row per device and traffic in that order, each peak the largest.
func TrafficSince(d *sql.DB, hour int64) ([]TrafficHour, error) {
	q, err := d.QueryContext(context.Background(), `SELECT MIN(hour), device, traffic, SUM(msgs_in), SUM(msgs_out), SUM(bytes_in),
		SUM(bytes_out), MAX(peak_bps) FROM traffic_hours WHERE hour >= ? GROUP BY device, traffic ORDER BY device, traffic`, hour)
	if err != nil {
		return nil, err
	}
	defer q.Close()
	var out []TrafficHour
	for q.Next() {
		out = append(out, TrafficHour{})
		r := &out[len(out)-1]
		if err := q.Scan(&r.Hour, &r.Device, &r.Traffic, &r.MsgsIn, &r.MsgsOut, &r.BytesIn, &r.BytesOut, &r.PeakBps); err != nil {
			return nil, err
		}
	}
	return out, q.Err()
}

// DeviceKind is a paired device's kind, "" when it has none or cannot be read.
func DeviceKind(d *sql.DB, id string) string {
	var kind string
	_ = d.QueryRowContext(context.Background(), "SELECT COALESCE(kind, '') FROM devices WHERE id = ?", id).Scan(&kind)
	return kind
}
