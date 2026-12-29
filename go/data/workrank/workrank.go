package workrank

import (
	"database/sql"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// WorkRank orders work a session is already known to owe.
type WorkRank struct {
	Tier  int
	Since int64
}

// RequestRanks reads attributes of the selected requests, not another work queue.
func RequestRanks(q db.Q, requests []*db.Request) (WorkRank, error) {
	best := WorkRank{Tier: 5}
	if len(requests) == 0 {
		return best, nil
	}
	ids := make([]int64, len(requests))
	for i, request := range requests {
		ids[i] = request.ID
	}
	rows, err := q.Query(string("WITH asked AS MATERIALIZED (SELECT id, ts, requester, chain_id FROM requests WHERE id IN ("+sqltext.Marks(len(ids))+")), "+
		"roots AS MATERIALIZED (SELECT chain_id, requester, ts FROM requests WHERE chain_id IN (SELECT chain_id FROM asked) AND chain_depth = 0) "+
		"SELECT r.ts, r.requester, COALESCE(root.requester, ''), root.ts, COALESCE(t.priority, 4), served.created_at FROM asked r LEFT JOIN roots root ON root.chain_id = r.chain_id LEFT JOIN task_requests l ON l.request_id = r.id LEFT JOIN tasks t ON t.id = l.task_id AND t.done_evidence IS NULL AND t.discarded_by IS NULL LEFT JOIN tasks served ON served.id = t.request"), db.Args(ids)...)
	if err != nil {
		return best, err
	}
	defer rows.Close()
	for rows.Next() {
		var since int64
		var requester, root string
		var tier int
		var rootAt, servedAt sql.NullInt64
		if err := rows.Scan(&since, &requester, &root, &rootAt, &tier, &servedAt); err != nil {
			return best, err
		}
		if actor.IsPerson(requester) || actor.IsPerson(root) || servedAt.Valid {
			tier = 0
			if actor.IsPerson(root) && rootAt.Valid {
				since = rootAt.Int64
			}
			if servedAt.Valid && (!actor.IsPerson(requester) && !actor.IsPerson(root) || servedAt.Int64 < since) {
				since = servedAt.Int64
			}
		}
		if tier < best.Tier || tier == best.Tier && since < best.Since {
			best = WorkRank{tier, since}
		}
	}
	return best, rows.Err()
}

// TaskWorkRank ranks the current task for a restart or login retry.
func TaskWorkRank(q db.Q, id int64) (WorkRank, error) {
	if id == 0 {
		return WorkRank{Tier: 4}, nil
	}
	var rank WorkRank
	var opener string
	var servedAt sql.NullInt64
	var requestedAt sql.NullInt64
	var createdAt int64
	err := q.QueryRow(string("WITH asked AS MATERIALIZED (SELECT r.ts, r.requester, r.chain_id FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = ?1), "+
		"roots AS MATERIALIZED (SELECT chain_id, requester, ts FROM requests WHERE chain_id IN (SELECT chain_id FROM asked) AND chain_depth = 0) "+
		"SELECT priority, COALESCE(queued_at, created_at), opened_by, created_at, (SELECT created_at FROM tasks served WHERE served.id = tasks.request), (SELECT MIN(CASE WHEN "+actor.PersonSQL("root.requester")+" THEN root.ts ELSE r.ts END) FROM asked r LEFT JOIN roots root ON root.chain_id = r.chain_id WHERE ("+actor.PersonSQL("r.requester")+" OR "+actor.PersonSQL("root.requester")+")) FROM tasks WHERE id = ?1"), id).Scan(&rank.Tier, &rank.Since, &opener, &createdAt, &servedAt, &requestedAt)
	if actor.IsPerson(opener) {
		rank.Tier, rank.Since = 0, createdAt
	}
	if servedAt.Valid && (rank.Tier != 0 || servedAt.Int64 < rank.Since) {
		rank.Tier, rank.Since = 0, servedAt.Int64
	}
	if requestedAt.Valid && (rank.Tier != 0 || requestedAt.Int64 < rank.Since) {
		rank.Tier, rank.Since = 0, requestedAt.Int64
	}
	return rank, err
}
