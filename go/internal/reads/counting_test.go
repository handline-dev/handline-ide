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
	n, _ := statements.Load(name)
	return d, n.(*atomic.Int64)
}
