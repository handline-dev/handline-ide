package db

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/handline/handline/go/kit/actor"
)

// A story's sub-task (one opened as a draft) does not go to its land_by agent when its assignee finishes: it is Ready for the founder, a
// task_ready event (the land_by agent it waits to go to, and the comment that carries the result) with the founder's turn on top. The
// founder's verdict is a task_verdict event: ok hands it to that agent, redo sends it back to the assignee with a note. Step 6 counts
// these events (first-answer OK rate per role), so no column keeps them.
const (
	ReadyKind   = "task_ready"
	VerdictKind = "task_verdict"
	VerdictOK   = "ok"
	VerdictRedo = "redo"
	// ReadyReplaces marks a Ready its maker made over one still waiting, with a newer change.
	ReadyReplaces = "replaces"
)

// ReviewEventsSQL is each task's count and newest id of the events above: what a watcher compares to see a task become Ready or answered.
const ReviewEventsSQL = "SELECT " + eventTask + ", COUNT(*), MAX(id) FROM events WHERE kind IN ('" + ReadyKind + "', '" + VerdictKind + "') GROUP BY 1"

// Review is how a story's sub-task stands with the founder.
type Review struct {
	// Ready is whether it waits for the founder's verdict now: the newest Ready came after the newest verdict, and the founder's turn it put
	// on, hung on its comment, is still on top (only OK or Redo takes it off: the founder's comment is a question to the assignee).
	Ready bool
	// LandBy is who the newest Ready waits to go to; Comment the comment that carries the agent's result; At when it was made.
	LandBy      string
	Comment, At int64
	// Redo is how many times the founder sent it back; OK whether the newest verdict is an OK, Auto whether that OK was automatic.
	Redo     int
	OK, Auto bool
	// OKFrom is the founder's comment the newest OK was taken from by the agent that recorded it (task.ok with a comment); 0 for none.
	OKFrom int64
	// By is who made the newest Ready: the agent that finished it, whose review level and record it counts in.
	By string
	// Content and Tip are the change the newest Ready was made for (gitrun.Change: its id and the commit it ends at), "" when none was read;
	// Judged and JudgedTip the same of the newest verdict, which holds only for that change.
	Content, Tip, Judged, JudgedTip string
	// Request and FreshEyes are what the newest Ready of a screen change kept: the founder's words of the request and the fresh-eyes answer.
	Request, FreshEyes string
	// Delivery is what the land_by agent is told of the change the newest Ready was made for, after its result.
	Delivery string
	// Summary, Before and Now are what changes for the founder as the newest Ready's finish told it, "" when it told none.
	Summary, Before, Now string
}

// The Ready event's keys of what changes for the founder.
const (
	ReadySummary = "summary"
	ReadyBefore  = "summary_before"
	ReadyNow     = "summary_now"
)

// TaskReview is how the task stands with the founder, nil when it was never Ready.
func TaskReview(q Q, tid int64) (*Review, error) {
	ready, err := taskEvents(q, ReadyKind, tid)
	if err != nil || len(ready) == 0 {
		return nil, err
	}
	last := ready[len(ready)-1]
	r := &Review{LandBy: payloadStr(last.payload, "land_by"), Comment: payloadNum(last.payload, "comment"), At: last.at, By: last.agent,
		Content: payloadStr(last.payload, "content"), Tip: payloadStr(last.payload, "tip"),
		Request: payloadStr(last.payload, "request"), FreshEyes: payloadStr(last.payload, "fresh_eyes"),
		Delivery: payloadStr(last.payload, "delivery"), Summary: payloadStr(last.payload, ReadySummary),
		Before: payloadStr(last.payload, ReadyBefore), Now: payloadStr(last.payload, ReadyNow)}
	verdicts, err := taskEvents(q, VerdictKind, tid)
	if err != nil {
		return nil, err
	}
	var newest int64
	for _, v := range verdicts {
		if payloadStr(v.payload, "verdict") == VerdictRedo {
			r.Redo++
		}
		r.OK, r.Auto, newest = payloadStr(v.payload, "verdict") == VerdictOK, v.agent == AutoVerdictBy, v.id
		r.Judged, r.JudgedTip, r.OKFrom = payloadStr(v.payload, "content"), payloadStr(v.payload, "tip"), payloadNum(v.payload, "evidence")
	}
	if last.id > newest {
		turns, err := Turns(q, tid)
		if err != nil {
			return nil, err
		}
		r.Ready = len(turns) > 0 && actor.IsPerson(turns[len(turns)-1].Agent) && turns[len(turns)-1].Comment == r.Comment
	}
	return r, nil
}

// servesFounderSQL walks up from a task through its parents (a move to a new parent keeps the task's own request) to one that serves a
// founder's request (tasks.request, set when it was opened) or that the founder owns.
const servesFounderSQL = "WITH RECURSIVE up(id) AS (SELECT ? UNION SELECT t.parent_task FROM tasks t JOIN up ON t.id = up.id " +
	"WHERE t.parent_task IS NOT NULL) SELECT EXISTS(SELECT 1 FROM tasks WHERE id IN (SELECT id FROM up) AND (request IS NOT NULL OR owner = ?))"

// ServesFounder is whether the task, or a task above it, serves a founder's request or is the founder's own.
func ServesFounder(q Q, tid int64) (bool, error) {
	var yes bool
	err := q.QueryRow(servesFounderSQL, tid, actor.OwnerKey).Scan(&yes)
	return yes, err
}

// ReadyDue is whether a finish of the task goes to the founder first: the founder's newest verdict on it is a Redo (they asked to see it
// again), or its change has screen work, it was opened as a draft (a story's sub-task), or, with the review flow on, it serves the founder;
// and no OK holds for it. An OK holds until the task is sent back, and only for the change it was given for: content, the change read now,
// is another ("" when none was read, which the OK still covers).
func ReadyDue(q Q, tid int64, reviewFlow, screen bool, content string) (bool, error) {
	var verdict, judged string
	err := q.QueryRow("SELECT COALESCE(json_extract(payload, '$.verdict'), ''), COALESCE(json_extract(payload, '$.content'), '') FROM events "+
		"WHERE kind = ? AND "+eventTask+" = ? ORDER BY id DESC LIMIT 1", VerdictKind, tid).Scan(&verdict, &judged)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	} else if err != nil {
		return false, err
	}
	if verdict == VerdictRedo {
		return true, nil
	}
	due := screen
	if !due {
		due, err = OpenedAsDraft(q, tid)
	}
	if err == nil && !due && reviewFlow {
		due, err = ServesFounder(q, tid)
	}
	if err != nil || !due {
		return false, err
	}
	return verdict != VerdictOK || content != "" && judged != content, nil
}

// AddReady records that the task is Ready for the founder, by its assignee, waiting to go to landBy, its result in comment `comment`; more
// is the assignee's check report.
func AddReady(q Q, tid int64, by, landBy string, comment int64, more ...KV) error {
	_, err := AddEvent(q, by, ReadyKind, append([]KV{{"task_id", tid}, {"land_by", landBy}, {"comment", comment}}, more...)...)
	return err
}

// MaySkipCount is how many of agent's and its temps' finishes judged at its level at work under model (the Ready's judged_by), since that level was set
// (after event `after`), could have gone on without the founder: at 1 in n, the first of them and every n-th after go to the founder.
func MaySkipCount(q Q, agent, work, model string, after int64) (int, error) {
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return 0, err
	}
	var n int
	err = q.QueryRow("SELECT COUNT(*) FROM events r WHERE r.kind = ? AND r.id > ? AND json_extract(r.payload, '$.may_skip') = 1 AND "+
		madeBy+" AND json_extract(r.payload, '$.model') = ? AND json_extract(r.payload, '$.judged_by') = ?",
		ReadyKind, after, agent, agent, model, work).Scan(&n)
	return n, err
}

// AddVerdict records the founder's verdict on a Ready task: VerdictOK, or VerdictRedo with its note's comment; more is what it was
// given for (the change's content and tip).
func AddVerdict(q Q, tid int64, by, verdict string, comment int64, more ...KV) error {
	payload := []KV{{"task_id", tid}, {"verdict", verdict}}
	if comment != 0 {
		payload = append(payload, KV{"comment", comment})
	}
	payload = append(payload, more...)
	_, err := AddEvent(q, by, VerdictKind, payload...)
	return err
}

// ReadyWorks are the kinds of work the newest Ready of task tid recorded.
func ReadyWorks(q Q, tid int64) ([]string, error) {
	var works []string
	rows, err := q.Query("SELECT j.value FROM events r, json_each(r.payload, '$.works') j WHERE r.id = "+
		"(SELECT MAX(id) FROM events WHERE kind = ? AND json_extract(payload, '$.task_id') = ?)", ReadyKind, tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		works = append(works, w)
	}
	return works, rows.Err()
}

// requestWordsMax is how much of the founder's words a Ready keeps.
const requestWordsMax = 8000

// RequestWords are the founder's own words of the request task tid serves, oldest first: the request's brief when the founder wrote it,
// the message it began from, and the founder's comments on every task of it, each text once; "" for a task that serves none.
func RequestWords(q Q, tid int64) (string, error) {
	var req sql.NullInt64
	if err := q.QueryRow("SELECT request FROM tasks WHERE id = ?", tid).Scan(&req); err != nil || !req.Valid {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return "", err
	}
	rows, err := q.Query("SELECT body FROM ("+
		"SELECT 0 AS k, l.rowid AS n, r.body FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = ?1 AND r.requester = ?2 "+
		"AND l.rowid = (SELECT MIN(rowid) FROM task_requests WHERE task_id = ?1) "+
		"UNION ALL SELECT 1, r.id, r.body FROM tasks t JOIN requests r ON r.id = t.turn_origin WHERE t.id = ?1 AND r.requester = ?2 "+
		"UNION ALL SELECT 2, c.id, c.body FROM task_comments c JOIN tasks t ON t.id = c.task_id WHERE t.request = ?1 AND c.author = ?2"+
		") WHERE COALESCE(body, '') != '' ORDER BY k, n", req.Int64, actor.OwnerKey)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var parts []string
	seen := map[string]bool{}
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			return "", err
		}
		if b = strings.TrimSpace(b); !seen[b] {
			seen[b] = true
			parts = append(parts, b)
		}
	}
	words := strings.Join(parts, "\n\n")
	if len(words) > requestWordsMax {
		words = strings.ToValidUTF8(words[:requestWordsMax], "") + "…"
	}
	return words, rows.Err()
}

// OKFor is the task an OK holds for content (a change's id) now: the newest verdict of the task is an OK given for that content; 0 for
// none.
func OKFor(q Q, content string) (int64, error) {
	if content == "" {
		return 0, nil
	}
	rows, err := q.Query("SELECT DISTINCT "+eventTask+" FROM events WHERE kind = ? AND json_valid(payload) AND json_extract(payload, '$.content') = ?",
		VerdictKind, content)
	if err != nil {
		return 0, err
	}
	var tids []int64
	for rows.Next() {
		var tid sql.NullInt64
		if err := rows.Scan(&tid); err != nil {
			rows.Close()
			return 0, err
		}
		if tid.Valid {
			tids = append(tids, tid.Int64)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, tid := range tids {
		r, err := TaskReview(q, tid)
		if err != nil {
			return 0, err
		}
		if r != nil && r.OK && r.Judged == content {
			return tid, nil
		}
	}
	return 0, nil
}

// ReadyAt are the tasks whose Ready was made for a change ending at commit tip, oldest first.
func ReadyAt(q Q, tip string) ([]int64, error) {
	rows, err := q.Query("SELECT "+eventTask+" FROM events WHERE kind = ? AND json_valid(payload) AND json_extract(payload, '$.tip') = ? "+
		"GROUP BY 1 ORDER BY MIN(id)", ReadyKind, tip)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var tid sql.NullInt64
		if err := rows.Scan(&tid); err != nil {
			return nil, err
		}
		if tid.Valid {
			out = append(out, tid.Int64)
		}
	}
	return out, rows.Err()
}
