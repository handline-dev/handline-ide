package db

import "database/sql"

// Story reads and writes the request-story facts on a database or transaction.
type Story struct{ Q Q }

func (s Story) Part(id int64) (sql.NullString, error) {
	var part sql.NullString
	err := s.Q.QueryRow("SELECT own_part FROM tasks WHERE id=?", id).Scan(&part)
	return part, err
}

func (s Story) ParentPart(id int64) (sql.NullInt64, sql.NullString, error) {
	var parent sql.NullInt64
	var part sql.NullString
	err := s.Q.QueryRow("SELECT parent_task, own_part FROM tasks WHERE id=?", id).Scan(&parent, &part)
	return parent, part, err
}

func (s Story) ForTask(id int64) (int64, error) {
	if id == 0 {
		return 0, nil
	}
	var story sql.NullInt64
	err := s.Q.QueryRow("SELECT s.id FROM tasks t LEFT JOIN tasks s ON s.id=t.request AND s.own_part IS NOT NULL WHERE t.id=?", id).Scan(&story)
	return story.Int64, err
}

func (s Story) IsRoot(id int64) (bool, error) {
	var root bool
	err := s.Q.QueryRow("SELECT COALESCE(request=id, 0) FROM tasks WHERE id=?", id).Scan(&root)
	return root, err
}

func (s Story) Guess(id int64) (sql.NullInt64, sql.NullInt64, sql.NullInt64, string, int, error) {
	var request, origin, from sql.NullInt64
	var openedBy string
	var served int
	err := s.Q.QueryRow("SELECT request, CASE WHEN (reporter IS NULL OR reporter NOT GLOB 'p[0-9]*') AND opened_by NOT GLOB 'p[0-9]*' THEN from_request END, CASE WHEN reporter GLOB 'p[0-9]*' OR opened_by GLOB 'p[0-9]*' THEN from_request END, opened_by, (SELECT COUNT(*) FROM tasks o WHERE o.request=t.id AND o.id!=t.id) FROM tasks t WHERE id=?", id).Scan(&request, &origin, &from, &openedBy, &served)
	return request, origin, from, openedBy, served, err
}

func (s Story) ClearGuess(id int64) error {
	_, err := s.Q.Exec("UPDATE tasks SET own_part=NULL, from_request=NULL WHERE id=?", id)
	return err
}

func (s Story) SetRequest(id int64, request sql.NullInt64, by string) error {
	_, err := s.Q.Exec("UPDATE tasks SET request=?, edited_by=?, edited_at=? WHERE id=?", request, by, Now(), id)
	return err
}

func (s Story) SetParent(id, parent int64) error {
	_, err := s.Q.Exec("UPDATE tasks SET parent_task=? WHERE id=?", parent, id)
	return err
}

func (s Story) FinishPart(id int64) (bool, error) {
	res, err := s.Q.Exec("UPDATE tasks SET own_part='done' WHERE id=? AND own_part='open'", id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n != 0, err
}

func (s Story) Finish(id int64) error {
	_, err := s.Q.Exec("UPDATE tasks SET own_part='done' WHERE id=?", id)
	return err
}

func (s Story) Reopen(id int64) error {
	if _, err := s.Q.Exec("UPDATE tasks SET own_part = CASE WHEN own_part IS NULL THEN NULL ELSE 'open' END WHERE id = ?", id); err != nil {
		return err
	}
	_, err := s.Q.Exec("WITH RECURSIVE below(id) AS (SELECT id FROM tasks WHERE parent_task=?1 UNION SELECT t.id FROM tasks t JOIN below b ON t.parent_task=b.id) DELETE FROM task_blocks WHERE task_id=?1 AND blocks_on IN (SELECT id FROM tasks WHERE id IN (SELECT id FROM below) AND (done_evidence IS NOT NULL OR discarded_by IS NOT NULL)) AND EXISTS (SELECT 1 FROM tasks WHERE id=?1 AND own_part IS NOT NULL)", id)
	return err
}

func (s Story) WholeWait(from, node int64) (bool, error) {
	var whole bool
	err := s.Q.QueryRow("SELECT COALESCE(own_part='open', 0) AND NOT EXISTS (SELECT 1 FROM tasks f WHERE f.id=? AND f.request=tasks.id) FROM tasks WHERE id=?", from, node).Scan(&whole)
	return whole, err
}

func (s Story) FinishedPartWait(waiter, story int64) (bool, error) {
	var done bool
	err := s.Q.QueryRow("SELECT EXISTS (SELECT 1 FROM tasks story JOIN tasks waiting ON waiting.id=? WHERE story.id=? AND story.own_part='done' AND waiting.request=story.id)", waiter, story).Scan(&done)
	return done, err
}

func (s Story) SameRequestWaiters(id int64) ([]int64, error) {
	return IDs(s.Q, "SELECT b.task_id FROM task_blocks b JOIN tasks w ON w.id=b.task_id WHERE b.blocks_on=? AND w.request=? ORDER BY w.id", id, id)
}

func (s Story) OutsideWaiters(id int64) ([]int64, error) {
	return IDs(s.Q, "SELECT b.task_id FROM task_blocks b JOIN tasks w ON w.id=b.task_id WHERE b.blocks_on=? AND (w.request IS NULL OR w.request!=?) AND w.done_evidence IS NULL AND w.discarded_by IS NULL ORDER BY w.id", id, id)
}

func (s Story) Handoffs(id int64) ([][2]string, error) {
	rows, err := s.Q.Query("SELECT json_extract(payload, '$.from'), json_extract(payload, '$.to') FROM events WHERE kind='task_handoff' AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END=? ORDER BY id DESC", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var from, to sql.NullString
		if err := rows.Scan(&from, &to); err != nil {
			return nil, err
		}
		if from.Valid && to.Valid {
			out = append(out, [2]string{from.String, to.String})
		}
	}
	return out, rows.Err()
}

func (s Story) HeldRoot(id int64) (bool, error) {
	var held bool
	err := s.Q.QueryRow("SELECT EXISTS (SELECT 1 FROM tasks WHERE id=? AND (own_part IS NOT NULL OR from_request IS NOT NULL AND opened_by GLOB 'p[0-9]*') AND done_evidence IS NULL AND discarded_by IS NULL)", id).Scan(&held)
	return held, err
}

func (s Story) CheckAgent(owner string) (bool, error) { return ownedByCheckAgent(s.Q, owner) }

func (s Story) ParentWaits(parent, child int64) (string, bool, error) {
	var owner string
	var waits bool
	err := s.Q.QueryRow("SELECT owner, own_part IS NULL OR EXISTS (SELECT 1 FROM task_blocks WHERE task_id=tasks.id AND blocks_on=?) FROM tasks WHERE id=?", child, parent).Scan(&owner, &waits)
	return owner, waits, err
}

func (s Story) ChildrenExcept(parent, except int64) ([]int64, error) {
	return IDs(s.Q, "SELECT id FROM tasks WHERE parent_task=? AND id!=? ORDER BY id", parent, except)
}
