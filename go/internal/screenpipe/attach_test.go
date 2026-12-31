package screenpipe

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

func TestJoiningWatcherReceivesNoticesInOrderAfterItsReply(t *testing.T) {
	w := newWorld(t)
	joined, reply := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(reply) })
	w.founder.Wrap("screen.attach", func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
		return func(conn *rpc.Conn, params map[string]any) (any, error) {
			result, err := next(conn, params)
			close(joined)
			<-reply
			return result, err
		}
	})

	client, server := net.Pipe()
	t.Cleanup(func() { client.Close() })
	go func() {
		defer server.Close()
		w.founder.Serve(rpc.NewLineTransport(server), 0)
	}()
	lines := make(chan string, 8)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(client)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	send := func(line string) {
		t.Helper()
		if _, err := client.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]any {
		t.Helper()
		select {
		case line := <-lines:
			var message map[string]any
			if err := json.Unmarshal([]byte(line), &message); err != nil {
				t.Fatalf("invalid message %q: %v", line, err)
			}
			return message
		case <-time.After(5 * time.Second):
			t.Fatal("no screen message")
			return nil
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"founder"}}`)
	read()
	agent := dial(t, w.agent, "")
	send(`{"jsonrpc":"2.0","id":2,"method":"screen.attach","params":{` + page + `}}`)
	select {
	case <-joined:
	case <-time.After(5 * time.Second):
		t.Fatal("attach did not reach its reply")
	}
	result(t, agent.call("screen.act", `"source":"browser","kind":"reload"`))
	w.hub.HoldTab("a1", "viewer", 0)
	pageKey := key{"a1", "browser"}
	w.hub.mu.Lock()
	ch := w.hub.chans[pageKey]
	w.hub.mu.Unlock()
	if ch == nil {
		t.Fatal("attach did not join the channel")
	}
	w.hub.ended(pageKey, ch, sourceGone)
	reply <- struct{}{}

	first := read()
	if first["id"] != float64(2) {
		t.Fatalf("first message after hello was %v, want the attach reply", first)
	}
	result(t, first)
	for _, method := range []string{"screen_action", "screen_holder", "screen_ended"} {
		if message := read(); message["method"] != method {
			t.Fatalf("got %v, want %s", message, method)
		}
	}
}

func TestAnActionBurstKeepsTheJoiningWatchersHolderUpdate(t *testing.T) {
	joining := &watcher{}
	joining.queue(watchNotice{method: "screen_holder"})
	for range maxWaiting + 1 {
		joining.queue(watchNotice{method: "screen_action"})
	}
	if len(joining.pending) != maxWaiting || joining.pending[0].method != "screen_holder" {
		t.Fatal("the holder update was lost or the queue exceeded its limit")
	}
}
