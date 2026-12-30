package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/kit/jsontext"
)

// A sub-task answers the done lines it covers at its finish (a Ready, a handoff, a done) with evidence the daemon checked: a test its
// change adds or changes, or a picture on that finish. The answers are kept on the finish's event, under answers.
const (
	AnswerTest    = "test"
	AnswerPicture = "picture"

	LineNotStarted = "not_started"
	LineAnswered   = "answered"
	LineOpen       = "open"
)

// finishKinds are the events a finish's answers ride on.
const finishKinds = "('" + ReadyKind + "', 'task_handoff', 'mark_task_done', 'story_part_done')"

// LineAnswer is one done line a finish answered: a test (its name, the file it is in and the change's tip) or a picture (its file name,
// and the attachment of a handoff or the shot number of a done). Task is the sub-task whose finish it is, filled on read.
type LineAnswer struct {
	N          int64  `json:"n"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	File       string `json:"file,omitempty"`
	Sha        string `json:"sha,omitempty"`
	Attachment string `json:"attachment,omitempty"`
	Shot       int64  `json:"shot,omitempty"`
	Task       int64  `json:"task,omitempty"`
}

// Pairs is the answer as a finish's event keeps it: what it has of file, sha, attachment and shot.
func (a LineAnswer) Pairs() jsontext.Pairs {
	out := jsontext.Pairs{{K: "n", V: a.N}, {K: "kind", V: a.Kind}, {K: "name", V: a.Name}}
	add := func(k string, v any, has bool) {
		if has {
			out = append(out, jsontext.Pair{K: k, V: v})
		}
	}
	add("file", a.File, a.File != "")
	add("sha", a.Sha, a.Sha != "")
	add("attachment", a.Attachment, a.Attachment != "")
	add("shot", a.Shot, a.Shot != 0)
	return out
}

// Map is the answer as a read gives it, with the sub-task it is of.
func (a LineAnswer) Map() map[string]any {
	out := map[string]any{"task": a.Task}
	for _, p := range a.Pairs() {
		out[p.K] = p.V
	}
	return out
}

// AnswersKV is answers as the finish's event field; none for no answers.
func AnswersKV(answers []LineAnswer) []KV {
	if len(answers) == 0 {
		return nil
	}
	out := make([]any, len(answers))
	for i, a := range answers {
		out[i] = a.Pairs()
	}
	return []KV{{K: "answers", V: out}}
}

// TaskAnswers are the answers of task tid's newest finish, by line: its newest Ready or event that carries answers, so a finish with none
// (the land_by agent's done, say) leaves them standing while a newer Ready without them clears them. None after a Send back or a reopen
// since that finish.
func TaskAnswers(q Q, tid int64) ([]LineAnswer, error) {
	var id int64
	var raw sql.NullString
	err := q.QueryRow("SELECT id, json_extract(payload, '$.answers') FROM events WHERE kind IN "+finishKinds+" AND "+eventTask+" = ? "+
		"AND (kind = ? OR json_extract(payload, '$.answers') IS NOT NULL) ORDER BY id DESC LIMIT 1", tid, ReadyKind).Scan(&id, &raw)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !raw.Valid {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var void bool
	if err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM events WHERE kind IN (?, 'reopen_task') AND "+eventTask+" = ? AND id > ? AND "+
		"((kind = 'reopen_task' AND COALESCE(json_extract(payload, '$.own_part_kept'), 0) = 0) OR json_extract(payload, '$.verdict') = ?))", VerdictKind, tid, id, VerdictRedo).Scan(&void); err != nil || void {
		return nil, err
	}
	var out []LineAnswer
	if err := json.Unmarshal([]byte(raw.String), &out); err != nil {
		return nil, fmt.Errorf("the answers of T%d's finish %d: %w", tid, id, err)
	}
	for i := range out {
		out[i].Task = tid
	}
	return out, nil
}

// LineState is how one done line stands: not_started, answered (with the answer that shows it) or open (every sub-task covering it is
// done and none answered it).
type LineState struct {
	State  string
	Answer *LineAnswer
}

// LineStates is how each of lines of story stands, by number, given its sub-tasks' covers now (CoversUnder). A line no sub-task covers
// is not started.
func LineStates(q Q, lines []TaskLine, covers []LineCover) (map[int64]LineState, error) {
	byLine := map[int64][]int64{}
	answers, done := map[int64]map[int64]LineAnswer{}, map[int64]bool{}
	for _, c := range covers {
		byLine[c.N] = append(byLine[c.N], c.Task)
		if _, read := answers[c.Task]; read {
			continue
		}
		as, err := TaskAnswers(q, c.Task)
		if err != nil {
			return nil, err
		}
		answers[c.Task] = map[int64]LineAnswer{}
		for _, a := range as {
			answers[c.Task][a.N] = a
		}
		var ended bool
		if err := q.QueryRow("SELECT done_evidence IS NOT NULL FROM tasks WHERE id = ?", c.Task).Scan(&ended); err != nil {
			return nil, err
		}
		done[c.Task] = ended
	}
	out := make(map[int64]LineState, len(lines))
	for _, l := range lines {
		s := LineState{State: LineNotStarted}
		allDone := len(byLine[l.N]) > 0
		for _, k := range byLine[l.N] {
			if a, ok := answers[k][l.N]; ok && s.Answer == nil {
				s = LineState{State: LineAnswered, Answer: &a}
			}
			allDone = allDone && done[k]
		}
		if s.Answer == nil && allDone {
			s.State = LineOpen
		}
		out[l.N] = s
	}
	return out, nil
}

// openLines are the numbers of story's done lines that are open now, by number.
func openLines(q Q, story int64) ([]int64, error) {
	lines, err := TaskLines(q, story)
	if err != nil || len(lines) == 0 {
		return nil, err
	}
	covers, err := CoversUnder(q, story)
	if err != nil {
		return nil, err
	}
	states, err := LineStates(q, lines, covers)
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, l := range lines {
		if states[l.N].State == LineOpen {
			out = append(out, l.N)
		}
	}
	return out, nil
}

// OpenLinesNote is what the message that gives story back to its holder, when its sub-task closed was its last open blocker, adds of the
// story's open lines; "" when closed is not its sub-task or no line is open.
func OpenLinesNote(q Q, story, closed int64) (string, error) {
	var parent sql.NullInt64
	if err := q.QueryRow("SELECT parent_task FROM tasks WHERE id = ?", closed).Scan(&parent); err != nil || parent.Int64 != story {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return "", err
	}
	open, err := openLines(q, story)
	if err != nil || len(open) == 0 {
		return "", err
	}
	ns := make([]string, len(open))
	for i, n := range open {
		ns[i] = strconv.FormatInt(n, 10)
	}
	if len(ns) == 1 {
		return fmt.Sprintf("\nT%d's done line %s is open: every sub-task covering it is done and none answered it", story, ns[0]), nil
	}
	return fmt.Sprintf("\nT%d's done lines %s are open: every sub-task covering them is done and none answered them", story, strings.Join(ns, ", ")), nil
}
