package procload

import (
	"database/sql"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/scheduler/sysres"
	_ "modernc.org/sqlite"
)

func TestStopDoesNotWaitForAProcessOrListenerRead(t *testing.T) {
	for _, stuck := range []string{"table", "listeners"} {
		t.Run(stuck, func(t *testing.T) {
			started, release, returned, readDone := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
			var measured atomic.Int32
			var logs atomic.Int32
			db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "load.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`CREATE TABLE load_minutes (minute INTEGER, agent TEXT, cpu_avg REAL, cpu_max REAL, rss_avg INTEGER, rss_max INTEGER, procs_max INTEGER)`); err != nil {
				t.Fatal(err)
			}
			tracker := &Tracker{
				DB:  db,
				Log: func(string) { logs.Add(1) },
				Table: func() ([]Raw, error) {
					if stuck == "table" {
						close(started)
						<-release
						close(readDone)
					}
					return []Raw{{PID: 1, Start: 1}}, nil
				},
				Listen: func() ([]Listener, error) {
					if stuck == "listeners" {
						close(started)
						<-release
						close(readDone)
					}
					return nil, nil
				},
				Machine:  func() (sysres.Machine, error) { return sysres.Machine{}, nil },
				Measured: func(int64, float64, int) { measured.Add(1) },
			}
			stop := make(chan struct{})
			go func() { tracker.Run(stop); close(returned) }()
			<-started
			close(stop)
			select {
			case <-returned:
			case <-time.After(time.Second):
				close(release)
				t.Fatal("shutdown waited for the read")
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM load_minutes").Scan(&count); err != nil || count != 0 {
				t.Fatal("sample wrote before the stopped read returned:", count, err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			close(release)
			<-readDone
			time.Sleep(30 * time.Millisecond)
			if measured.Load() != 0 || tracker.at != 0 || logs.Load() != 0 {
				t.Fatal("a late read published a sample")
			}
		})
	}
}

func TestTimedOutProcessReadDoesNotStopTheNextSample(t *testing.T) {
	started, release, next := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	tracker := &Tracker{ReadTimeout: 40 * time.Millisecond, Interval: 10 * time.Millisecond,
		Table: func() ([]Raw, error) {
			if calls.Add(1) == 1 {
				close(started)
				<-release
			} else {
				select {
				case <-next:
				default:
					close(next)
				}
			}
			return nil, nil
		},
		Listen:  func() ([]Listener, error) { return nil, nil },
		Machine: func() (sysres.Machine, error) { return sysres.Machine{}, nil },
	}
	stop, returned := make(chan struct{}), make(chan struct{})
	go func() { tracker.Run(stop); close(returned) }()
	<-started
	select {
	case <-next:
	case <-time.After(time.Second):
		close(stop)
		close(release)
		t.Fatal("sampling did not continue after the timeout")
	}
	close(stop)
	<-returned
	close(release)
}

func TestStopCancelsTheProcessTableCommand(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "started")
	script := "#!/bin/sh\nprintf started > '" + marker + "'\nexec /bin/sleep 30\n"
	if err := os.WriteFile(filepath.Join(dir, "ps"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	stop, returned := make(chan struct{}), make(chan struct{})
	tracker := &Tracker{}
	go func() { tracker.Run(stop); close(returned) }()
	until := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(until) {
			close(stop)
			<-returned
			t.Fatal("the stand-in process table command did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(stop)
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("stop waited for the process table command")
	}
}
