package nodes

import (
	"context"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

func TestForwardedFinishIdentifiesTheRunnerWithoutAWorktree(t *testing.T) {
	server := rpc.NewServer(noAuth{}, "abc1234", 7, "local", t.Logf)
	server.Register("test.finish", rpc.Method{Role: "agent", Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		work, ok := c.ForwardWork()
		if !ok || work.Node != "runner" || work.SHA != "" || work.Branch != "" {
			t.Errorf("forwarded work = %+v, present = %v", work, ok)
		}
		return nil, nil
	}})
	ctx := finishWorkContext(context.Background(), "runner", map[string]any{})
	if _, err := server.DispatchContext(ctx, server.AgentCaller("bob"), "hl", "", "test.finish", map[string]any{}); err != nil {
		t.Fatal(err)
	}
}
