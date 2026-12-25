package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const endlessCount = "WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < 4000000000)\n SELECT count(*) FROM c"
const endlessRows = "WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < 4000000000) SELECT x FROM c"

type deadlineLog struct {
	mu    sync.Mutex
	stmts []string
}

func (l *deadlineLog) add(stmt string, _ time.Duration) {
	l.mu.Lock()
	l.stmts = append(l.stmts, stmt)
	l.mu.Unlock()
}

func TestReadPastItsDeadlineIsCancelledAndLogged(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var logged deadlineLog
	limit := time.Duration(0)
	Guard(db, func() time.Duration { return limit }, logged.add)

	// Off: a read is left alone and nothing is logged.
	var n int
	if err := db.QueryRow("SELECT 7").Scan(&n); err != nil || n != 7 {
		t.Fatalf("read with no deadline: %d, %v", n, err)
	}

	limit = 200 * time.Millisecond
	if err := db.QueryRow("SELECT 8").Scan(&n); err != nil || n != 8 {
		t.Fatalf("read inside its deadline: %d, %v", n, err)
	}
	if len(logged.stmts) != 0 {
		t.Fatalf("logged %v for reads inside the deadline", logged.stmts)
	}

	// A read stuck in one step is interrupted.
	start := time.Now()
	err = db.QueryRowContext(context.Background(), endlessCount).Scan(&n)
	if !errors.Is(err, ErrReadDeadline) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("endless read: %v, want ErrReadDeadline", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("cancelled after %s", took)
	}
	if len(logged.stmts) != 1 || !strings.HasPrefix(logged.stmts[0], "WITH RECURSIVE c(x)") || strings.Contains(logged.stmts[0], "\n") ||
		!strings.Contains(logged.stmts[0], "SELECT count(*) FROM c") {
		t.Fatalf("logged %q, want the statement on one line", logged.stmts)
	}

	// A read that returns rows is ended at the next row past its deadline, once.
	rows, err := db.Query(endlessRows)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
	}
	if !errors.Is(rows.Err(), ErrReadDeadline) {
		t.Fatalf("endless rows: %v, want ErrReadDeadline", rows.Err())
	}
	if len(logged.stmts) != 2 {
		t.Fatalf("logged %d statements, want 2: %q", len(logged.stmts), logged.stmts)
	}

	// A write is never cut short by it, and the pool still works afterwards.
	if _, err := db.Exec("CREATE TEMP TABLE w(x)"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT 9").Scan(&n); err != nil || n != 9 {
		t.Fatalf("read after a cancel: %d, %v", n, err)
	}
}
