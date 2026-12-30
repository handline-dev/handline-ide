package nodes

import (
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

type noAuth struct{}

func (noAuth) AgentOf(int) string           { return "" }
func (noAuth) SessionsReadable() error      { return nil }
func (noAuth) FounderKeyOK(key string) bool { return key == "founder" }

// A runner whose terminal opens while its task moves: nothing it opens is kept, and it is closed.
func TestATerminalOpenedWhileItsTaskMovesIsClosedAndLeavesNoRow(t *testing.T) {
	r := registry(t)
	srv := rpc.NewServer(noAuth{}, "abc1234", 7, "local", func(string, ...any) {})
	captured := make(chan *rpc.Conn, 1)
	srv.Register("test.capture", rpc.Method{Role: "anonymous", Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		captured <- c.Root()
		return map[string]any{}, nil
	}})
	cl, sv := net.Pipe()
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
	opened, release := make(chan struct{}), make(chan struct{})
	sessionID := make(chan string, 1)
	var mu sync.Mutex
	var stopped []string
	link := rpc.NewLink(rpc.NewLineTransport(cl), func(method string, params map[string]any) (any, error) {
		switch method {
		case "runner.terminal.open":
			id, _ := params["session"].(string)
			sessionID <- id
			close(opened)
			<-release
			return map[string]any{"handle": "%9"}, nil
		case "runner.stop":
			mu.Lock()
			stopped = append(stopped, params["handle"].(string))
			mu.Unlock()
		}
		return map[string]any{}, nil
	})
	go func() { _ = link.Run(time.Minute) }()
	t.Cleanup(func() { cl.Close() })
	if _, err := link.Call("hello", map[string]any{"client": "t/1", "protocol": 1}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := link.Call("test.capture", map[string]any{}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	r.links["n1"] = <-captured
	r.Hear("n1", runner.Beat{Version: "v1"}, time.Now())
	run, err := r.Runner("n1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.DB.Exec("DELETE FROM node_sessions WHERE agent = 'bob'"); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := run.Open("bob", t.TempDir(), "claude"); result <- err }()
	select {
	case <-opened:
	case err := <-result:
		t.Fatalf("Open ended before its terminal opened: %v", err)
	}
	id := <-sessionID
	if id == "" {
		t.Fatal("opening omitted its session id")
	}
	task, claim, found, err := nodesessions.Claim(r.DB, id, "n1", "bob")
	if err != nil || !found || task != 1 || claim != 0 {
		t.Fatalf("before open answer: %d %d %v %v", task, claim, found, err)
	}
	if err := r.onNode("bob", "n1"); err != nil {
		t.Fatalf("a terminal being opened for the task it holds: %v", err)
	}
	// the move commits: the task is kept on n2 under its next claim
	if _, err := r.DB.Exec("UPDATE tasks SET device = 'n2', claim = 1 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if err := r.onNode("bob", "n1"); err == nil {
		t.Fatal("the old machine's terminal still writes through the opening exemption after the move")
	}
	close(release)
	if err := <-result; err == nil {
		t.Fatal("Open kept a session for a task that moved")
	}
	var rows int
	if err := r.DB.QueryRow("SELECT count(*) FROM node_sessions WHERE agent = 'bob'").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("a session row was left for the old machine: %d %v", rows, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(stopped) != 1 || stopped[0] != "%9" {
		t.Fatalf("the late terminal was not stopped: %v", stopped)
	}
}

func TestOpenClaimFollowsCurrentTaskAtAnswer(t *testing.T) {
	for _, answered := range []bool{false, true} {
		for _, changed := range []bool{false, true} {
			t.Run(fmt.Sprintf("answered=%t changed=%t", answered, changed), func(t *testing.T) {
				r := registry(t)
				if err := nodesessions.SetClaim(r.DB, "opening", "n1", "bob", 1, 0); err != nil {
					t.Fatal(err)
				}
				if changed {
					if _, err := r.DB.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'other', 'bob', 'p1', 1)"); err != nil {
						t.Fatal(err)
					}
					const set = true
					if err := db.SetCurrentTask(r.DB, "bob", 2, set); err != nil {
						t.Fatal(err)
					}
				}
				if answered {
					kept, err := r.keepSession("bob", "n1", "%1", "opening", openClaim{task: 1})
					if err != nil || !kept {
						t.Fatalf("keep session: %v %v", kept, err)
					}
					var got string
					if err := r.DB.QueryRow("SELECT session FROM node_sessions WHERE agent = 'bob'").Scan(&got); err != nil || got != "opening" {
						t.Fatalf("session = %q: %v", got, err)
					}
				} else if err := nodesessions.OpenEnded(r.DB, "bob", "opening", 1); err != nil {
					t.Fatal(err)
				}
				_, _, found, err := nodesessions.Claim(r.DB, "opening", "n1", "bob")
				if err != nil || found == changed {
					t.Fatalf("claim found = %t: %v", found, err)
				}
			})
		}
	}
}
