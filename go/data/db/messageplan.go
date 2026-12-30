package db

import (
	"database/sql"
	"errors"
)

func MessageOfTurn(q Q, agent string) (*Request, error) {
	var id int64
	err := q.QueryRow("SELECT r.id FROM requests r WHERE r.target=?1 AND r.requester GLOB 'p[0-9]*' AND r.kind='say' AND r.founder_auth>=1 "+
		"AND (r.landed_at >= COALESCE((SELECT MAX(ts) FROM events WHERE agent=?1 AND kind IN ('Stop','StopFailure')),0) OR "+
		"(r.landed_at IS NULL AND r.typed_at >= COALESCE((SELECT MAX(ts) FROM events WHERE agent=?1 AND kind IN ('Stop','StopFailure')),0) "+
		"AND EXISTS (SELECT 1 FROM events WHERE agent=?1 AND kind='UserPromptSubmit' AND ts >= r.typed_at-2))) "+
		"ORDER BY COALESCE(r.landed_at,r.typed_at) DESC, r.id DESC LIMIT 1", agent).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return GetRequest(q, id)
}

type MessageTaskFields struct {
	Request, Parent, From sql.NullInt64
	Opened                string
	Discarded, Reporter   sql.NullString
}

func ReadMessageTask(q Q, tid int64) (f MessageTaskFields, err error) {
	err = q.QueryRow("SELECT request, parent_task, from_request, opened_by, discarded_by, reporter FROM tasks WHERE id=?", tid).Scan(&f.Request, &f.Parent, &f.From, &f.Opened, &f.Discarded, &f.Reporter)
	return
}

func MessageThread(q Q, message *Request) ([]int64, error) {
	return IDs(q, "WITH RECURSIVE ancestry(id,parent_id) AS (SELECT id,parent_id FROM requests WHERE id=?1 UNION SELECT r.id,r.parent_id FROM requests r JOIN ancestry a ON r.id=a.parent_id) "+
		"SELECT id FROM requests WHERE id != ?1 AND id < ?1 AND (id IN (SELECT id FROM ancestry) OR (chain_id IS NOT NULL AND chain_id = ?2)) ORDER BY CASE WHEN parent_id IS NULL THEN 0 ELSE 1 END, id DESC", message.ID, message.ChainID)
}

func MessagePromotionState(q Q, id int64) (queued, ended sql.NullInt64, err error) {
	err = q.QueryRow("SELECT queued_at, done_at FROM tasks WHERE id=?", id).Scan(&queued, &ended)
	return
}

func ClearMessageOrigin(q Q, id int64) error {
	_, err := q.Exec("UPDATE tasks SET from_request=NULL WHERE id=?", id)
	return err
}

func MoveMessageRequest(q Q, id, first, story int64) error {
	_, err := q.Exec("UPDATE tasks SET request=?, own_part=CASE WHEN id=? THEN NULL ELSE own_part END WHERE id=?", story, first, id)
	return err
}

func MessageDefaultChildren(q Q, first int64) ([]int64, error) {
	return IDs(q, "SELECT id FROM tasks c WHERE c.parent_task=?1 AND c.done_evidence IS NULL AND c.discarded_by IS NULL AND NOT EXISTS (SELECT 1 FROM task_blocks b WHERE b.task_id=?1 AND b.blocks_on=c.id)", first)
}

func MessageServedTasks(q Q, first int64) ([]int64, error) {
	return IDs(q, "SELECT id FROM tasks WHERE request=? ORDER BY id", first)
}

func MarkMessageStoryDone(q Q, story int64) error {
	_, err := q.Exec("UPDATE tasks SET own_part='done' WHERE id=?", story)
	return err
}

func ClaimMessage(q Q, tid, rid int64) error {
	if _, err := q.Exec("UPDATE tasks SET from_request=NULL WHERE from_request=?", rid); err != nil {
		return err
	}
	_, err := q.Exec("UPDATE tasks SET from_request=?, request=id, own_part='open' WHERE id=?", rid, tid)
	return err
}

func SetMessageOrigin(q Q, tid, rid int64) error {
	_, err := q.Exec("UPDATE tasks SET from_request=? WHERE id=?", rid, tid)
	return err
}

func AgentRequestRoot(q Q, tid int64) (bool, error) {
	var found bool
	err := q.QueryRow("SELECT EXISTS (SELECT 1 FROM tasks WHERE id=? AND request IS NOT NULL AND (request!=id OR (from_request IS NOT NULL AND (reporter IS NULL OR reporter NOT GLOB 'p[0-9]*'))))", tid).Scan(&found)
	return found, err
}
