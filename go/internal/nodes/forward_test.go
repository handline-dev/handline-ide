package nodes

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

func TestForwardedCancellationDistinguishesAHangupFromALostAskLink(t *testing.T) {
	for _, test := range []struct {
		name     string
		hasAsk   bool
		loseLink bool
		cause    error
	}{
		{"hook exits", true, false, context.Canceled},
		{"ask link drops", true, true, agent.ErrAskHeld},
		{"other link drops", false, true, context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller, hangUp := context.WithCancel(context.Background())
			defer hangUp()
			link := make(chan struct{})
			ctx, stop := untilLinkEnds(caller, link, test.hasAsk)
			defer stop()
			if test.loseLink {
				close(link)
			} else {
				hangUp()
			}
			select {
			case <-ctx.Done():
				if !errors.Is(context.Cause(ctx), test.cause) {
					t.Fatalf("cause: %v, want %v", context.Cause(ctx), test.cause)
				}
			case <-time.After(time.Second):
				t.Fatal("the dispatch was left waiting")
			}
		})
	}
}
