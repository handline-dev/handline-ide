package housekeeping

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestOrphanReadReturnsWhenTheDaemonStops(t *testing.T) {
	stop, entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan error, 1)
	defer close(release)
	go func() {
		_, err := orphanRead(stop, func(context.Context) (string, error) {
			close(entered)
			<-release
			return "", nil
		})
		finished <- err
	}()
	<-entered
	close(stop)
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("stop waited for the read")
	}
}
