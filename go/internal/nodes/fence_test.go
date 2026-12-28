package nodes

import (
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// What the blocked call of forwardRig does when its call is cancelled.
const (
	callHonorsCancel  = true
	callIgnoresCancel = false
)

// forwardRig is a registry whose runner link n1 forwards test.block for bob; a block ends when its channel is closed, or when its call
// is cancelled and honors it.
func forwardRig(t *testing.T, honorsCancel bool) (r *Registry, forward func() error, started, hold chan struct{}) {
	t.Helper()
	r = registry(t)
	started, hold = make(chan struct{}, 4), make(chan struct{})
	local := rpc.NewServer(noAuth{}, "abc1234", 7, "local", func(string, ...any) {})
	local.Register("test.block", rpc.Method{Role: "agent", Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		started <- struct{}{}
		var cancelled <-chan struct{}
		if honorsCancel {
			ctx, stop := c.WaitContext()
			defer stop()
			cancelled = ctx.Done()
		}
		select {
		case <-hold:
		case <-cancelled:
		}
		return map[string]any{}, nil
	}})
	net1 := rpc.NewServer(noAuth{}, "abc1234", 7, "local", t.Logf)
	captured := make(chan *rpc.Conn, 1)
	net1.Register("test.capture", rpc.Method{Role: "anonymous", Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		captured <- c.Root()
		return map[string]any{}, nil
	}})
	Register(net1, func() *rpc.Server { return local }, r)
	cl, sv := net.Pipe()
	go func() { net1.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
	link := rpc.NewLink(rpc.NewLineTransport(cl), func(method string, _ map[string]any) (any, error) {
		if method == "runner.home" {
			return map[string]any{"home": r.Home}, nil
		}
		return map[string]any{}, nil
	})
	go func() { _ = link.Run(time.Minute) }()
	t.Cleanup(func() { cl.Close() })
	for _, call := range []string{"hello", "test.capture"} {
		if _, err := link.Call(call, map[string]any{"client": "t/1", "protocol": 1, "key": "founder"}, 5*time.Second); err != nil {
			t.Fatal(call, err)
		}
	}
	r.links["n1"] = <-captured
	forward = func() error {
		_, err := link.Call("node.forward", map[string]any{"agent": "bob", "method": "test.block", "params": map[string]any{}}, 5*time.Second)
		return err
	}
	return r, forward, started, hold
}

// A write a runner forwarded before the move is ended before the move's transaction runs, and one after it is refused.
func TestAFenceEndsTheForwardedCallsOfAnAgentAndRefusesTheNext(t *testing.T) {
	r, forward, started, hold := forwardRig(t, callHonorsCancel)
	defer close(hold)
	first := make(chan error, 1)
	go func() { first <- forward() }()
	select {
	case <-started:
	case err := <-first:
		t.Fatalf("the forward ended before it ran: %v", err)
	}
	release, err := r.Fence("bob")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-first:
		_ = err
	case <-time.After(2 * time.Second):
		t.Fatal("a forwarded call of the agent was not ended by the fence")
	}
	if err := forward(); err == nil {
		t.Fatal("a call was forwarded for a fenced agent")
	}
	release()
	go func() { first <- forward() }()
	<-started // forwarding works again once the fence is released
}

// A call that does not end within the wait is not waited for: the move is refused and nothing stays fenced.
func TestAFenceFailsWhenAForwardedCallDoesNotEnd(t *testing.T) {
	r, forward, started, hold := forwardRig(t, callIgnoresCancel)
	r.FenceWait = 50 * time.Millisecond
	done := make(chan error, 1)
	go func() { done <- forward() }()
	<-started
	if _, err := r.Fence("bob"); err == nil {
		t.Fatal("the fence held over a call that never ended")
	}
	close(hold)
	if err := <-done; err != nil {
		t.Logf("the call that never ended returned: %v", err)
	}
	release, err := r.Fence("bob")
	if err != nil {
		t.Fatalf("an agent stayed fenced after the failed fence: %v", err)
	}
	release()
}
