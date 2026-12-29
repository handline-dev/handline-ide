package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"weak"
)

// ErrReadDeadline is what a read gets when it ran past the deadline Guard set. It also wraps context.DeadlineExceeded.
var ErrReadDeadline = errors.New("a read ran past its deadline")

// stmtLogMax is how much of a cancelled statement the log carries.
const stmtLogMax = 400

// guard is the deadline of one database's reads, shared by every connection of its pool. A read is cancelled by its context while the
// driver runs the query call, and between two rows once rows are being read: SQLite is not interrupted inside one step of a statement
// that is already returning rows, so a single step that never returns a row is only ended when the call itself is.
type guard struct {
	limit atomic.Pointer[func() time.Duration]
	log   atomic.Pointer[func(stmt string, ran time.Duration)]
	trace atomic.Pointer[func(query string)] // a test's watch on the queries sent (Trace)
	// persons are the personal stores attached to every connection of the pool (person.go); gen is bumped when they or the board's
	// layout change, and a connection set up under an older one is let go instead of reused.
	persons personList
	gen     atomic.Int64
	from    *guard // the guard whose stores and generation this one follows: a read-only pool opened beside the board's (OpenReader)
}

// shared is the guard whose person stores and generation g's connections follow.
func (g *guard) shared() *guard {
	if g.from != nil {
		return g.from
	}
	return g
}

// guards is each open database's guard, by weak pointer so a closed database is not kept alive by it.
var guards sync.Map // weak.Pointer[sql.DB] -> *guard

// register keeps g as db's guard until db is collected.
func register(db *sql.DB, g *guard) {
	key := weak.Make(db)
	guards.Store(key, g)
	runtime.AddCleanup(db, func(k weak.Pointer[sql.DB]) { guards.Delete(k) }, key)
}

// Guard sets the deadline of db's reads (statements starting with select or with; prepared statements are not guarded): limit is asked at each read, and a zero or negative answer leaves
// the read alone. A read past it is cancelled and reported with its statement to log. A nil limit removes the deadline. Off until set.
func Guard(db *sql.DB, limit func() time.Duration, log func(stmt string, ran time.Duration)) {
	v, ok := guards.Load(weak.Make(db))
	if !ok {
		return
	}
	g := v.(*guard)
	g.limit.Store(&limit)
	g.log.Store(&log)
}

func (g *guard) deadline() time.Duration {
	if f := g.limit.Load(); f != nil && *f != nil {
		return (*f)()
	}
	return 0
}

func (g *guard) report(stmt string, ran time.Duration) {
	if f := g.log.Load(); f != nil && *f != nil {
		(*f)(oneLine(stmt), ran)
	}
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > stmtLogMax {
		s = s[:stmtLogMax] + "…"
	}
	return s
}

// isRead is whether query starts as a read.
func isRead(query string) bool {
	q := strings.TrimLeft(query, " \t\r\n")
	return len(q) >= 4 && (strings.EqualFold(q[:4], "with") || len(q) >= 6 && strings.EqualFold(q[:6], "select"))
}

// guardedConnector opens the driver's connections wrapped so their reads meet the guard.
type guardedConnector struct {
	drv driver.Driver
	dsn string
	g   *guard
}

func (c guardedConnector) Connect(context.Context) (driver.Conn, error) {
	inner, err := c.drv.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	gen := c.g.shared().gen.Load()
	if err := c.g.setUp(inner); err != nil {
		inner.Close()
		return nil, err
	}
	return &guardedConn{Conn: inner, g: c.g, gen: gen}, nil
}

func (c guardedConnector) Driver() driver.Driver { return c.drv }

// guardedConn passes everything on to the driver's connection, and puts the deadline on its reads. The optional interfaces the driver's
// connection has are passed on one by one, since a wrapper hides those it does not name.
type guardedConn struct {
	driver.Conn
	g   *guard
	gen int64 // the guard's generation this connection was set up under
}

func (c *guardedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	q, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	if watch := c.g.trace.Load(); watch != nil {
		(*watch)(query)
	}
	limit := c.g.deadline()
	if limit <= 0 || !isRead(query) {
		return q.QueryContext(ctx, query, args)
	}
	start := time.Now()
	inner, cancel := context.WithTimeout(ctx, limit)
	rows, err := q.QueryContext(inner, query, args)
	if err != nil {
		cancel()
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			c.g.report(query, time.Since(start))
			return nil, fmt.Errorf("%w (%w)", ErrReadDeadline, context.DeadlineExceeded)
		}
		return nil, err
	}
	return &guardedRows{Rows: rows, g: c.g, query: query, start: start, end: start.Add(limit), cancel: cancel, outer: ctx}, nil
}

func (c *guardedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	e, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	return e.ExecContext(ctx, query, args)
}

func (c *guardedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if p, ok := c.Conn.(driver.ConnPrepareContext); ok {
		return p.PrepareContext(ctx, query)
	}
	return c.Prepare(query) //nolint:gocritic // a driver passes the caller's statement on
}

func (c *guardedConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if b, ok := c.Conn.(driver.ConnBeginTx); ok {
		return b.BeginTx(ctx, opts)
	}
	return c.Begin() //nolint:staticcheck // the driver has no BeginTx
}

func (c *guardedConn) Ping(ctx context.Context) error {
	if p, ok := c.Conn.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (c *guardedConn) ResetSession(ctx context.Context) error {
	if c.gen != c.g.shared().gen.Load() {
		return driver.ErrBadConn
	}
	if r, ok := c.Conn.(driver.SessionResetter); ok {
		return r.ResetSession(ctx)
	}
	return nil
}

func (c *guardedConn) IsValid() bool {
	if c.gen != c.g.shared().gen.Load() {
		return false
	}
	if v, ok := c.Conn.(driver.Validator); ok {
		return v.IsValid()
	}
	return true
}

// guardedRows ends a read at its deadline: its context is let go with the rows, and a row read after the deadline is an error.
type guardedRows struct {
	driver.Rows
	g      *guard
	query  string
	start  time.Time
	end    time.Time
	cancel context.CancelFunc
	outer  context.Context
	late   bool
}

func (r *guardedRows) Next(dest []driver.Value) error {
	err := r.Rows.Next(dest)
	if err == nil && !r.late && time.Now().After(r.end) && r.outer.Err() == nil {
		r.late = true
		r.g.report(r.query, time.Since(r.start))
		return fmt.Errorf("%w (%w)", ErrReadDeadline, context.DeadlineExceeded)
	}
	return err
}

func (r *guardedRows) Close() error {
	err := r.Rows.Close()
	r.cancel()
	return err
}
