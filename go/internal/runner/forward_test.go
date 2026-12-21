package runner

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

func forwardTestLink(t *testing.T, handler func(*rpc.Conn, map[string]any) (any, error)) *rpc.Link {
	t.Helper()
	client, server := net.Pipe()
	srv := rpc.NewServer(fakeAuth{}, "", 0, "local", t.Logf)
	srv.Fallback = func(c *rpc.Conn, _ string, params map[string]any) (any, error) { return handler(c, params) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer server.Close()
		srv.Serve(rpc.NewLineTransport(server), 0)
	}()
	link := rpc.NewLink(rpc.NewLineTransport(client), nil)
	go func() { _ = link.Run(time.Minute) }()
	t.Cleanup(func() { link.Close(); <-done })
	if _, err := link.Call("hello", map[string]any{"client": "test", "protocol": rpc.Protocol}, time.Second); err != nil {
		t.Fatal(err)
	}
	return link
}

func TestForwardedCallsRetryOnlyWithAnAskKey(t *testing.T) {
	const cancelable = true
	for _, test := range []struct {
		name, method, key string
		retry, hangUp     bool
	}{
		{name: "without key", method: "permission.ask"},
		{name: "stray key", method: "lease.take", key: "question-key"},
		{name: "with key", method: "permission.ask", key: "question-key", retry: true},
		{name: "caller leaves while offline", method: "permission.ask", key: "question-key", hangUp: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			started := make(chan struct{})
			first := forwardTestLink(t, func(c *rpc.Conn, _ map[string]any) (any, error) {
				close(started)
				<-c.Done()
				return nil, nil
			})
			replayed := make(chan map[string]any, 1)
			second := forwardTestLink(t, func(_ *rpc.Conn, params map[string]any) (any, error) {
				replayed <- params
				return map[string]any{"behavior": "allow"}, nil
			})
			r := &Runner{link: first, forwardCancel: true, stop: make(chan struct{})}
			local := rpc.NewServer(fakeAuth{}, "", 0, "local", t.Logf)
			local.Fallback = func(c *rpc.Conn, method string, params map[string]any) (any, error) {
				return r.forwardOn(first, cancelable, c, method, params, 0)
			}
			ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			caller, hangUp := context.WithCancel(ctx)
			defer hangUp()
			result := make(chan error, 1)
			go func() {
				_, err := local.DispatchContext(caller, local.AgentCaller("test-agent"), "hl", "", test.method, map[string]any{"ask": test.key, "tool": "Bash"})
				result <- err
			}()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("the first call did not reach the link")
			}
			first.Close()
			if test.retry || test.hangUp {
				for {
					r.mu.Lock()
					waiting := r.linkReady != nil
					r.mu.Unlock()
					if waiting {
						break
					}
					if ctx.Err() != nil {
						t.Fatal("the call did not wait for a replacement link")
					}
					time.Sleep(time.Millisecond)
				}
			}
			if test.hangUp {
				hangUp()
			}
			r.mu.Lock()
			r.link = second
			r.wakeForwarders()
			r.mu.Unlock()
			var err error
			select {
			case err = <-result:
			case <-ctx.Done():
				t.Fatal("the forwarded call did not return")
			}
			if !test.retry {
				if !errors.Is(err, rpc.ErrHungUp) || len(replayed) != 0 {
					t.Fatalf("unkeyed call was retried or returned the wrong error: %v", err)
				}
				return
			}
			if err != nil || len(replayed) != 1 {
				t.Fatalf("the keyed ask was not replayed: %v", err)
			}
			request := <-replayed
			params, _ := request["params"].(map[string]any)
			if request["method"] != test.method || params["ask"] != test.key || params["tool"] != "Bash" {
				t.Fatalf("replayed request: %v", request)
			}
		})
	}
}
