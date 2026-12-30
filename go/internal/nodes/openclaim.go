package nodes

import (
	"context"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/nodesessions"
)

// openClaim is the task an agent's session is being opened for and the claim that task was at when Open began; task 0 is an agent that
// holds no task, which no move can take its session from.
type openClaim struct{ task, claim int64 }

// claimOf is the task agent holds now and its claim.
func (r *Registry) claimOf(agent string) (openClaim, error) {
	task, claim, err := db.OpenClaimOf(r.DB, agent)
	return openClaim{task, claim}, err
}

// claimHolds says whether the task of c is still at its claim and not kept on another machine than node.
func (r *Registry) claimHolds(c openClaim, node string) (bool, error) {
	return db.ClaimHolds(r.DB, c.task, c.claim, node)
}

// movedTo is the name of the machine c's task is kept on now, for a refusal.
func (r *Registry) movedTo(c openClaim) string {
	if device := db.TaskDevice(r.DB, c.task); device != "" {
		return r.NodeName(device)
	}
	return "another machine"
}

// EndOpening ends the exemption a session being opened on node has for agent: the move of its task calls it once its transaction
// committed, so the old machine's terminal can write nothing through onNode before Open answers and finds the task gone.
func (r *Registry) EndOpening(node, agent string) {
	r.mu.Lock()
	delete(r.opening[node], agent)
	r.mu.Unlock()
}

// CompleteTaskMove drops the old opening exemption and its last observed turn after the move commits.
func (r *Registry) CompleteTaskMove(node, agent string) {
	r.EndOpening(node, agent)
	r.forget(agent)
}

// keepSession writes agent's session on node as one statement that holds only while c's task is still at its claim and kept there:
// false, with nothing written, when it moved since, so the old machine's row is never recreated.
func (r *Registry) keepSession(agent, node, handle, session string, c openClaim) (bool, error) {
	tx, err := r.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(context.Background(), `INSERT INTO node_sessions(agent, node, handle, opened_at, session)
		SELECT ?, ?, ?, ?, ? WHERE ? = 0 OR EXISTS (SELECT 1 FROM tasks WHERE id = ? AND claim = ? AND (device IS NULL OR device = ?))
		ON CONFLICT(agent) DO UPDATE SET node = excluded.node, handle = excluded.handle, opened_at = excluded.opened_at, session = excluded.session`,
		agent, node, handle, time.Now().Unix(), session, c.task, c.task, c.claim, node)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err = nodesessions.OpenEnded(tx, agent, session, c.task); err != nil {
		return false, err
	}
	return n > 0, tx.Commit()
}
