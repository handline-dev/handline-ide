package rulesfold

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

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
	Dropped []Rule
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
	Rules   []outRule   `json:"rules"`
	Lessons []outLesson `json:"lessons"`
}

// Step folds person's next batch of words into their rules and the lessons of the agents whose work they corrected: it reads past the
// cursors, asks model, validates the answer and, when write, writes the rules and lessons and moves the cursors in one transaction. A
// batch of only acks moves the cursors and asks nothing unless the rules need scope. When the rules, roster or cursors changed while the model answered (a Redo
// added a lesson), nothing is written: the next step reads the batch again. An agent lesson that does not validate, or no longer can be
// written (past the agent's cap, or merging a lesson gone meanwhile), is left out and the rest written.
func Step(ctx context.Context, d *sql.DB, person string, model Model, write bool) (Result, error) {
	cur, err := ReadCursors(d, person)
	if err != nil {
		return Result{}, err
	}
	b, err := ReadBatch(d, person, cur, Budget)
	if err != nil {
		return Result{Next: cur}, err
	}
	agents, err := ruleAgents(d, person)
	if err != nil {
		return Result{}, err
	}
	rescope, err := lessons.RulesNeedScope(d, person, agents)
	if err != nil || (b.Next == cur && !rescope) {
		return Result{Next: cur}, err
	}
	before, err := keptRules(d, person)
	if err != nil {
		return Result{}, err
	}
	rescope = rescope || slices.ContainsFunc(before, func(rule kept) bool { return len(rule.For) == 0 })
	if err := withAgents(d, person, b.Items); err != nil {
		return Result{}, err
	}
	have, err := agentLessons(d, b.Items)
	if err != nil {
		return Result{}, err
	}
	res := Result{Items: len(b.Items), Next: b.Next, More: b.Full}
	ask := len(b.Items) != 0 || rescope
	var out foldAnswer
	if ask {
		out, err = readFoldAnswer(ctx, model, Prompt(before, have, b.Items, agents, rescope), agents)
		if err != nil {
			return res, err
		}
	}
	switch {
	case !ask:
		for _, k := range before {
			r := k.Rule
			r.stored, r.from = k.Text, []int64{k.ID}
			res.Rules = append(res.Rules, r)
		}
	case len(b.Items) == 0:
		res.Rules, err = rescopeRules(before, out.Rules)
	default:
		res.Rules, res.Dropped, err = check(person, before, out.Rules, b.Items, rescope)
		res.Lessons, res.Skipped = checkLessons(out.Lessons, b.Items, have)
	}
	if err != nil {
		return res, err
	}
	if !write {
		return res, nil
	}
	err = inTx(d, func(tx *sql.Tx) error {
		now, err := ReadCursors(tx, person)
		if err != nil {
			return err
		}
		again, err := keptRules(tx, person)
		if err != nil {
			return err
		}
		if now != cur || !sameRules(before, again) {
			return ErrMoved
		}
		if ask {
			current, err := ruleAgents(tx, person)
			if err != nil {
				return err
			}
			if !slices.Equal(agents, current) {
				return ErrMoved
			}
			if err := lessons.SetRuleRoster(tx, person, agents); err != nil {
				return err
			}
		}
		if err := apply(tx, person, res); err != nil {
			return err
		}
		var past []Lesson
		if res.Lessons, past, err = applyLessons(tx, res.Lessons); err != nil {
			return err
		}
		res.Skipped = append(res.Skipped, past...)
		return writeCursors(tx, person, b.Next)
	})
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

// Prompt is the model's input: the instructions, agents, rules kept so far, relevant agent lessons, and new items.
func Prompt(rules []kept, have map[string][]lessons.Lesson, items []Item, agents []lessons.RuleAgent, rescope bool) string {
	type shown struct {
		Rule
		Keep bool `json:"keep,omitempty"`
	}
	rs := make([]shown, 0, len(rules))
	for _, k := range rules {
		rs = append(rs, shown{k.Rule, k.keep})
	}
	type lesson struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
	}
	ls := map[string][]lesson{}
	for a, have := range have {
		ls[a] = []lesson{}
		for _, l := range have {
			ls[a] = append(ls[a], lesson{l.ID, l.Text})
		}
	}
	r, _ := json.Marshal(rs)
	l, _ := json.Marshal(ls)
	it, _ := json.Marshal(items)
	roster, _ := json.Marshal(agents)
	mode := ""
	if rescope {
		mode = "\nScope pass: return every existing rule with its new scope, including rules unchanged by ITEMS. If ITEMS is empty, only assign scopes.\n"
	}
	return promptText + mode + "\nAGENTS:\n" + string(roster) + "\n\nRULES:\n" + string(r) + "\n\nLESSONS:\n" + string(l) +
		"\n\nITEMS:\n" + string(it) + "\n"
}
