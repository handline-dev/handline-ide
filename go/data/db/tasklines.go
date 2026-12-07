package db

import "database/sql"

// TaskLine is one of a task's numbered done lines.
type TaskLine struct {
	N    int64
	Text string
}

// coverNow joins a cover c to the task t that holds it and to the line it names, when that line is of t's parent now and not dropped.
const coverNow = "task_covers c JOIN tasks t ON t.id = c.task_id AND t.parent_task = c.line_task " +
	"JOIN task_lines l ON l.task_id = c.line_task AND l.n = c.n AND l.text IS NOT NULL"

func scanID(rows *sql.Rows) (int64, error) {
	var n int64
	err := rows.Scan(&n)
	return n, err
}

// TaskLines are the lines task tid has now, by number; a dropped one is left out.
func TaskLines(q Q, tid int64) ([]TaskLine, error) {
	return Collect[TaskLine](q.Query("SELECT n, text FROM task_lines WHERE task_id = ? AND text IS NOT NULL ORDER BY n", tid))(
		func(rows *sql.Rows) (TaskLine, error) {
			var l TaskLine
			err := rows.Scan(&l.N, &l.Text)
			return l, err
		})
}

// AddTaskLine gives text the next number never given on tid, a dropped one's included, and answers it.
func AddTaskLine(q Q, tid int64, text string) (int64, error) {
	var n int64
	err := q.QueryRow("INSERT INTO task_lines(task_id, n, text, at) SELECT ?, COALESCE(MAX(n), 0) + 1, ?, ? FROM task_lines WHERE task_id = ? RETURNING n",
		tid, text, Now(), tid).Scan(&n)
	return n, err
}

// SetTaskLine writes line n of tid, which it has now.
func SetTaskLine(q Q, tid, n int64, text string) error {
	_, err := q.Exec("UPDATE task_lines SET text = ?, at = ? WHERE task_id = ? AND n = ? AND text IS NOT NULL", text, Now(), tid, n)
	return err
}

// DropTaskLine drops line n of tid, keeping its number taken, and takes it out of every cover: it answers the sub-tasks of tid whose
// cover named it, by number, a discarded one left out.
func DropTaskLine(q Q, tid, n int64) ([]int64, error) {
	lost, err := Collect[int64](q.Query("SELECT c.task_id FROM "+coverNow+" WHERE c.line_task = ? AND c.n = ? AND t.discarded_by IS NULL ORDER BY c.task_id", tid, n))(scanID)
	if err != nil {
		return nil, err
	}
	if _, err := q.Exec("UPDATE task_lines SET text = NULL, at = ? WHERE task_id = ? AND n = ?", Now(), tid, n); err != nil {
		return nil, err
	}
	_, err = q.Exec("DELETE FROM task_covers WHERE line_task = ? AND n = ?", tid, n)
	return lost, err
}

// TaskCovers are the lines of its parent now that task tid covers, by number; none for a task with no parent.
func TaskCovers(q Q, tid int64) ([]int64, error) {
	return Collect[int64](q.Query("SELECT c.n FROM "+coverNow+" WHERE c.task_id = ? ORDER BY c.n", tid))(scanID)
}

// SetTaskCovers makes ns the lines of parent that tid covers, in place of every cover it had.
func SetTaskCovers(q Q, tid, parent int64, ns []int64) error {
	if _, err := q.Exec("DELETE FROM task_covers WHERE task_id = ?", tid); err != nil {
		return err
	}
	for _, n := range ns {
		if _, err := q.Exec("INSERT INTO task_covers(task_id, line_task, n) VALUES(?, ?, ?)", tid, parent, n); err != nil {
			return err
		}
	}
	return nil
}

// LineCover is one cover of a line of a task by one of its sub-tasks now.
type LineCover struct {
	Task, N int64
}

// CoversUnder are the covers the sub-tasks of parent hold now on its lines, by sub-task and number; a discarded sub-task's (a merged one
// is discarded too) are left out, since it carries nothing.
func CoversUnder(q Q, parent int64) ([]LineCover, error) {
	return Collect[LineCover](q.Query("SELECT c.task_id, c.n FROM "+coverNow+" WHERE c.line_task = ? AND t.discarded_by IS NULL ORDER BY c.task_id, c.n", parent))(
		func(rows *sql.Rows) (LineCover, error) {
			var c LineCover
			err := rows.Scan(&c.Task, &c.N)
			return c, err
		})
}

// MarkTasksEdited stamps each of ids edited now by by: a change kept outside the task row (its lines, its covers) reads as an edit of it.
func MarkTasksEdited(q Q, by string, ids ...int64) error {
	for _, id := range ids {
		if _, err := q.Exec("UPDATE tasks SET edited_by = ?, edited_at = ? WHERE id = ?", by, Now(), id); err != nil {
			return err
		}
	}
	return nil
}
