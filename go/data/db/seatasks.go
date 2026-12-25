package db

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/kit/sqltext"
)

// A person's comment on a task a temp of an agent is at work on is told to the agent too; the agent is the task's one voice, so the
// comment is its to answer, in a comment of its own on the task.

// HiredEventKind is the event a temp's hire adds under the key of the agent it is of, its payload the seat and task_id.
const HiredEventKind = "agent.hired"

// tempAtWork is whether a temp of agent ?1 is at work on task <tid>.
func tempAtWork(tid sqltext.SQL) sqltext.SQL {
	return "EXISTS (SELECT 1 FROM agents s WHERE s.hired_from = ?1 AND s.hired_for = " + tid + ")"
}

// seatAsked is the person comments told to agent ?1 since it last hired a temp for their task, on tasks a temp of ?1 is at work on, each
// the newest such on its task, with no comment of ?1 on that task after it. It starts from the temps' tasks (CROSS JOIN keeps SQLite to
// that order): every agent has few, and from the comments it read each one a person ever wrote and the agent's hires for each.
const seatAsked sqltext.SQL = "SELECT m.task_id, m.id FROM (SELECT DISTINCT s.hired_for AS task_id FROM agents s WHERE s.hired_from = ?1) t " +
	"CROSS JOIN task_comments m ON m.task_id = t.task_id JOIN comment_tells c ON c.comment_id = m.id AND c.reader = ?1 " +
	"WHERE m.author GLOB 'p[0-9]*' " +
	"AND m.created_at >= (SELECT MAX(e.ts) FROM events e WHERE e.agent = ?1 AND e.kind = '" + HiredEventKind + "' " +
	"AND CASE WHEN json_valid(e.payload) THEN json_extract(e.payload, '$.task_id') END = m.task_id) " +
	"AND m.id = (SELECT MAX(n.id) FROM task_comments n JOIN comment_tells d ON d.comment_id = n.id AND d.reader = ?1 " +
	"WHERE n.task_id = m.task_id AND n.author GLOB 'p[0-9]*') " +
	"AND NOT EXISTS (SELECT 1 FROM task_comments a WHERE a.task_id = m.task_id AND a.author = ?1 AND a.id > m.id)"

// SeatAskOpen is whether a person's comment on task tid, which a temp of agent is at work on, waits for agent's answer there.
func SeatAskOpen(q Q, agent string, tid int64) (bool, error) {
	var n int
	err := q.QueryRow(string("SELECT COUNT(*) FROM ("+seatAsked+" AND m.task_id = ?2)"), agent, tid).Scan(&n)
	return n > 0, err
}

const unansweredSeatAskSQL = "SELECT task_id, id FROM (" + seatAsked + ") w WHERE NOT EXISTS (SELECT 1 FROM events e WHERE e.dedup_key = ?2 || w.id) " +
	"ORDER BY id DESC LIMIT 1"

// UnansweredSeatAsk is the newest person comment waiting for agent's answer on a task its temp is at work on, whose events carry no
// dedup key prefix||comment yet: its task and comment, 0 and 0 for none.
func UnansweredSeatAsk(q Q, agent, prefix string) (tid, mid int64, err error) {
	err = q.QueryRow(string(unansweredSeatAskSQL), agent, prefix).Scan(&tid, &mid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return tid, mid, err
}

// TempAtWorkOn is whether a temp of agent is at work on task tid.
func TempAtWorkOn(q Q, agent string, tid int64) (bool, error) {
	var n int
	err := q.QueryRow(string("SELECT "+tempAtWork("?2")), agent, tid).Scan(&n)
	return n > 0, err
}

// SeatAskTask is the task of the person comment request rid tells agent, while a temp of agent is at work on it; 0 for any other request.
func SeatAskTask(q Q, rid int64, agent string) (int64, error) {
	var tid int64
	err := q.QueryRow(string("SELECT m.task_id FROM comment_tells c JOIN task_comments m ON m.id = c.comment_id WHERE c.request_id = ?2 AND c.reader = ?1 "+
		"AND m.author GLOB 'p[0-9]*' AND "+tempAtWork("m.task_id")+" LIMIT 1"), agent, rid).Scan(&tid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return tid, err
}
