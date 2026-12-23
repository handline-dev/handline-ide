package rpc

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

func TestALinkCallWaitsForItsCallerAndCancelsOnlyThatRequest(t *testing.T) {
	client, server := net.Pipe()
	srv := NewServer(fakeAuth{key: "k"}, "", 0, "local", t.Logf)
	opened := make(chan *Conn, 2)
	reply := make(chan struct{})
	srv.Register("test.wait", Method{Role: "owner", Waits: true, Cancelable: true, Handler: func(c *Conn, _ map[string]any) (any, error) {
		opened <- c
		var canceled <-chan struct{}
		if ctx := c.CallContext(); ctx != nil {
			canceled = ctx.Done()
		}
		select {
		case <-canceled:
		case <-reply:
		case <-c.Done():
		}
		return map[string]any{"answered": true}, nil
	}})
	srv.Wrap("hello", func(next func(*Conn, map[string]any) (any, error)) func(*Conn, map[string]any) (any, error) {
		return func(c *Conn, p map[string]any) (any, error) {
			res, err := next(c, p)
			c.OnNotice(func(method string, params map[string]any) {
				if method == CancelCallNotice {
					id, _ := params["id"].(string)
					c.CancelCall(id)
				}
			})
			return res, err
		}
	})
	served := make(chan struct{})
	go func() {
		defer close(served)
		defer server.Close()
		srv.Serve(NewLineTransport(server), 0)
	}()
	link := NewLink(NewLineTransport(client), nil)
	go func() { _ = link.Run(time.Minute) }()
	defer func() { link.Close(); <-served }()
	if _, err := link.Call("hello", map[string]any{"client": "test", "protocol": Protocol, "key": "k"}, time.Second); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	start := func(caller <-chan struct{}, settle time.Duration) (*Conn, <-chan replyResult) {
		t.Helper()
		result := make(chan replyResult, 1)
		go func() {
			got, err := link.CallUntil("test.wait", nil, caller, settle)
			result <- replyResult{got, err}
		}()
		select {
		case conn := <-opened:
			return conn, result
		case <-ctx.Done():
			t.Fatal("call did not reach the server")
			return nil, nil
		}
	}
	cancelCaller := make(chan struct{})
	first, canceled := start(cancelCaller, 0)
	second, answered := start(ctx.Done(), 0)
	close(cancelCaller)
	select {
	case <-first.CallContext().Done():
	case <-ctx.Done():
		t.Fatal("the server did not receive cancellation")
	}
	if result := <-canceled; !errors.Is(result.err, context.Canceled) {
		t.Fatalf("canceled caller got %+v", result)
	}
	if err := second.CallContext().Err(); err != nil {
		t.Fatalf("another request was canceled: %v", err)
	}
	select {
	case result := <-answered:
		t.Fatalf("call returned before the answer: %+v", result)
	default:
	}
	departed := make(chan struct{})
	_, settled := start(departed, time.Second)
	close(departed)
	if result := <-settled; result.err != nil || result.got["answered"] != true {
		t.Fatalf("reply collected after cancellation: %+v", result)
	}
	close(reply)
	if result := <-answered; result.err != nil || result.got["answered"] != true {
		t.Fatalf("waiting caller got %+v", result)
	}
	if _, err := link.Call("test.wait", nil, time.Second); err != nil {
		t.Fatal(err)
	}
	if legacy := <-opened; legacy.CallContext() != nil {
		t.Fatal("a legacy call opted into cancellation")
	}
}

type replyResult struct {
	got map[string]any
	err error
}

// The server calls the client over the client's own connection: two calls in flight are each answered by id, the client's own call
// is served meanwhile, an error comes back typed, and a call after the hang-up fails at once.
func TestTheServerCallsTheClientOnItsOwnConnection(t *testing.T) {
	cl, sv := net.Pipe()
	srv := NewServer(fakeAuth{key: "k"}, "abc1234", 7, "local", func(string, ...any) {})
	conns := make(chan *Conn, 1)
	srv.Register("t.join", Method{Role: "owner", Handler: func(c *Conn, _ map[string]any) (any, error) {
		conns <- c
		return map[string]any{"joined": true}, nil
	}})
	done := make(chan struct{})
	go func() { srv.Serve(NewLineTransport(sv), 0); sv.Close(); close(done) }()
	release := make(chan struct{})
	l := NewLink(NewLineTransport(cl), func(method string, p map[string]any) (any, error) {
		if method == "t.slow" {
			<-release
		}
		if method == "t.fail" {
			return nil, Refused("no", "test", "")
		}
		return map[string]any{"echo": p["n"]}, nil
	})
	go l.Run(time.Minute)
	if _, err := l.Call("hello", map[string]any{"client": "t", "protocol": 1, "key": "k"}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if r, err := l.Call("t.join", nil, 5*time.Second); err != nil || r["joined"] != true {
		t.Fatal(r, err)
	}
	c := <-conns
	var wg sync.WaitGroup
	var slow map[string]any
	wg.Add(1)
	go func() { defer wg.Done(); slow, _ = c.Call("t.slow", map[string]any{"n": "a"}, 5*time.Second) }()
	fast, err := c.Call("t.echo", map[string]any{"n": "b"}, 5*time.Second)
	close(release)
	wg.Wait()
	if err != nil || fast["echo"] != "b" || slow["echo"] != "a" {
		t.Fatalf("fast %v %v, slow %v", fast, err, slow)
	}
	if _, err := c.Call("t.fail", nil, 5*time.Second); err == nil || err.(*Error).Data["gate"] != "test" {
		t.Fatalf("the client's refusal: %v", err)
	}
	cl.Close()
	<-done
	if _, err := c.Call("t.echo", nil, time.Second); err != ErrHungUp {
		t.Fatalf("after the hang-up: %v", err)
	}
}

// A handler that runs in order on the connection and calls the client on that same connection gets the client's answer: the loop that
// reads the connection is not the one running the handler.
func TestAnInlineHandlerCallingItsOwnClientIsAnswered(t *testing.T) {
	cl, sv := net.Pipe()
	srv := NewServer(fakeAuth{key: "k"}, "abc1234", 7, "local", func(string, ...any) {})
	srv.Register("t.inline", Method{Role: "owner", Handler: func(c *Conn, _ map[string]any) (any, error) {
		got, err := c.Call("t.echo", map[string]any{"n": "x"}, 10*time.Second)
		if err != nil {
			return nil, err
		}
		return got, nil
	}})
	srv.Register("t.after", Method{Role: "owner", Handler: func(*Conn, map[string]any) (any, error) { return map[string]any{"after": true}, nil }})
	done := make(chan struct{})
	go func() { srv.Serve(NewLineTransport(sv), 0); sv.Close(); close(done) }()
	l := NewLink(NewLineTransport(cl), func(_ string, p map[string]any) (any, error) { return map[string]any{"echo": p["n"]}, nil })
	go func() { _ = l.Run(time.Minute) }()
	if _, err := l.Call("hello", map[string]any{"client": "t", "protocol": 1, "key": "k"}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	r, err := l.Call("t.inline", nil, 20*time.Second)
	if err != nil || r["echo"] != "x" || time.Since(began) > 3*time.Second {
		t.Fatalf("%v %v after %s", r, err, time.Since(began))
	}
	if r, err := l.Call("t.after", nil, 5*time.Second); err != nil || r["after"] != true {
		t.Fatalf("the next call: %v %v", r, err)
	}
	cl.Close()
	<-done
}
