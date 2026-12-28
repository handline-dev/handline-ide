// Package asideboard reads a board a master set aside when a newer master outranked it, page by page, for internal/setaside to
// compare with the current board.
package asideboard

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
)

// Tables Read pages through, newest first, and Dones, the dones recorded from a time on (DonesSince).
const (
	Tasks    = "tasks"
	Comments = "comments"
	Requests = "requests"
	Dones    = "dones"
)

// Row is one row of a set-aside board, as much of it as the listing and the put-back need.
type Row struct {
	ID       int64   `json:"id"`
	At       float64 `json:"at"`                 // when it was written, in seconds (a comment's keeps its fraction); a done's: done_at
	Who      string  `json:"who"`                // its writer: a task's opener, a comment's author, a request's requester, a done's owner
	To       string  `json:"to,omitempty"`       // a task's owner, a request's target
	Task     int64   `json:"task,omitempty"`     // a comment's task
	Title    string  `json:"title,omitempty"`    // a task's title; a comment's or a done's task's
	Kind     string  `json:"kind,omitempty"`     // a request's kind
	Body     string  `json:"body,omitempty"`     // a task's brief, a comment's text, a person's message; a done's evidence
	Priority int64   `json:"priority,omitempty"` // a task's
	Expects  string  `json:"expects,omitempty"`  // a task's
}

var asideFile = regexp.MustCompile(`^db\.set-aside-(\d+)(-\d+)?\.sqlite$`)

// Find is the board home set aside in dir when a newer master outranked it (joined.SetAsideOf): the first one set aside from then on.
func Find(home, dir string) (string, bool) {
	s, ok := joined.SetAsideOf(home)
	if !ok {
		return "", false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	best, bestAt, bestN := "", int64(0), int64(0)
	for _, e := range entries {
		m := asideFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		at, _ := strconv.ParseInt(m[1], 10, 64)
		n, _ := strconv.ParseInt(strings.TrimPrefix(m[2], "-"), 10, 64) // a later board set aside in the same second has -1, -2...
		if at >= s.Since && (best == "" || at < bestAt || at == bestAt && n < bestN) {
			best, bestAt, bestN = e.Name(), at, n
		}
	}
	return filepath.Join(dir, best), best != ""
}

// Open opens a set-aside board read-only.
func Open(file string) (*sql.DB, error) {
	return sql.Open("sqlite", sqltext.FileDSN(file, "mode=ro&_pragma=busy_timeout(10000)"))
}

// brief is a task's brief: the first task request it carries.
const brief sqltext.SQL = "COALESCE((SELECT r.body FROM task_requests l JOIN @requests r ON r.id = l.request_id " +
	"WHERE l.task_id = t.id AND r.kind = 'task' ORDER BY r.id LIMIT 1), '')"

// Stores are the files of the person stores that sit beside a board in dir (people/<person>/store.sqlite): a say between a person and
// an agent is kept there, no part of the board's file, so a set-aside board's messages are read from them too.
func Stores(dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "people", "*", "store.sqlite"))
	return files
}

// Read is up to limit rows of table below id before (0: from the newest), newest first. A request carries its body only when it is a
// person's message: the rest are read only to find the split.
// The requests of the person stores (Stores) are read with the board's own, by id.
func Read(db *sql.DB, stores []string, table string, before int64, limit int) ([]Row, error) {
	if before <= 0 {
		before = 1 << 62
	}
	var q sqltext.SQL
	switch table {
	case Tasks:
		q = "SELECT id, created_at, opened_by, owner, 0, title, '', " + brief + ", priority, COALESCE(expects, '') FROM tasks t " +
			"WHERE id < ? ORDER BY id DESC LIMIT ?"
	case Comments:
		q = "SELECT c.id, c.created_at, c.author, '', c.task_id, COALESCE((SELECT title FROM tasks WHERE id = c.task_id), ''), '', c.body, " +
			"0, '' FROM task_comments c WHERE c.id < ? ORDER BY c.id DESC LIMIT ?"
	case Requests:
		return readRequests(db, stores, before, limit)
	default:
		return nil, fmt.Errorf("no such table: %q", table)
	}
	requests, err := requestsTable(db)
	if err != nil {
		return nil, err
	}
	return rows(db, sqltext.ReplaceAll(q, "@requests", requests), before, limit)
}

// requestSelect is what a request row of any table gives Row: a body only when it is a person's message.
const requestSelect sqltext.SQL = "SELECT id, ts, requester, target, 0, '', COALESCE(kind, ''), " +
	"CASE WHEN kind = 'say' AND requester LIKE 'p%' THEN body ELSE '' END, 0, '' FROM "

// personSchema is the name the i-th person store is attached under while the requests are read.
func personSchema(i int) sqltext.SQL { return sqltext.Ident("person" + strconv.Itoa(i)) }

// readRequests pages the board's requests and those of each person store beside it as one table, newest id first. A store with no
// requests table (one made before they were kept there) adds none.
func readRequests(db *sql.DB, stores []string, before int64, limit int) ([]Row, error) {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	attached := 0
	defer func() { // the connection goes back to the pool: nothing stays attached to it
		for i := range attached {
			_, _ = conn.ExecContext(ctx, string("DETACH DATABASE "+personSchema(i)))
		}
	}()
	board, err := requestsTable(db)
	if err != nil {
		return nil, err
	}
	parts := []sqltext.SQL{requestSelect + "main." + board + " WHERE id < ?"}
	for i, file := range stores {
		schema := personSchema(i)
		if _, err := conn.ExecContext(ctx, string("ATTACH DATABASE ? AS "+schema), sqltext.FileDSN(file, "mode=ro&_pragma=busy_timeout(10000)")); err != nil {
			return nil, err
		}
		attached++
		var n int
		if err := conn.QueryRowContext(ctx, string("SELECT COUNT(*) FROM "+schema+".sqlite_master WHERE type = 'table' AND name = 'requests'")).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			parts = append(parts, requestSelect+schema+".requests WHERE id < ?")
		}
	}
	args := make([]any, 0, len(parts)+1)
	for range parts {
		args = append(args, before)
	}
	return rows(conn, "SELECT * FROM ("+sqltext.Join(parts, " UNION ALL ")+") ORDER BY id DESC LIMIT ?", append(args, limit)...)
}

// requestsTable is the name a set-aside board's requests have: the board's own table is board_requests since the requests of a person
// could be held beside it; a board set aside before then calls it requests.
func requestsTable(db *sql.DB) (sqltext.SQL, error) {
	var n int
	if err := db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'board_requests'").Scan(&n); err != nil {
		return "", err
	}
	if n > 0 {
		return "board_requests", nil
	}
	return "requests", nil
}

// DonesSince is up to limit tasks above id after done at or after at, with their evidence, oldest id first.
func DonesSince(db *sql.DB, at, after int64, limit int) ([]Row, error) {
	return rows(db, "SELECT id, done_at, owner, '', id, title, '', COALESCE(done_evidence, ''), 0, '' FROM tasks "+
		"WHERE done_at >= ? AND id > ? ORDER BY id LIMIT ?", at, after, limit)
}

// MaxText and MaxBytes bound an answer, which goes over a runner's link whose messages are at most 1 MiB: a text is cut at MaxText,
// and the rows end, after the first, before their texts pass MaxBytes. A shorter page is no end of the table: an empty one is.
const (
	MaxText  = 64 << 10
	MaxBytes = 512 << 10
)

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func rows(db queryer, q sqltext.SQL, args ...any) ([]Row, error) {
	rs, err := db.QueryContext(context.Background(), string(q), args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []Row{}
	size := 0
	for rs.Next() {
		var r Row
		if err := rs.Scan(&r.ID, &r.At, &r.Who, &r.To, &r.Task, &r.Title, &r.Kind, &r.Body, &r.Priority, &r.Expects); err != nil {
			return nil, err
		}
		r.Title, r.Body = cut(r.Title), cut(r.Body)
		if size += len(r.Title) + len(r.Body) + 256; size > MaxBytes && len(out) > 0 {
			break
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

func cut(s string) string {
	if len(s) <= MaxText {
		return s
	}
	n := MaxText
	for n > 0 && !utf8.RuneStart(s[n]) { // not inside a character
		n--
	}
	return s[:n]
}
