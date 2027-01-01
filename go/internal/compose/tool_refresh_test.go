package compose

import (
	"testing"
	"time"
)

func TestToolViewRefreshDoesNotBlockTheHeartbeat(t *testing.T) {
	p, _, _ := termTickRig(t)
	p.Tick(cfgOf(p), TickConfig{Terminals: true})
	entered, release := make(chan struct{}, 1), make(chan struct{})
	view := p.view.Load()
	view.ToolUpdate = func(string) any {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		return nil
	}
	returned := make(chan struct{})
	go func() { p.RefreshToolViews(); close(returned) }()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("view refresh blocked its caller")
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("view refresh did not start")
	}
	close(release)
	p.seats.Wait()
}
