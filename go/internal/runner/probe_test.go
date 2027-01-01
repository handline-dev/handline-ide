package runner

import (
	"context"
	"testing"
	"time"
)

func TestProbeStopsWaitingAndCancelsTheRead(t *testing.T) {
	stop, started, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	ctxs := make(chan context.Context, 1)
	result := make(chan bool, 1)
	go func() {
		result <- probeValue(stop, func(ctx context.Context) bool {
			ctxs <- ctx
			close(started)
			<-release
			return true
		})
	}()
	<-started
	ctx := <-ctxs
	close(stop)
	select {
	case got := <-result:
		if got {
			t.Fatal("a stopped probe returned its late result")
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("stop waited for a stuck probe")
	}
	if ctx.Err() == nil {
		t.Fatal("stop did not cancel the read")
	}
	close(release)
}
