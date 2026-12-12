package supervisor

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// SaidStopText is the notice for an agent that wrote to the founder and stopped with tid in doing: a say is not a wait the board knows
// about, the founder's turn on the task is.
func SaidStopText(tid int64) string {
	return fmt.Sprintf("You wrote to the founder and stopped with T%d in doing. If you cannot go on without their decision, put them on "+
		"the task: `hl task comment T%d add \"<the decision, and what you recommend>\" --turn human`, and your next task starts. Otherwise go on.", tid, tid)
}

// SweepSaidAndStopped tells, once per turn and task, each agent whose last turn ended (Stop) after it wrote a say to the founder and
// that still holds its doing task. Nothing reads the say's text.
func (e *Env) SweepSaidAndStopped() (err error) {
	defer Catch(&err)
	q := db.Q(e.DB)
	type held struct {
		agent string
		tid   int64
	}
	var all []held
	rows, err := q.Query("SELECT agent, current_task FROM agent_state WHERE current_task IS NOT NULL AND NOT " + actor.PersonSQL("agent"))
	check(err)
	for rows.Next() {
		var h held
		check(rows.Scan(&h.agent, &h.tid))
		all = append(all, h)
	}
	check(rows.Err())
	rows.Close()
	for _, h := range all {
		stop, ok := e.saidThenStopped(q, h.agent)
		if !ok {
			continue
		}
		t := must(db.GetTask(q, h.tid))
		if t == nil || t.Acting != h.agent || !must(db.IsDoing(q, h.tid)) {
			continue
		}
		var asking bool // the task already waits on a person in a comment: the say is part of that, nothing to hand over
		check(q.QueryRow("SELECT EXISTS(SELECT 1 FROM requests r JOIN task_requests tr ON tr.request_id = r.id WHERE tr.task_id = ? AND r.requester = ? "+
			"AND "+actor.PersonSQL("r.target")+" AND r.comment_id IS NOT NULL AND r.state = 'queued')", h.tid, h.agent).Scan(&asking))
		if asking {
			continue
		}
		if must(db.AddEventDeduped(q, h.agent, "said_stop_told", fmt.Sprintf("said_stop:%s:%d:%d", h.agent, stop, h.tid),
			db.KV{K: "task_id", V: h.tid})) == 0 {
			continue
		}
		check(e.SystemSay(db.NoticeRequester, h.agent, SaidStopText(h.tid)))
		e.log("  %s: wrote to the founder and stopped with T%d in doing - told", h.agent, h.tid)
	}
	return nil
}

// saidThenStopped is the id of agent's Stop when its last turn ended with one and wrote a say to a person.
func (e *Env) saidThenStopped(q db.Q, agent string) (int64, bool) {
	var id, at int64
	var kind string
	err := q.QueryRow("SELECT id, kind, ts FROM events WHERE agent = ? AND kind IN ('UserPromptSubmit', 'Stop', 'StopFailure') ORDER BY id DESC LIMIT 1",
		agent).Scan(&id, &kind, &at)
	if err == sql.ErrNoRows {
		return 0, false
	}
	check(err)
	if kind != "Stop" {
		return 0, false
	}
	var from int64
	check(q.QueryRow("SELECT COALESCE(MAX(ts), 0) FROM events WHERE agent = ? AND kind = 'UserPromptSubmit' AND id < ?", agent, id).Scan(&from))
	var said bool
	check(q.QueryRow("SELECT EXISTS(SELECT 1 FROM requests WHERE requester = ? AND "+actor.PersonSQL("target")+" AND kind = 'say' AND ts BETWEEN ? AND ?)",
		agent, from, at).Scan(&said))
	return id, said
}
