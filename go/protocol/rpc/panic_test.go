package rpc

import (
	"database/sql"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

// A handler that panics fails its own call: the caller is told `internal`, the panic is logged with its method, and the connection
// goes on serving. A read runs on its own goroutine, where an unrecovered panic would end the whole process.
func TestAPanickingHandlerFailsOnlyItsCall(t *testing.T) {
	db, ran := storetest.Open(t), new(int)
	srv := writeServer(t, db, ran, nil)
	var mu sync.Mutex
	var logged []string
	srv.Log = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		if len(args) > 0 {
			if name, ok := args[0].(string); ok && strings.Contains(format, "panicked") {
				logged = append(logged, name)
			}
		}
	}
	boom := func(*Conn, map[string]any) (any, error) {
		var none []int
		return none[len(none)], nil
	}
	srv.Register("test.boom_read", Method{Role: "anonymous", Read: true, Handler: boom})
	srv.Register("test.boom", Method{Role: "anonymous", Handler: boom})
	srv.Register("test.boom_write", Method{Role: "member", Write: true, Handler: func(c *Conn, _ map[string]any) (any, error) {
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if _, err := tx.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'a', 'half', '')"); err != nil {
				return nil, err
			}
			panic("half way")
		})
	}})
	c := connect(t, srv, `{"client":"t","protocol":1,"key":"k"}`)
	for _, line := range []string{
		`{"jsonrpc":"2.0","id":2,"method":"test.boom_read","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"test.boom","params":{}}`,
		`{"jsonrpc":"2.0","id":4,"method":"test.boom_write","params":{"request_id":"r1"}}`,
	} {
		if rpc, code := errOf(t, c.raw(t, line)); rpc != Internal || code != "internal" {
			t.Fatalf("%s: %d %s", line, rpc, code)
		}
	}
	mu.Lock()
	if got := strings.Join(logged, " "); got != "test.boom_read test.boom test.boom_write" {
		t.Fatalf("logged %q", got)
	}
	mu.Unlock()
	var half int
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'half'").Scan(&half); err != nil || half != 0 {
		t.Fatalf("the panicking write left %d rows, %v", half, err)
	}
	if m := c.raw(t, `{"jsonrpc":"2.0","id":5,"method":"test.effect","params":{"request_id":"r2"}}`); m["error"] != nil || *ran != 1 {
		t.Fatalf("the next write: %v, ran %d", m, *ran)
	}
}
