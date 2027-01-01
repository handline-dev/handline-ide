package reads

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// countDriver counts the statements each database handle it opened runs, by its name.
type countDriver struct{ driver.Driver }

var (
	registerCount sync.Once
	statements    sync.Map // name -> *atomic.Int64
)

func (d countDriver) Open(name string) (driver.Conn, error) {
	c, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	n, _ := statements.LoadOrStore(name, &atomic.Int64{})
	return &countConn{c, n.(*atomic.Int64)}, nil
}

type countConn struct {
	driver.Conn
	n *atomic.Int64
}

func (c *countConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	c.n.Add(1)
	return c.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, q)
}

func (c *countConn) BeginTx(ctx context.Context, o driver.TxOptions) (driver.Tx, error) {
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, o)
}

// counted is e's database opened again through countDriver, and its statement count.
func counted(t *testing.T, e *Env) (*sql.DB, *atomic.Int64) {
	t.Helper()
	registerCount.Do(func() {
		plain, _ := sql.Open("sqlite", "")
		sql.Register("sqlite-count", countDriver{plain.Driver()})
	})
	name := "file:" + filepath.Join(e.Home, "db.sqlite") + "?_pragma=busy_timeout(5000)"
	d, err := sql.Open("sqlite-count", name)
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	if err := d.Ping(); err != nil {
		t.Fatal(err)
	}
	// This connection does not come from the store package, so it attaches no person store: the token log reads as empty.
	if _, err := d.Exec("CREATE TEMP VIEW token_calls AS SELECT 0 AS rowid, '' AS account, '' AS session, '' AS req, 0 AS ts, '' AS model, '' AS cwd, " +
		"0 AS side, 0 AS inp, 0 AS cc, 0 AS cr, 0 AS out, 0 AS thinking, 0 AS cc1h, '' AS agent, NULL AS task_id, '' AS node, NULL AS reported_usd WHERE 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("CREATE TEMP VIEW transcript_events AS SELECT 0 AS rowid, '' AS agent, 0 AS seq, 0 AS at, '' AS kind, NULL AS item, '' AS body WHERE 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("CREATE TEMP VIEW prompt_blocks AS SELECT 0 AS id, '' AS agent, '' AS kind, '' AS fingerprint, '' AS title, '' AS panel, '' AS detail, 1 AS answerable, 0 AS first_seen, 0 AS last_seen, NULL AS gone_at, NULL AS answered_at, NULL AS answer_ok, NULL AS answer_label, NULL AS answer_note, NULL AS answer_by WHERE 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("CREATE TEMP VIEW requests AS SELECT * FROM main.board_requests"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("CREATE TEMP VIEW session_starts AS SELECT 0 AS id, '' AS agent, 0 AS ts, NULL AS session_id, '' AS cause, 0 AS resumed, '' AS text, '' AS prompt, '' AS actor, '' AS changed, '' AS changed_lines, '' AS launch WHERE 0"); err != nil {
		t.Fatal(err)
	}
	n, _ := statements.Load(name)
	return d, n.(*atomic.Int64)
}
