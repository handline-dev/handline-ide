package reads

import (
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
)

// The founder's requests: the tasks they opened (a message made a request, or a task of their own for a lead). A message that is not a task
// is the chat's, not a request.

const (
	// requestWindowS is how far back an ended request's result is counted.
	requestWindowS = 30 * 24 * 3600
)

// requestRootSQL is a request's own task: one with no parent that answers to the founder (its reporter, else its opener), or one whose
// request is itself. Two args: human, human.
const requestRootSQL = "((COALESCE(reporter, opened_by) = ? AND parent_task IS NULL) OR request = id) AND owner != ?"

// requestTreeSQL is the ids of request N's tree: its own task, the tasks that serve it, and every task below
// those. Two args: N, N.
const requestTreeSQL = "WITH RECURSIVE story(id) AS (SELECT ? UNION SELECT id FROM tasks WHERE request = ? " +
	"UNION SELECT k.id FROM tasks k JOIN story ON k.parent_task = story.id) SELECT id FROM story"

// resultMarks is when the founder last saw each ended task, and the time at or before which every result counts as seen.
type resultMarks struct {
	at    map[int64]int64
	floor int64
}

func (e *Env) resultMarks() (resultMarks, error) {
	out := resultMarks{at: map[int64]int64{}}
	if v, ok := queryMeta(e, db.ResultSeenFloorMeta); ok {
		out.floor, _ = strconv.ParseInt(v, 10, 64)
	}
	rows, err := query(e.DB, "SELECT name, row_id FROM cursors WHERE name LIKE ?", db.ResultSeenPrefixOf(e.person())+"%")
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.str("name"), db.ResultSeenPrefixOf(e.person())), 10, 64)
		out.at[id] = r.i("row_id")
	}
	return out, nil
}

// unseenResults counts the requests ended in the window that the founder has not seen: ended after the floor and after their mark.
func (e *Env) unseenResults(clock int64) (int, error) {
	since := clock - requestWindowS
	seen, err := e.resultMarks()
	if err != nil {
		return 0, err
	}
	rows, err := query(e.DB, "SELECT id, CASE WHEN discarded_by IS NOT NULL THEN discarded_at ELSE done_at END AS ended FROM tasks WHERE "+requestRootSQL+
		" AND (discarded_by IS NOT NULL AND discarded_at >= ? OR discarded_by IS NULL AND done_evidence IS NOT NULL AND done_at >= ?)", e.person(), e.person(), since, since)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rows {
		if at := r.i("ended"); at > seen.floor && at > seen.at[r.i("id")] {
			n++
		}
	}
	return n, nil
}
