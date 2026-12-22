package rulesfold

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
)

// By is who the fold's lessons are by.
const By = "rules_fold"

const (
	// MaxRules is the most rules a person keeps: past it the fold's least said go, as past the bytes of lessons.PersonCap.
	MaxRules = 80
	// Budget is the most bytes of items one step sends.
	Budget   = 45000
	maxText  = 120 // the prompt asks for 80
	maxQuote = 90  // the prompt asks for 60
)

var (
	//go:embed prompt.md
	promptText string
	//go:embed schema.json
	Schema string
)

// Model answers prompt with JSON that matches schema.
type Model func(ctx context.Context, prompt, schema string) ([]byte, error)

// Result is what one step did: the items it read, the rule set after them, the agents' new lessons, and whether it was written.
type Result struct {
	Items   int
	Rules   []Rule
	Review  []string
	Lessons []Lesson
	// Skipped are the agent lessons left out, each with why.
	Skipped []Lesson
	Next    Cursors
	Written bool
	// More is whether more was there to read than this step took.
	More bool
}

// kept is one of the person's rules now, and whether it is a person's: one a person or a Redo wrote, which the fold never drops.
type kept struct {
	Rule
	Text string // the lesson's text as stored
	keep bool
}

type outRule struct {
	Rule
	Merges []int64  `json:"merges"`
	Refs   []string `json:"refs"`
}

type foldAnswer struct {
	Rules       []outRule    `json:"rules"`
	Lessons     []outLesson  `json:"lessons"`
	RuleDrops   []ruleDrop   `json:"rule_drops"`
	LessonDrops []lessonDrop `json:"lesson_drops"`
}

// Step folds person's next batch of words into their rules and the lessons of the agents whose work they corrected: it reads past the
// cursors, asks model, validates the answer and, when write, writes the rules and lessons and moves the cursors in one transaction. A
// batch of only acks moves the cursors and asks nothing unless the rules need scope. When the rules, roster or cursors changed while the model answered (a Redo
// added a lesson), nothing is written: the next step reads the batch again. An agent lesson that does not validate, or no longer can be
// written (past the agent's cap, or merging a lesson gone meanwhile), is left out and the rest written.
func Step(ctx context.Context, d *sql.DB, person string, model Model, write bool) (Result, error) {
	return step(ctx, d, person, model, passOptions{write: write, ownerBatch: true, reviewOwner: true, now: time.Now()})
}

func step(ctx context.Context, d *sql.DB, person string, model Model, options passOptions) (Result, error) {
	input, err := readFoldInput(d, person, options)
	if err != nil || (!input.asksModel() && input.batch.Next == input.cursor) {
		return Result{Next: input.cursor}, err
	}
	res := Result{Items: len(input.batch.Items), Next: input.batch.Next, More: input.batch.Full}
	var out foldAnswer
	if input.asksModel() {
		out, err = readFoldAnswer(ctx, model, foldPrompt(input), input.agents)
		if err != nil {
			return res, err
		}
	}
	rules, plan, err := input.rules(out)
	if err != nil {
		return res, err
	}
	res.Rules = rules
	if len(plan) != 0 {
		raw, err := json.Marshal(plan)
		if err != nil {
			return res, err
		}
		res.Review = ReviewLines(string(raw))
	}
	res.Lessons, res.Skipped = checkLessons(out.Lessons, input.batch.Items, input.have, input.compact)
	if !options.write {
		return res, nil
	}
	drops, err := input.recheckLessonDrops(d, res.Lessons, out.LessonDrops)
	if err != nil {
		return res, err
	}
	err = inTx(d, func(tx *sql.Tx) error { return input.write(tx, &res, drops, plan) })
	res.Written = err == nil
	return res, err
}

func readFoldAnswer(ctx context.Context, model Model, prompt string, agents []lessons.RuleAgent) (foldAnswer, error) {
	raw, err := model(ctx, prompt, Schema)
	if err != nil {
		return foldAnswer{}, err
	}
	var answer foldAnswer
	if err := json.Unmarshal(raw, &answer); err != nil {
		return foldAnswer{}, fmt.Errorf("the model's answer: %w", err)
	}
	return answer, validateScopes(answer.Rules, agents)
}

// ErrMoved is a step whose rules or cursors changed while the model answered.
var ErrMoved = errors.New("the rules changed while the model read them; the next step reads the batch again")

func inTx(d *sql.DB, f func(*sql.Tx) error) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// keptRules are person's live lessons as rules, each marked keep when a person or a Redo wrote it or any lesson merged into it.
func keptRules(q db.Q, person string) ([]kept, error) {
	live, err := lessons.LiveLessons(q, person)
	if err != nil {
		return nil, err
	}
	out := make([]kept, 0, len(live))
	for _, l := range live {
		var others int
		err := q.QueryRow(`WITH RECURSIVE src(id) AS (SELECT ? UNION SELECT l.id FROM lessons l JOIN src ON l.merged_into = src.id)
			SELECT COUNT(*) FROM lessons WHERE id IN (SELECT id FROM src) AND created_by != ?`, l.ID, By).Scan(&others)
		if err != nil {
			return nil, err
		}
		out = append(out, kept{Rule: FromLesson(l), Text: l.Text, keep: others > 0})
	}
	return out, nil
}

func sameRules(a, b []kept) bool {
	return slices.EqualFunc(a, b, func(x, y kept) bool {
		return x.ID == y.ID && x.Text == y.Text && x.QuoteRef == y.QuoteRef && slices.Equal(x.For, y.For)
	})
}

// foldPrompt supplies the current rules, agent lessons, canon and new words to the fold.
func foldPrompt(input foldInput) string {
	type shown struct {
		Rule
		Keep bool `json:"keep,omitempty"`
	}
	rs := make([]shown, 0, len(input.before))
	for _, k := range input.before {
		rs = append(rs, shown{k.Rule, k.keep})
	}
	type lesson struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
	}
	ls := map[string][]lesson{}
	for a, have := range input.have {
		ls[a] = []lesson{}
		for _, l := range have {
			ls[a] = append(ls[a], lesson{l.ID, l.Text})
		}
	}
	r, _ := json.Marshal(rs)
	l, _ := json.Marshal(ls)
	it, _ := json.Marshal(input.batch.Items)
	roster, _ := json.Marshal(input.agents)
	canon, _ := json.Marshal(input.canon)
	due := make([]string, 0, len(input.compact))
	for _, agent := range input.agents {
		if _, ok := input.compact[agent.Key]; ok {
			due = append(due, agent.Key)
		}
	}
	compact, _ := json.Marshal(due)
	mode := ""
	if input.rescope {
		mode = "\nScope pass: return every existing rule with its new scope, including rules unchanged by ITEMS. If ITEMS is empty, only assign scopes.\n"
	}
	if !input.reviewOwner {
		mode += "\nKeep existing owner wording and return no owner merges or drops.\n"
	}
	return promptText + mode + "\nAGENTS:\n" + string(roster) + "\n\nRULES:\n" + string(r) + "\n\nLESSONS:\n" + string(l) +
		"\n\nCANON:\n" + string(canon) + "\n\nCOMPACT LESSONS FOR:\n" + string(compact) + "\n\nITEMS:\n" + string(it) + "\n"
}
