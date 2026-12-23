package procload

import (
	"database/sql"
	"runtime"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// The master's samples become its device's minutes: a minute is written only once it has ended, with its average, peak, cores and
// the device's On; a minute with no sample has no row, and a week on the rows are pruned.
func TestTheMachinesCPUIsKeptPerMinuteForItsDevice(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for _, q := range []sqltext.SQL{
		`CREATE TABLE nodes (id TEXT PRIMARY KEY, working INTEGER NOT NULL)`,
		`INSERT INTO nodes VALUES ('m', 0)`,
		`CREATE TABLE device_minutes (minute INTEGER NOT NULL, node TEXT NOT NULL, cpu_avg REAL NOT NULL, cpu_max REAL NOT NULL,
			cores INTEGER NOT NULL, working INTEGER NOT NULL, PRIMARY KEY (minute, node))`,
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	rows := []Raw{{PID: 7, PPID: 1, Start: 1000}}
	tr := tracker(&rows, nil, nil)
	devs := &Devices{DB: db}
	tr.Measured = func(at int64, pct float64, cores int) { devs.Add("m", at, pct, cores) }
	base := int64(1_700_000_040) // a minute boundary
	sample := func(at int64) {
		if err := tr.Sample(at); err != nil {
			t.Fatal(err)
		}
	}
	sample(base)
	rows[0].CPUSecs = 10 // 200% of one core over 5s
	sample(base + 5)
	sample(base + 10) // 0%
	devs.Add("r", base+30, 50, 8)
	devs.Add("r", base+40, 0, 0) // no load in the beat: no reading
	devs.Flush(base + 80)        // the minute ended, but a late reading of it may still come
	count := func() int {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM device_minutes").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(); n != 0 {
		t.Fatalf("%d rows within the grace", n)
	}
	devs.Add("r", base+55, 70, 8) // a beat taken in the minute, kept late
	sample(base + 180)            // two minutes with no sample between
	devs.Flush(base + 185)
	var avg, peak float64
	var cores, on int
	if err := db.QueryRow("SELECT cpu_avg, cpu_max, cores, working FROM device_minutes WHERE node = 'm' AND minute = ?", base).
		Scan(&avg, &peak, &cores, &on); err != nil {
		t.Fatal(err)
	}
	full := 200 / float64(runtime.NumCPU())
	if cores != runtime.NumCPU() || on != 0 || peak < full-1 || peak > full+1 || avg < full/2-1 || avg > full/2+1 {
		t.Errorf("avg %v peak %v cores %d on %d, want %v %v %d 0", avg, peak, cores, on, full/2, full, runtime.NumCPU())
	}
	if err := db.QueryRow("SELECT cpu_avg, cores, working FROM device_minutes WHERE node = 'r'").Scan(&avg, &cores, &on); err != nil ||
		avg != 60 || cores != 8 || on != 1 {
		t.Errorf("a device with no node row: avg %v cores %d on %d %v, want both readings' 60, 8 and On", avg, cores, on, err)
	}
	if n := count(); n != 2 {
		t.Errorf("%d rows, want one per device for the first minute and none for the minutes with no sample", n)
	}
	devs.Flush(base + 8*86400)
	if n := count(); n != 0 {
		t.Errorf("%d rows a week on", n)
	}
}
