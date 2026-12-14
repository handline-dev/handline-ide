package asideboard

import (
	"database/sql"
	"errors"
	"time"

	"github.com/handline/handline/go/data/db"
)

// The current board is compared with a set-aside one (Holds), and put_back keeps each item entered on it from that board, by the
// set-aside board's node and file, its kind and its id there.

// Holds is whether this board has the set-aside row id of table, written at at by who (on task, to target for a request): the same
// row both boards hold from before the split. A row put back from board is none, though it keeps its writer and time.
func Holds(q db.Q, board string, table string, id int64, at float64, who string, task int64, to string) (bool, error) {
	var query string
	args := []any{id, at, who}
	switch table {
	case Tasks:
		query = "SELECT 1 FROM tasks WHERE id = ? AND created_at = ? AND opened_by = ?"
		args = append(args, board, "task", "task")
	case Comments:
		query = "SELECT 1 FROM task_comments WHERE id = ? AND created_at = ? AND author = ? AND task_id = ?"
		args = append(args, task, board, "comment", "done")
	case Requests:
		query = "SELECT 1 FROM requests WHERE id = ? AND ts = ? AND requester = ? AND target = ?"
		args = append(args, to, board, "say", "say")
	default:
		return false, errors.New("no such table: " + table)
	}
	var one int
	err := q.QueryRow(query+" AND id NOT IN (SELECT new_id FROM put_back WHERE board = ? AND kind IN (?, ?))", args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// DoneAt is when task tid was done; not valid while it is not, or when there is no such task.
func DoneAt(q db.Q, tid int64) (sql.NullInt64, error) {
	var at sql.NullInt64
	err := q.QueryRow("SELECT done_at FROM tasks WHERE id = ?", tid).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return at, nil
	}
	return at, err
}

// Key is an item of a set-aside board: its kind (task, comment, done, say) and its id there.
type Key struct {
	Kind string
	ID   int64
}

// PutBackOf is what was put back from board: each item's row here, 0 for one refused.
func PutBackOf(q db.Q, board string) (map[Key]int64, error) {
	rs, err := q.Query("SELECT kind, aside_id, new_id FROM put_back WHERE board = ?", board)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[Key]int64{}
	for rs.Next() {
		var k Key
		var id int64
		if err := rs.Scan(&k.Kind, &k.ID, &id); err != nil {
			return nil, err
		}
		out[k] = id
	}
	return out, rs.Err()
}

// KeepPutBack records item k of board as put back as row id, or refused with id 0; false when it was kept before.
func KeepPutBack(q db.Q, board string, k Key, id int64) (bool, error) {
	res, err := q.Exec("INSERT OR IGNORE INTO put_back(board, kind, aside_id, new_id, at) VALUES(?, ?, ?, ?, ?)", board, k.Kind, k.ID, id, time.Now().Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Record is what went back from a machine's newest board put back: when its newest item went in, the count of each kind, and the tasks
// they became here.
type Record struct {
	At       int64
	Tasks    int
	Comments int
	Dones    int
	Says     int
	TaskIDs  []int64
}

// RecordOf is node's Record; false when nothing went back from a board of node's.
func RecordOf(q db.Q, node string) (Record, bool, error) {
	var r Record
	var board string
	err := q.QueryRow("SELECT board FROM put_back WHERE board >= ? || ':' AND board < ? || ';' AND new_id > 0 ORDER BY at DESC, board DESC LIMIT 1",
		node, node).Scan(&board)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	} else if err != nil {
		return r, false, err
	}
	rs, err := q.Query("SELECT kind, new_id, at FROM put_back WHERE board = ? AND new_id > 0 ORDER BY new_id", board)
	if err != nil {
		return r, false, err
	}
	defer rs.Close()
	for rs.Next() {
		var kind string
		var id, at int64
		if err := rs.Scan(&kind, &id, &at); err != nil {
			return r, false, err
		}
		r.At = max(r.At, at)
		switch kind {
		case "task":
			r.Tasks++
			r.TaskIDs = append(r.TaskIDs, id)
		case "comment":
			r.Comments++
		case "done":
			r.Dones++
		case "say":
			r.Says++
		}
	}
	return r, true, rs.Err()
}
