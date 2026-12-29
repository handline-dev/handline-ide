package db

import (
	"database/sql"

	"github.com/handline/handline/go/kit/actor"
)

// sessionTaskKinds are the events an agent writes under its own key that name a task it worked: filed, started, commented, turned, readied,
// blocked, edited, handed a seat or marked done. The ones the daemon writes under the owner's key (task_unblocked, released_at_done,
// task_end_told) are not among them.
const sessionTaskKinds = "'task_new', 'task_request', 'task_start', 'task_begin', 'comment_add', 'task_turn_push', 'task_turn_ask', 'task_ready', " +
	"'block_task', 'edit_task', 'agent.hired', 'mark_task_done'"

// SessionTies is what ties task tid to agent's session, which began at since and closed task prev last (0: none). ours: agent worked
// tid at since or later (an event of sessionTaskKinds naming it under agent's key, or a handoff of it with agent as the sender), or tid
// had prev as a blocker. spokenAt: the latest chat or comment by a person delivered to agent since the session began. When a person spoke and the task is unrelated, takenAt is the start of the last task.
func SessionTies(q Q, agent string, tid, prev, since int64) (ours bool, spokenAt, takenAt sql.NullInt64, err error) {
	err = q.QueryRow(string("SELECT EXISTS(SELECT 1 FROM events WHERE ts >= ?3 AND "+eventTask+" = ?2 AND (agent = ?1 AND kind IN ("+sessionTaskKinds+") "+
		"OR kind = 'task_handoff' AND json_extract(payload, '$.from') = ?1)) "+
		"OR EXISTS(SELECT 1 FROM task_blocks WHERE task_id = ?2 AND blocks_on = ?4), "+
		"(SELECT MAX(at) FROM (SELECT MAX(delivered_at) AS at FROM requests WHERE target = ?1 AND kind = 'say' AND delivered_at >= ?3 AND "+actor.PersonSQL("requester")+
		" UNION ALL SELECT MAX(delivered_at) FROM (WITH told AS MATERIALIZED (SELECT r.delivered_at FROM comment_tells t JOIN task_comments m ON m.id = t.comment_id "+
		"JOIN requests r ON r.id = t.request_id WHERE t.reader = ?1 AND r.delivered_at >= ?3 AND "+actor.PersonSQL("m.author")+") SELECT delivered_at FROM told)))"), agent, tid, since, prev).Scan(&ours, &spokenAt)
	if err == nil && !ours && spokenAt.Valid && prev != 0 {
		takenAt, err = taskTakenAt(q, agent, prev)
	}
	return ours, spokenAt, takenAt, err
}

// taskTakenAt uses the last explicit switch to the task. Otherwise the first delivery or begin after its last reset gives a lower bound.
func taskTakenAt(q Q, agent string, tid int64) (at sql.NullInt64, err error) {
	err = q.QueryRow(`WITH reset AS (
		SELECT COALESCE(MAX(id), 0) AS id, COALESCE(MAX(ts), 0) AS at FROM events WHERE `+eventTask+` = ?1
		AND (kind IN ('release_task', 'reopen_task') OR kind = 'task_handoff' AND json_extract(payload, '$.to') = ?2)
	)
	SELECT COALESCE(
		(SELECT ts FROM events WHERE kind = 'task_start' AND `+eventTask+` = ?1 AND agent = ?2
		AND json_extract(payload, '$.was_current') IS NOT ?1 AND id > (SELECT id FROM reset) ORDER BY id DESC LIMIT 1),
		(SELECT MIN(at) FROM (
			SELECT MIN(delivered_at) AS at FROM (WITH asked AS MATERIALIZED (
				SELECT r.delivered_at FROM task_requests tr JOIN requests r ON r.id = tr.request_id
				WHERE tr.task_id = ?1 AND r.target = ?2 AND r.kind = 'task' AND r.delivered_at >= (SELECT at FROM reset)
			) SELECT delivered_at FROM asked)
			UNION ALL SELECT MIN(ts) FROM events WHERE kind = 'task_begin' AND `+eventTask+` = ?1
			AND agent = ?2 AND id > (SELECT id FROM reset)
		))
	)`, tid, agent).Scan(&at)
	return at, err
}
