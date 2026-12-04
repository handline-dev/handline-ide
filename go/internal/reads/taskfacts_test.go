package reads

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// countDriver counts the statements a handle runs (a QueryRow goes through QueryContext too).
type countDriver struct{ inner driver.Driver }

var (
	countOnce  sync.Once
	statements atomic.Int64
)

func (c countDriver) Open(name string) (driver.Conn, error) {
	cn, err := c.inner.Open(name)
	return &countConn{cn}, err
}

type countConn struct{ driver.Conn }

func (c *countConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	statements.Add(1)
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}

// listQueries seeds n tasks with every fact a task row shows and counts the statements tasks.list runs to list them.
func listQueries(t *testing.T, n int) int64 {
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := bobKey(t, e)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'blocker', ?, 'amy', 1)", bob)
	for i := 2; i < n+2; i++ {
		run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at, delivered_at, timeout_s, timeout_at) "+
			"VALUES(?, 't', ?, 'amy', 1, 'amy', 2, 2, 600, 99999999999)", i, bob)
		run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind, edge_ok, ref) VALUES(?, 3, 'p1', ?, 'b', 'queued', 'task', 1, ?)",
			i, bob, fmt.Sprintf("%08x", i))
		run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(?, ?)", i, i)
		run(t, e, "INSERT INTO task_tags(task_id, tag) VALUES(?, 'x')", i)
		run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(?, 0, 'p1', 'look', ?, 4)", i, bob)
		run(t, e, "INSERT INTO task_comments(task_id, author, body, created_at) VALUES(?, ?, 'hi', 5)", i, bob)
		run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, 1, 6)", i)
		run(t, e, "INSERT INTO meta(name, value, updated) VALUES(?, '{\"why\":\"w\",\"since\":6}', 6)", holdName(int64(i)))
		for _, ev := range []string{
			`task_turn_push', '{"task_id":%d,"to":"p1","ask":"look"}`,
			`task_timeout_exceeded', '{"task_id":%d,"over_s":5}`,
			`task_turn_pop', '{"task_id":%d,"agent":"p1","comment":1}`,
		} {
			run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(7, 'p1', '"+fmt.Sprintf(ev, i)+"')")
		}
	}
	countOnce.Do(func() {
		plain, _ := sql.Open("sqlite", "")
		sql.Register("sqlite-count", countDriver{plain.Driver()})
	})
	counted, err := sql.Open("sqlite-count", "file:"+filepath.Join(e.Home, "db.sqlite")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { counted.Close() })
	e.DB = counted
	statements.Store(0)
	out, err := e.tasksList(&rpc.Conn{Caller: rpc.Caller{Role: "owner"}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	items := out.(map[string]any)["items"].([]any)
	if len(items) != n+1 {
		t.Fatalf("listed %d tasks, want %d", len(items), n+1)
	}
	// every fact was read: the seeded rows show
	got := items[0].(map[string]any)
	clock, _ := got["time"].(map[string]any)
	if got["unread"] != int64(1) || got["decided"] == nil || len(got["tags"].([]string)) != 1 || len(got["requests"].([]map[string]any)) != 1 ||
		len(got["turns"].([]any)) != 1 || len(got["blocked_by"].([]int64)) != 1 || got["asker"] != "p1" || clock == nil || clock["told"] != 1 {
		t.Fatalf("a fact is missing: %v", got)
	}
	return statements.Load()
}

func TestTasksListReadsItsRowsFactsInAFixedNumberOfQueries(t *testing.T) {
	few, many := listQueries(t, 2), listQueries(t, 12)
	if few != many {
		t.Fatalf("tasks.list ran %d statements for 3 tasks and %d for 13: its reads grow with its rows", few, many)
	}
}
