package watcher

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// recorder keeps every statement the capture driver's connections were given.
var recorder struct {
	sync.Mutex
	on      bool
	queries []recorded
}

type recorded struct {
	sql  string
	args []any
}

func record(q string, args []driver.NamedValue) {
	recorder.Lock()
	defer recorder.Unlock()
	if !recorder.on {
		return
	}
	r := recorded{sql: q}
	for _, a := range args {
		if a.Name != "" {
			r.args = append(r.args, sql.Named(a.Name, a.Value))
		} else {
			r.args = append(r.args, a.Value)
		}
	}
	recorder.queries = append(recorder.queries, r)
}

type capDriver struct{ inner driver.Driver }

func (c capDriver) Open(name string) (driver.Conn, error) {
	cn, err := c.inner.Open(name)
	if err != nil {
		return nil, err
	}
	// This connection does not come from the store package, so it attaches no person store: the transcript reads as empty.
	for _, view := range []string{
		"CREATE TEMP VIEW transcript_events AS SELECT 0 AS rowid, '' AS agent, 0 AS seq, 0 AS at, '' AS kind, NULL AS item, '' AS body WHERE 0",
		"CREATE TEMP VIEW prompt_blocks AS SELECT 0 AS id, '' AS agent, '' AS kind, '' AS fingerprint, '' AS title, '' AS panel, '' AS detail, 1 AS answerable, 0 AS first_seen, 0 AS last_seen, NULL AS gone_at, NULL AS answered_at, NULL AS answer_ok, NULL AS answer_label, NULL AS answer_note, NULL AS answer_by WHERE 0",
		"CREATE TEMP VIEW requests AS SELECT * FROM main.board_requests",
		"CREATE TEMP VIEW session_starts AS SELECT 0 AS id, '' AS agent, 0 AS ts, NULL AS session_id, '' AS cause, 0 AS resumed, '' AS text, '' AS prompt, '' AS actor, '' AS changed, '' AS changed_lines, '' AS launch WHERE 0",
	} {
		if _, err := cn.(driver.ExecerContext).ExecContext(context.Background(), view, nil); err != nil {
			cn.Close()
			return nil, err
		}
	}
	return &capConn{cn}, nil
}

type capConn struct{ driver.Conn }

func (c *capConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	qc, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	record(q, args)
	return qc.QueryContext(ctx, q, args)
}

func (c *capConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	if pc, ok := c.Conn.(driver.ConnPrepareContext); ok {
		return pc.PrepareContext(ctx, q)
	}
	return c.Conn.Prepare(q)
}

func (c *capConn) BeginTx(ctx context.Context, o driver.TxOptions) (driver.Tx, error) {
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, o)
}

var registerCapture sync.Once

// captured opens the database at path through a driver that records the statements it is given.
func captured(t *testing.T, path string) *sql.DB {
	t.Helper()
	registerCapture.Do(func() {
		plain, _ := sql.Open("sqlite", "")
		sql.Register("sqlite-capture", capDriver{plain.Driver()})
	})
	d, err := sql.Open("sqlite-capture", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// tablesOf is the tables (and the tables of the indexes) the statement opens, by its plan: EXPLAIN lists a root page for each b-tree it reads or writes.
func tablesOf(t *testing.T, d *sql.DB, r recorded) []string {
	t.Helper()
	// The text is what the daemon itself ran, recorded by the driver, so it is run-time text by nature.
	rows, err := d.Query("EXPLAIN "+r.sql, r.args...) //nolint:gocritic
	if err != nil {
		t.Fatalf("%v: %s", err, r.sql)
	}
	var roots []int
	for rows.Next() {
		var addr, p1, p2, p3 int
		var op string
		var p4, p5, comment sql.NullString
		if err := rows.Scan(&addr, &op, &p1, &p2, &p3, &p4, &p5, &comment); err != nil {
			t.Fatal(err)
		}
		switch op {
		case "OpenRead", "OpenWrite", "ReopenIdx":
			roots = append(roots, p2)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	seen := map[string]bool{}
	for _, root := range roots {
		var table string
		if err := d.QueryRow("SELECT tbl_name FROM sqlite_master WHERE rootpage = ?", root).Scan(&table); err == nil {
			seen[table] = true
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// detectorsOver builds each detector over its own database, seeded, through the capture driver.
func detectorsOver(t *testing.T) []struct {
	det Detector
	db  *sql.DB
} {
	t.Helper()
	var out []struct {
		det Detector
		db  *sql.DB
	}
	for _, mk := range []func(*reads.Env) Detector{
		func(e *reads.Env) Detector { return &Tasks{Reads: e} }, func(e *reads.Env) Detector { return &Agents{Reads: e} },
		func(e *reads.Env) Detector { return &AgentDetails{Reads: e} },
		func(e *reads.Env) Detector { return &Notifications{Reads: e} }, func(e *reads.Env) Detector { return &Inbox{Reads: e} },
		func(e *reads.Env) Detector { return &ForYou{Reads: e} }, func(*reads.Env) Detector { return &Prefs{} },
		func(e *reads.Env) Detector { return &Proposals{Reads: e} }, func(*reads.Env) Detector { return &Office{} },
		func(e *reads.Env) Detector { return &ChatLines{Reads: e} },
		func(e *reads.Env) Detector { return &Replies{Reads: e, Put: func(push.Note) {}} },
		func(*reads.Env) Detector { return &Chat{} }, // last: TestAMoveOfOneTable takes it from the end
	} {
		path := filepath.Join(t.TempDir(), "db.sqlite")
		seed, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		seedWatched(t, seed)
		seed.Close()
		d := captured(t, path)
		det := mk(&reads.Env{DB: d, Home: filepath.Dir(path)}) // the home its database is in, as the roster reads it
		out = append(out, struct {
			det Detector
			db  *sql.DB
		}{det, d})
	}
	return out
}

// touch is what a detector's statements were over a first look, a change in every table it could read, and a second look.
type touch struct {
	tables  []string
	queries []recorded
}

func touchedBy(t *testing.T, det Detector, d *sql.DB) touch {
	t.Helper()
	emit := func(stream.Entry) (*stream.Event, error) { return nil, nil }
	all := map[string]bool{}
	var out touch
	for i := 0; i < 3; i++ {
		if i == 1 {
			mutateWatched(t, d)
		}
		recorder.Lock()
		recorder.on, recorder.queries = true, nil
		recorder.Unlock()
		if err := det.Scan(d, emit); err != nil {
			t.Fatalf("%s: %v", det.Name(), err)
		}
		recorder.Lock()
		recorder.on = false
		qs := recorder.queries
		recorder.Unlock()
		out.queries = append(out.queries, qs...)
		for _, q := range qs {
			for _, tb := range tablesOf(t, d, q) {
				if tb == "board_requests" {
					tb = "requests"
				}
				if tb != "table_changes" && tb != "sqlite_sequence" { // the triggers' own count
					all[tb] = true
				}
			}
		}
	}
	for n := range all {
		out.tables = append(out.tables, n)
	}
	sort.Strings(out.tables)
	return out
}

// A detector that reads a table it does not name would not run when that table changes, and a change would go unsaid.
func TestEachDetectorTouchesOnlyTheTablesItNames(t *testing.T) {
	for _, x := range detectorsOver(t) {
		named, ok := x.det.(Tabled)
		if !ok {
			t.Fatalf("%s is not Tabled", x.det.Name())
		}
		for _, tb := range countedTables(t, x.db, touchedBy(t, x.det, x.db).queries) {
			if !slices.Contains(named.Tables(), tb) {
				t.Errorf("%s reads %s and does not name it (names %v)", x.det.Name(), tb, named.Tables())
			}
		}
	}
}

// noisyEvents are the kinds of event the migration leaves uncounted: no detector reads them.
var noisyEvents = []string{"verb_chain", "rpc_write", "UserPromptSubmit", "Stop", "SubagentStop", "notified", "SessionStart", "SessionEnd"}

func TestNoDetectorReadsAnEventKindTheMigrationLeavesUncounted(t *testing.T) {
	migration, err := os.ReadFile("../../kit/store/migrations/0100_base.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range noisyEvents {
		if !strings.Contains(string(migration), "'"+k+"'") {
			t.Errorf("%s is not left uncounted by the migration", k)
		}
	}
	for _, x := range detectorsOver(t) {
		for _, q := range touchedBy(t, x.det, x.db).queries {
			text := q.sql + fmt.Sprint(q.args...)
			for _, k := range noisyEvents {
				if strings.Contains(text, "'"+k+"'") || strings.Contains(fmt.Sprint(q.args...), k) {
					t.Errorf("%s reads the event kind %s, which is not counted: %s", x.det.Name(), k, q.sql)
				}
			}
		}
	}
}

func TestEveryNamedTableIsCountedWithItsThreeTriggers(t *testing.T) {
	d, _ := rig(t)
	for _, x := range detectorsOver(t) {
		for _, tb := range x.det.(Tabled).Tables() {
			var n int
			if err := d.QueryRow("SELECT (SELECT COUNT(*) FROM table_changes WHERE name = ?1) + (SELECT COUNT(*) FROM p_7031.table_changes WHERE name = ?1)", tb).Scan(&n); err != nil || n < 1 { // a table both the board and a store hold has a count in each
				t.Errorf("%s names %s, which has no count: %v", x.det.Name(), tb, err)
			}
			for _, s := range []string{"i", "u", "d"} {
				if err := d.QueryRow("SELECT (SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name = ?1) + (SELECT COUNT(*) FROM p_7031.sqlite_master WHERE type = 'trigger' AND name = ?1)", "tc_"+tb+"_"+s).Scan(&n); err != nil || n < 1 {
					t.Errorf("%s names %s, which has no tc_%s_%s trigger: %v", x.det.Name(), tb, tb, s, err)
				}
			}
		}
	}
}

func seedWatched(t *testing.T, d *sql.DB) {
	t.Helper()
	for _, q := range []sqltext.SQL{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'p1', 1), (2, 'b', 'p1', 'bob', 1)",
		"INSERT INTO task_comments(task_id, author, body, created_at) VALUES(1, 'bob', 'note', 5)",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 100, 'bob', 'p1', 'hi', 'queued', 'say'), (2, 100, 'p1', 'bob', 'yo', 'landed', 'say')",
		"INSERT INTO events(ts, agent, kind, payload) VALUES(5, 'bob', 'task_new', '{\"task_id\":1}'), (6, 'bob', 'task_begin', '{\"task_id\":1}')",
	} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
}

func mutateWatched(t *testing.T, d *sql.DB) {
	t.Helper()
	for _, q := range []sqltext.SQL{
		"UPDATE tasks SET title = 'a2', sent_at = 9, queued_by = 'p1' WHERE id = 1",
		"INSERT INTO task_comments(task_id, author, body, created_at) VALUES(2, 'bob', 'n', 7)",
		"UPDATE board_requests SET state = 'landed', state_at = 300, landed_at = 300 WHERE id = 1",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, comment_id) VALUES(3, 300, 'bob', 'p1', 'ask', 'queued', 'ask', NULL)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(2, 3)",
		"INSERT INTO events(ts, agent, kind, payload) VALUES(8, 'bob', 'mark_task_done', '{\"task_id\":1}'), (9, 'bob', 'close_task', '{\"task_id\":1}'), (9, 'bob', 'login_expired', '{}')",
		"INSERT INTO agent_view(agent, view, updated) VALUES('bob', '{\"state\":\"stalled\"}', 1)",
		"INSERT INTO agent_state(agent, state, updated) VALUES('bob', 'idle', 1)",
		"INSERT INTO prefs(person, nav, updated_at) VALUES('p1', '{}', 1)",
		"INSERT INTO cursors(name, row_id, updated) VALUES('for_you_seen:p1:bob', 1, 1)",
	} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
}

func TestTheTokenLogsOffsetsLeaveMetasCountAlone(t *testing.T) {
	d, _ := rig(t)
	count := func() (n int64) {
		if err := d.QueryRow("SELECT n FROM table_changes WHERE name = 'meta'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	if _, err := d.Exec("INSERT INTO meta(name, value, updated) VALUES('tokenoffsets:a', '{}', 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("UPDATE meta SET value = '{\"x\":1}' WHERE name = 'tokenoffsets:a'"); err != nil {
		t.Fatal(err)
	}
	if count() != before {
		t.Fatal("an offset moved meta's count")
	}
	if _, err := d.Exec("INSERT INTO meta(name, value, updated) VALUES('run:x', '{}', 1)"); err != nil {
		t.Fatal(err)
	}
	if count() != before+1 {
		t.Fatal("a run did not move meta's count")
	}
}

// The usage poll's and the plan check's times move on every read and no detector reads them: they leave cursors' count alone, and no
// detector's statement names them.
func TestThePollsTimesLeaveCursorsCountAlone(t *testing.T) {
	d, _ := rig(t)
	count := func() (n int64) {
		if err := d.QueryRow("SELECT n FROM table_changes WHERE name = 'cursors'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	for _, q := range []sqltext.SQL{
		"INSERT INTO cursors(name, row_id, updated) VALUES('usage-poll:a', 1, 1), ('plan_checked:a', 1, 1)",
		"UPDATE cursors SET row_id = 2", "DELETE FROM cursors",
	} {
		exec(t, d, q)
	}
	if count() != before {
		t.Fatal("a poll's time moved cursors' count")
	}
	exec(t, d, "INSERT INTO cursors(name, row_id, updated) VALUES('bgcount:a', 1, 1)")
	if count() != before+1 {
		t.Fatal("an agent's background count did not move cursors' count")
	}
	for _, x := range detectorsOver(t) {
		for _, q := range touchedBy(t, x.det, x.db).queries {
			if s := q.sql + fmt.Sprint(q.args...); strings.Contains(s, "usage-poll:") || strings.Contains(s, "plan_checked:") {
				t.Errorf("%s reads a poll's time: %s", x.det.Name(), q.sql)
			}
		}
	}
}

// uncounted are the tables ChatLines reads that count no change: an agent's transcript, looked at once every linesEvery, and the stream's own log.
var uncounted = []string{"transcript_events", "stream_log"}

// countedTables is the tables the statements read whose changes are counted: a detector's own stream cursor moves no count.
func countedTables(t *testing.T, d *sql.DB, qs []recorded) []string {
	t.Helper()
	seen := map[string]bool{}
	for _, q := range qs {
		if strings.Contains(fmt.Sprint(q.args...), "stream:") {
			continue
		}
		for _, tb := range tablesOf(t, d, q) {
			if tb == "board_requests" { // the board's part of requests, which a store holds beside it
				tb = "requests"
			}
			if tb != "table_changes" && tb != "sqlite_sequence" && !slices.Contains(uncounted, tb) {
				seen[tb] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for tb := range seen {
		out = append(out, tb)
	}
	sort.Strings(out)
	return out
}

// Once Chat has looked, a move of one table runs only the passes that read it.
func TestAMoveOfOneTableRunsOnlyTheChatPassesThatReadIt(t *testing.T) {
	all := detectorsOver(t)
	x := all[len(all)-1]
	emit := func(stream.Entry) (*stream.Event, error) { return nil, nil }
	if err := x.det.Scan(x.db, emit); err != nil {
		t.Fatal(err)
	}
	recorder.Lock()
	recorder.on, recorder.queries = true, nil
	recorder.Unlock()
	err := x.det.(Passes).ScanMoved(x.db, emit, func(table string) bool { return table == "agent_view" })
	recorder.Lock()
	recorder.on = false
	qs := recorder.queries
	recorder.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got := countedTables(t, x.db, qs); !slices.Equal(got, []string{"agent_view"}) {
		t.Fatalf("a move of agent_view read %v", got)
	}
}
