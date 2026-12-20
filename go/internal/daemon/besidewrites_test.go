package daemon

import (
	"bufio"
	"fmt"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/protocol/rpc"
)

type noControls struct{ sessionrpc.Controls }

// A window has one connection, so a write that may start, wake or close a session must not hold what the window asks next. Each of these
// holds its call here, and a read sent behind it is answered first.
func TestAReadSentBehindAWriteThatMayWakeASessionIsAnsweredFirst(t *testing.T) {
	move := func(sessionrpc.Call, string, string) (bool, string, error) { return true, "", nil }
	session := &sessionrpc.Env{Controls: noControls{}, SwitchNow: move,
		Move: func(sessionrpc.Call, string, string, string) (bool, string, error) { return true, "", nil },
		MoveNow: func(sessionrpc.Call, string, string, string, func() error) (bool, string, error) {
			return true, "", nil
		},
		CancelMove: func(sessionrpc.Call, string) (bool, string, error) { return true, "", nil }}
	dir := t.TempDir()
	d, err := Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), Auth: fakeAuth{key: "k"},
		Session: func() *sessionrpc.Env { return session }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	for _, name := range []string{"task.new", "task.edit", "task.queue", "task.draft", "task.handoff", "task.turn.pop", "task.ok", "task.redo",
		"task.reopen", "task.done", "task.release", "task.wait", "task.merge", "task.discard", "task.withdraw", "task.comment.add",
		"task.comment.edit", "task.comment.delete", "session.start", "session.stop", "session.restart", "session.compact",
		"agent.move", "agent.move_now", "agent.move_cancel", "agent.switch_now", "chat.cancel", "access.grant", "lease.release",
		"proposal.withdraw"} {
		t.Run(name, func(t *testing.T) {
			s := d.newServer("local")
			release := make(chan struct{})
			served := false
			s.Wrap(name, func(func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
				served = true
				return func(*rpc.Conn, map[string]any) (any, error) {
					<-release
					return map[string]any{}, nil
				}
			})
			if !served {
				t.Fatal("not served")
			}
			cl, sv := net.Pipe()
			done := make(chan struct{})
			go func() { s.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
			c := &client{cl, bufio.NewReader(cl)}
			defer func() { cl.Close(); <-done }()
			c.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t/1","protocol":1,"key":"k"}}`)
			if _, err := fmt.Fprintf(cl, `{"jsonrpc":"2.0","id":2,"method":%q,"params":{"request_id":%q}}`+"\n", name, name); err != nil {
				t.Fatal(err)
			}
			timer := time.AfterFunc(5*time.Second, func() { close(release) }) // lets a write that holds its connection go, so the test ends
			first := c.raw(t, `{"jsonrpc":"2.0","id":3,"method":"workspaces.list","params":{}}`)
			if timer.Stop() {
				close(release)
			}
			second := c.read(t)
			if first["id"] != 3.0 || first["result"] == nil {
				t.Fatalf("the read waited for the write: %v", first)
			}
			if second["id"] != 2.0 || second["result"] == nil {
				t.Fatalf("the write was not answered: %v", second)
			}
		})
	}
}
