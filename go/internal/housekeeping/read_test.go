package housekeeping

import (
	"testing"
	"time"
)

func TestOrphanSweepStopsWhileTheProcessListIsStuck(t *testing.T) {
	stop, entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan error, 1)
	orphans := &Orphans{Done: stop, List: func() ([]Proc, error) {
		close(entered)
		<-release
		return []Proc{{PID: 123, PPID: 1, Age: time.Hour, Command: "node"}}, nil
	}, Running: func() ([]Running, error) {
		t.Error("a late process read continued the sweep")
		return nil, nil
	}}
	go func() { finished <- orphans.Check(nil, time.Now().Unix()) }()
	<-entered
	close(stop)
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("stop waited for the process read")
	}
	close(release)
}
