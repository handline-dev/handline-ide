package db

import (
	"database/sql"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
)

// The review levels: how many of an agent's finished tasks of one kind of work the founder looks at.
const (
	LevelEvery      = "every"        // each one is Ready for the founder (the default)
	LevelOneInTwo   = "one_in_two"   // one in two is; the others take an automatic OK
	LevelOneInThree = "one_in_three" // one in three is
	LevelOneInFive  = "one_in_five"  // one in five is
	LevelNever      = "never"        // none is, but for a finish that may not skip the founder
)

// Levels are the levels from the most looked at to the least.
var Levels = []string{LevelEvery, LevelOneInTwo, LevelOneInThree, LevelOneInFive, LevelNever}

// LevelEach is the n of "1 in n" for level: 1 for every, 0 for never.
func LevelEach(level string) int {
	return map[string]int{LevelEvery: 1, LevelOneInTwo: 2, LevelOneInThree: 3, LevelOneInFive: 5}[level]
}

// The kinds of work a task's changed files make it, each with its own level.
const (
	WorkContract = "contract" // contract and data: the contract, migrations, a store's schema; always every
	WorkScreen   = "screen"   // the apps and the app packages
	WorkDaemon   = "daemon"   // other code
	WorkDocs     = "docs"     // docs, markdown, or a change of only deletions
)

// Works are the kinds of work from the most looked at by default to the least.
var Works = []string{WorkContract, WorkScreen, WorkDaemon, WorkDocs}

// WorkOf is the kind of work a change to the file at p is.
func WorkOf(p string) string {
	switch top, _, _ := strings.Cut(p, "/"); {
	case top == "contract" || slices.Contains(strings.Split(path.Dir(p), "/"), "migrations") ||
		path.Ext(p) == ".sql" && strings.Contains(path.Base(p), "schema"):
		return WorkContract
	case top == "apps" || top == "packages":
		return WorkScreen
	case top == "docs" || path.Ext(p) == ".md":
		return WorkDocs
	}
	return WorkDaemon
}

// TestPath is whether the file at p is a test: under a test folder, or named as one (x_test.go, x.test.ts, x.spec.tsx).
func TestPath(p string) bool {
	for _, d := range strings.Split(path.Dir(p), "/") {
		if d == "test" || d == "tests" || d == "__tests__" || d == "testdata" {
			return true
		}
	}
	base := path.Base(p)
	return strings.HasSuffix(strings.TrimSuffix(base, path.Ext(base)), "_test") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.")
}

// WorksOf are the kinds of work a task that changed files is, in Works order: docs alone for only deletions outside contract and data,
// none for no files.
func WorksOf(files []gitrun.TaskFile) []string {
	seen := map[string]bool{}
	onlyDeleted := len(files) > 0
	for _, f := range files {
		seen[WorkOf(f.Path)] = true
		onlyDeleted = onlyDeleted && f.Deleted
	}
	if onlyDeleted && !seen[WorkContract] {
		return []string{WorkDocs}
	}
	var out []string
	for _, w := range Works {
		if seen[w] {
			out = append(out, w)
		}
	}
	return out
}

// AutoVerdictBy is who an automatic OK is by: no person, so the record leaves it out.
const AutoVerdictBy = "auto"

// LevelAt is an agent's review level at a kind of work now, the row that set it (0 for every by default) and the newest event then.
type LevelAt struct {
	Work  string
	Level string
	Row   int64
	After int64
}

// LevelAgent is the agent whose levels and record agent's work counts in: for a temp, the agent it was hired from; else agent.
func LevelAgent(q Q, agent string) (string, error) { return paths.KnowsAs(q, agent) }

// madeBy is the SQL condition that event r was made by an agent (?1 of the two ?) or one of its temps (the second ?).
const madeBy = "(r.agent = ? OR r.agent IN (SELECT 'a' || id FROM agents WHERE hired_from = ?))"

// ReviewLevel is agent's level at work under model (a temp's is its agent's, LevelAgent): every for contract, for no row, or for a row set
// under another model.
func ReviewLevel(q Q, agent, work, model string) (LevelAt, error) {
	l := LevelAt{Work: work, Level: LevelEvery}
	if work == WorkContract {
		return l, nil
	}
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return l, err
	}
	var rowModel string
	err = q.QueryRow("SELECT level, id, after_event, model FROM review_levels WHERE agent = ? AND work = ? ORDER BY id DESC LIMIT 1",
		agent, work).Scan(&l.Level, &l.Row, &l.After, &rowModel)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return LevelAt{Work: work, Level: LevelEvery}, nil
	case err == nil && rowModel != model:
		return LevelAt{Work: work, Level: LevelEvery}, nil
	}
	return l, err
}

// Strictest is the most looked-at of levels: a task of several kinds of work is looked at as the strictest of them asks; every for none.
func Strictest(levels []LevelAt) LevelAt {
	if len(levels) == 0 {
		return LevelAt{Level: LevelEvery}
	}
	return slices.MinFunc(levels, func(a, b LevelAt) int { return slices.Index(Levels, a.Level) - slices.Index(Levels, b.Level) })
}

// SetReviewLevel records agent's level (its agent's for a temp) at work while it runs model, by `by`, why (set or redo), on task when a
// Redo moved it (0 for none).
func SetReviewLevel(q Q, agent, work, model, level, by, why string, task int64) error {
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return err
	}
	var t any
	if task != 0 {
		t = task
	}
	_, err = q.Exec("INSERT INTO review_levels(agent, work, model, level, at, by, why, task, after_event) "+
		"VALUES(?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(id), 0) FROM events))", agent, work, model, level, Now(), by, why, t)
	return err
}

// LevelDown is the level one step less looked at, "" from never.
func LevelDown(level string) string {
	for i, l := range Levels {
		if l == level && i+1 < len(Levels) {
			return Levels[i+1]
		}
	}
	return ""
}

// Why a look is no first-look OK.
const (
	MissSendBack = "send_back" // the founder's first verdict was Send back
	MissComment  = "comment"   // the founder wrote on the task between its first Ready and his OK
	MissFix      = "fix"       // after his OK, a task was opened to serve his comment on it (task.new request)
	MissReplaced = "replaced"  // the Ready he approved replaced one he was looking at (ReadyReplaces)
)

// Look is one of an agent's tasks the founder gave a verdict on: why it was no OK at first ("" when it was), and when.
type Look struct {
	Task int64
	Miss string
	At   int64
}

// OKFirst is whether the founder approved it at once, asking for nothing.
func (k Look) OKFirst() bool { return k.Miss == "" }

// readyOf is the SQL condition that a Ready event r was made by agent or its temps (madeBy, two ?), running model (?), of work (?).
const readyOf = madeBy + " AND json_extract(r.payload, '$.model') = ? AND EXISTS (SELECT 1 FROM json_each(r.payload, '$.works') WHERE value = ?)"

// founderSpoke is whether a person commented on task ?1 between its first Ready and the verdict (event ?2), leaving out the comment the
// verdict was recorded from; read from the comments' comment_add events, so it is ordered with the Ready and the verdict.
const founderSpoke = "SELECT EXISTS (SELECT 1 FROM events WHERE kind = 'comment_add' AND " + eventTask + " = ?1 AND agent GLOB 'p[0-9]*' AND id < ?2 " +
	"AND id > (SELECT MIN(id) FROM events WHERE kind = ?3 AND " + eventTask + " = ?1) AND json_extract(payload, '$.comment') NOT IN (" +
	"SELECT COALESCE(json_extract(payload, '$.evidence'), 0) FROM events WHERE id = ?2 UNION SELECT COALESCE(json_extract(payload, '$.comment'), 0) FROM events WHERE id = ?2))"

// fixedLater is whether a task serving the founder's comment on task ?1 (task.new request) was opened after event ?2.
const fixedLater = "SELECT EXISTS (SELECT 1 FROM events WHERE kind = 'task_new' AND id > ?2 AND json_extract(payload, '$." + TaskServes + "') = ?1)"

// TaskServes is the task_new field naming the task whose founder comment the new task serves (task.new request).
const TaskServes = "serves"

// ReviewRecord is agent's looks at level l (ReviewLevel) while it or its temps run model, oldest first: each task made Ready of l's work
// whose first verdict by a person came after the level was set, and why it was no OK at first (Miss). Automatic OKs are no look.
func ReviewRecord(q Q, agent, model string, l LevelAt) ([]Look, error) {
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return nil, err
	}
	// Only tasks with a verdict after the level can hold a look, so the first verdicts are found among those. Whose look it is: who made the
	// Ready the verdict answered, since an OK hands the task on to its land_by agent.
	rows, err := q.Query("SELECT f.task, json_extract(e.payload, '$.verdict'), e.ts, e.id, COALESCE(json_extract(r.payload, '$."+ReadyReplaces+"'), 0) FROM events e JOIN ("+
		"SELECT "+eventTask+" AS task, MIN(id) AS first FROM events WHERE kind = ? AND agent != ? AND "+eventTask+" IN ("+
		"SELECT "+eventTask+" FROM events WHERE kind = ? AND id > ?) GROUP BY 1) f ON e.id = f.first "+
		"JOIN events r ON r.id = (SELECT id FROM events WHERE kind = ? AND "+eventTask+" = f.task AND id < f.first ORDER BY id DESC LIMIT 1) "+
		"WHERE f.first > ? AND "+readyOf+" ORDER BY e.id",
		VerdictKind, AutoVerdictBy, VerdictKind, l.After, ReadyKind, l.After, agent, agent, model, l.Work)
	if err != nil {
		return nil, err
	}
	var out []Look
	var verdicts []int64 // each look's verdict event
	var replaced []bool  // whether the Ready it answered replaced another
	for rows.Next() {
		var k Look
		var verdict string
		var id int64
		var replaces bool
		if err := rows.Scan(&k.Task, &verdict, &k.At, &id, &replaces); err != nil {
			rows.Close()
			return nil, err
		}
		if verdict != VerdictOK {
			k.Miss = MissSendBack
		}
		out, verdicts, replaced = append(out, k), append(verdicts, id), append(replaced, replaces)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i := range out {
		k := &out[i]
		if k.Miss != "" {
			continue
		}
		var spoke, fixed bool
		if err := q.QueryRow(founderSpoke, k.Task, verdicts[i], ReadyKind).Scan(&spoke); err != nil {
			return nil, err
		}
		if spoke {
			k.Miss = MissComment
			continue
		}
		if replaced[i] {
			k.Miss = MissReplaced
			continue
		}
		if err := q.QueryRow(fixedLater, k.Task, verdicts[i]).Scan(&fixed); err != nil {
			return nil, err
		}
		if fixed {
			k.Miss = MissFix
		}
	}
	return out, nil
}

// StepAfter is how many first-look OKs in a row at a level offer the founder the next level down.
const StepAfter = 10

// LearnedEnough is whether a record at l says the agent may be looked at less at l's work: not at never nor contract and data, and its
// last StepAfter looks all OK at first. ok is how many of its last StepAfter were.
func LearnedEnough(l LevelAt, record []Look) (yes bool, ok int) {
	for _, k := range record[max(0, len(record)-StepAfter):] {
		if k.OKFirst() {
			ok++
		}
	}
	return l.Level != LevelNever && l.Work != WorkContract && ok == StepAfter, ok
}

// AgentWorks are the kinds of work agent (its agent, for a temp) or its temps have finished a task of or it has a level at, in Works order.
func AgentWorks(q Q, agent string) ([]string, error) {
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query("SELECT j.value FROM events r, json_each(r.payload, '$.works') j WHERE r.kind = ? AND "+madeBy+
		" UNION SELECT work FROM review_levels WHERE agent = ?", ReadyKind, agent, agent, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		seen[w] = true
	}
	var out []string
	for _, w := range Works {
		if seen[w] {
			out = append(out, w)
		}
	}
	return out, rows.Err()
}
