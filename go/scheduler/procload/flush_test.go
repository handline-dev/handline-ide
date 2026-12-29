package procload

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/handline/handline/go/kit/sqltext"
)

// A write transaction may ask the tracker something, so a sample that waits for the database must not keep the tracker locked.
func TestASampleWaitingForTheDatabaseDoesNotKeepTheTrackerLocked(t *testing.T) {
	db, err := sql.Open("sqlite", sqltext.FileDSN(filepath.Join(t.TempDir(), "db.sqlite"),
		"_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_txlock=immediate"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE load_minutes (minute INTEGER NOT NULL, agent TEXT NOT NULL, cpu_avg REAL NOT NULL, cpu_max REAL NOT NULL, rss_avg INTEGER NOT NULL, rss_max INTEGER NOT NULL, procs_max INTEGER NOT NULL, PRIMARY KEY (minute, agent))`); err != nil {
		t.Fatal(err)
	}
	rows := []Raw{{PID: 7, PPID: 1, Start: 1000}}
	tr := tracker(&rows, map[int]string{7: "a"}, nil)
	tr.DB, tr.Log = db, func(s string) { t.Log(s) }
	measuring := make(chan struct{})
	tr.Measured = func(int64, float64, int) { close(measuring) } // called under the tracker's lock, from the second sample on
	base := int64(1_700_000_040)                                 // a minute boundary
	if err := tr.Sample(base); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	done := make(chan error, 1)
	go func() { done <- tr.Sample(base + 3600) }() // the minute ended and the hourly delete is due
	<-measuring
	tr.ServersOf("a")
	select {
	case err := <-done:
		t.Fatalf("the sample ended while the write transaction was held, so its minute was not waited for: %v", err)
	default:
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got, err := tr.Series(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(got["a"]) != 1 || got["a"][0].Minute != base {
		t.Fatalf("the minute was not written: %+v", got)
	}
}
