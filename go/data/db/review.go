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
	// PopForWait marks the pop of a Ready taken back by a new wait: the return it sends waits with the task.
	PopForWait = "for_wait"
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
	// By is who made the newest Ready: the agent that finished it.
	By string
	// Answered is whether a verdict came after the newest Ready, so it stands answered (a newer Ready makes it open again); Verdict,
	// VerdictBy and VerdictAt are that newest verdict (VerdictOK or VerdictRedo, who gave it, Unix seconds).
	Answered  bool
	Verdict   string
	VerdictBy string
	VerdictAt int64
	// TakenBackBy and TakenBack are who took the newest Ready back before the founder answered it, and why; "" when no one did.
	TakenBackBy, TakenBack string
	// Content and Tip are the change the newest Ready was made for (gitrun.Change: its id and the commit it ends at), "" when none was read;
	// Judged and JudgedTip the same of the newest verdict, which holds only for that change.
	Content, Tip, Judged, JudgedTip string
	// OwnerTip is the tip of the change of the owner's newest own OK when every verdict after it is an automatic OK (JudgedTip when the
	// newest verdict is the owner's OK); "" when there is none, or a Send back came after it.
	OwnerTip string
	// Request and FreshEyes are what the newest Ready of a screen change kept: the founder's words of the request and the fresh-eyes answer.
	Request, FreshEyes string
	// NoScreen is the line a finish of screen work gave in place of pictures, why nothing on a screen changes; "" when it gave none.
	NoScreen string
	// Delivery is what the land_by agent is told of the change the newest Ready was made for, after its result.
	Delivery string
	// Summary, Before, Why and Now are what changes for the founder as the newest Ready's finish told it, "" when it told none; Why is
	// also "" on a Ready made before finishes told it.
	Summary, Before, Why, Now string
	// Pull is what the newest Ready asks about a pull request the task's gate watches, nil for a Ready that is not about one.
	Pull *PullAsk
}

// PullAsk is a Ready about a pull request: its kind (taskwrites.AskMerge or AskFix), the repository and number, and the head commit the ask was made for.
type PullAsk struct {
	Kind, Repo, Head string
	Number           int64
}

// The Ready event's keys of a pull request's ask.
const (
	readyPullKind   = "pull_ask"
	readyPullRepo   = "pull_repo"
	readyPullNumber = "pull_number"
	readyPullHead   = "pull_head"
)

// Fields are what a Ready about a pull request keeps (AddReady's more).
func (a PullAsk) Fields() []KV {
	return []KV{{readyPullKind, a.Kind}, {readyPullRepo, a.Repo}, {readyPullNumber, a.Number}, {readyPullHead, a.Head}}
}

// The Ready event's keys of what changes for the founder.
const (
	readySummary = "summary"
	readyBefore  = "summary_before"
	readyWhy     = "summary_why"
	readyNow     = "summary_now"
)

// ReadySummaryFields are what changes for the founder as a Ready keeps it (AddReady's more): a line, how it was, why and how it is now.
func ReadySummaryFields(line, before, why, now string) []KV {
	return []KV{{readySummary, line}, {readyBefore, before}, {readyWhy, why}, {readyNow, now}}
}

// TaskReview is how the task stands with the founder, nil when it was never Ready.
func TaskReview(q Q, tid int64) (*Review, error) {
	ready, err := taskEvents(q, ReadyKind, tid)
	if err != nil || len(ready) == 0 {
		return nil, err
	}
	last := ready[len(ready)-1]
	r := &Review{LandBy: payloadStr(last.payload, "land_by"), Comment: payloadNum(last.payload, "comment"), At: last.at, By: last.agent,
		Content: payloadStr(last.payload, "content"), Tip: payloadStr(last.payload, "tip"),
		Request: payloadStr(last.payload, "request"), FreshEyes: payloadStr(last.payload, "fresh_eyes"), NoScreen: payloadStr(last.payload, "no_screen"),
		Delivery: payloadStr(last.payload, "delivery"), Summary: payloadStr(last.payload, readySummary),
		Before: payloadStr(last.payload, readyBefore), Why: payloadStr(last.payload, readyWhy), Now: payloadStr(last.payload, readyNow)}
	if kind := payloadStr(last.payload, readyPullKind); kind != "" {
		r.Pull = &PullAsk{Kind: kind, Repo: payloadStr(last.payload, readyPullRepo), Number: payloadNum(last.payload, readyPullNumber),
			Head: payloadStr(last.payload, readyPullHead)}
	}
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
		r.Verdict, r.VerdictBy, r.VerdictAt = payloadStr(v.payload, "verdict"), v.agent, v.at
		r.Judged, r.JudgedTip, r.OKFrom = payloadStr(v.payload, "content"), payloadStr(v.payload, "tip"), payloadNum(v.payload, "evidence")
		switch {
		case !r.OK:
			r.OwnerTip = ""
		case !r.Auto:
			r.OwnerTip = r.JudgedTip
		}
	}
	r.Answered = newest > last.id
	if last.id > newest {
		turns, err := Turns(q, tid)
		if err != nil {
			return nil, err
		}
		r.Ready = len(turns) > 0 && actor.IsPerson(turns[len(turns)-1].Agent) && turns[len(turns)-1].Comment == r.Comment
	}
	if !r.Ready && !r.Answered {
		if r.TakenBackBy, r.TakenBack, err = takenBack(q, tid, last.id); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// takenBack is who took the Ready made by event ready of task tid back, and why: the first pass of a person's turn after it.
func takenBack(q Q, tid, ready int64) (by, why string, err error) {
	pops, err := taskEvents(q, "task_turn_pop", tid)
	if err != nil {
		return "", "", err
	}
	for _, p := range pops {
		if p.id > ready && actor.IsPerson(payloadStr(p.payload, "agent")) && payloadStr(p.payload, "outcome") == TurnPass {
			return p.agent, payloadStr(p.payload, "note"), nil
		}
	}
	return "", "", nil
}

// AddReady records that the task is Ready for the founder, by its assignee, waiting to go to landBy, its result in comment `comment`; more
// is what else the Ready keeps.
func AddReady(q Q, tid int64, by, landBy string, comment int64, more ...KV) error {
	_, err := AddEvent(q, by, ReadyKind, append([]KV{{"task_id", tid}, {"land_by", landBy}, {"comment", comment}}, more...)...)
	return err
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

// requestWordsMax is how much of the founder's words a Ready keeps.
const requestWordsMax = 8000

// RequestWords are the own words of the person whose request task tid serves (its TaskPerson), oldest first: the request's brief when
// they wrote it, the message it began from, and their comments on every task of it, each text once; "" for a task that serves none.
func RequestWords(q Q, tid int64) (string, error) {
	var req sql.NullInt64
	if err := q.QueryRow("SELECT request FROM tasks WHERE id = ?", tid).Scan(&req); err != nil || !req.Valid {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return "", err
	}
	who, err := TaskPerson(q, req.Int64)
	if err != nil {
		return "", err
	}
	rows, err := q.Query("SELECT body FROM ("+
		"SELECT 0 AS k, l.rowid AS n, r.body FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = ?1 AND r.requester = ?2 "+
		"AND l.rowid = (SELECT MIN(rowid) FROM task_requests WHERE task_id = ?1) "+
		"UNION ALL SELECT 1, r.id, r.body FROM tasks t JOIN requests r ON r.id = t.from_request WHERE t.id = ?1 AND r.requester = ?2 "+
		"UNION ALL SELECT 2, c.id, c.body FROM task_comments c JOIN tasks t ON t.id = c.task_id WHERE t.request = ?1 AND c.author = ?2"+
		") WHERE COALESCE(body, '') != '' ORDER BY k, n", req.Int64, who)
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

// AutoVerdictBy is who an automatic OK is by: no person, so the record leaves it out.
const AutoVerdictBy = "auto"

// TaskServes is the task_new field naming the task whose founder comment the new task serves (task.new request).
const TaskServes = "serves"
