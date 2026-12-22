package rulesfold

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
)

// ReviewKind uses the regular proposal card and its owner's recorded decision.
const ReviewKind = "preferences"

type ruleDrop struct {
	ID   int64 `json:"id"`
	Line int   `json:"line"`
}

type ruleBefore struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

type ruleChange struct {
	Before []ruleBefore `json:"before"`
	After  *Rule        `json:"after,omitempty"`
	Canon  *canonLine   `json:"canon,omitempty"`
	Task   int64        `json:"task,omitempty"`
}

type reviewPlan []ruleChange

// ReviewLines returns what allowing this proposal changes, with one line per rule removed or replaced.
func ReviewLines(payload string) []string {
	var plan reviewPlan
	if err := json.Unmarshal([]byte(payload), &plan); err != nil {
		return nil
	}
	var lines []string
	for _, change := range plan {
		for _, before := range change.Before {
			switch {
			case change.After != nil:
				lines = append(lines, fmt.Sprintf("Replace %q with %q", before.Text, change.After.Text))
			case change.Canon != nil:
				lines = append(lines, fmt.Sprintf("Remove %q because %s says %q", before.Text, change.Canon.Source, change.Canon.Text))
			}
		}
	}
	return lines
}

func existingRules(before []kept) []Rule {
	rules := make([]Rule, 0, len(before))
	for _, kept := range before {
		rule := kept.Rule
		rule.stored, rule.from = kept.Text, []int64{kept.ID}
		rules = append(rules, rule)
	}
	return rules
}

func partitionReview(before []kept, candidates []Rule) ([]Rule, reviewPlan) {
	old := map[int64]Rule{}
	for _, rule := range existingRules(before) {
		old[rule.ID] = rule
	}
	var immediate []Rule
	var review reviewPlan
	for _, rule := range candidates {
		if len(rule.from) == 0 || (len(rule.from) == 1 && old[rule.from[0]].Text == rule.Text) {
			immediate = append(immediate, rule)
			continue
		}
		change := ruleChange{After: &rule, Task: rule.Task}
		for _, id := range rule.from {
			was := old[id]
			if len(rule.from) == 1 {
				was.For = rule.For
			}
			immediate = append(immediate, was)
			change.Before = append(change.Before, ruleBefore{ID: id, Text: was.Text})
			rule.Count -= was.Count // only new mentions; approval adds the counts then in force
		}
		review = append(review, change)
	}
	return immediate, review
}

func reviewDrops(plan reviewPlan, drops []ruleDrop, rules []Rule, canon []canonLine, agents []lessons.RuleAgent) reviewPlan {
	claimed := map[int64]bool{}
	for _, change := range plan {
		for _, before := range change.Before {
			claimed[before.ID] = true
		}
	}
	for _, drop := range drops {
		if claimed[drop.ID] || drop.Line < 1 || drop.Line > len(canon) {
			continue
		}
		line := canon[drop.Line-1]
		for _, rule := range rules {
			if rule.ID == drop.ID && drop.ID != 0 && coveredBy(line, rule.For, agents) {
				plan = append(plan, ruleChange{Before: []ruleBefore{{ID: rule.ID, Text: rule.Text}}, Canon: &line})
				claimed[drop.ID] = true
				break
			}
		}
	}
	return plan
}

func stageReview(q db.Q, person string, plan reviewPlan) error {
	if len(plan) == 0 {
		return lessons.StageRuleReview(q, person, "")
	}
	payload, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	return lessons.StageRuleReview(q, person, string(payload))
}

// ErrReviewChanged means the pending review or one of the rules it described is no longer current.
var ErrReviewChanged = errors.New("the preferences changed since this proposal was made")

// ApplyRuleReview applies exactly the queued plan in the approved proposal, after the proposal writer verifies the recorded approval.
func ApplyRuleReview(d *sql.DB, person, id, payload string) error {
	var plan reviewPlan
	if err := json.Unmarshal([]byte(payload), &plan); err != nil || len(plan) == 0 {
		return ErrReviewChanged
	}
	agents, err := ruleAgents(d, person)
	if err != nil {
		return err
	}
	var canon []canonLine
	if slices.ContainsFunc(plan, func(change ruleChange) bool { return change.Canon != nil }) {
		canon, err = readCanon(d, agents)
		if err != nil {
			return err
		}
	}
	return inTx(d, func(tx *sql.Tx) error {
		current, err := lessons.CurrentRuleReview(tx, person)
		if err != nil {
			return err
		}
		if current.ID != id || current.Plan != payload {
			return ErrReviewChanged
		}
		if current.Applied {
			return nil
		}
		if err := applyReviewedChanges(tx, person, plan, agents, canon); err != nil {
			return err
		}
		return lessons.MarkReviewApplied(tx, current)
	})
}

func applyReviewedChanges(q db.Q, person string, plan reviewPlan, agents []lessons.RuleAgent, canon []canonLine) error {
	current, err := ruleAgents(q, person)
	if err != nil {
		return err
	}
	if !slices.Equal(agents, current) {
		return ErrReviewChanged
	}
	live, err := lessons.LiveLessons(q, person)
	if err != nil {
		return err
	}
	var revisions []lessons.Revision
	claimed := map[int64]bool{}
	for _, change := range plan {
		from, err := reviewedSources(q, change.Before, live, claimed)
		if err != nil {
			return err
		}
		switch {
		case change.After != nil:
			after := *change.After
			after.Task = change.Task
			revision, err := reviewedRevision(after, from, agents)
			if err != nil {
				return err
			}
			revisions = append(revisions, revision)
		case change.Canon != nil && len(from) == 1:
			rule := from[0]
			if !slices.ContainsFunc(canon, func(line canonLine) bool {
				return line.Text == change.Canon.Text && coveredBy(line, rule.For, agents)
			}) {
				return ErrReviewChanged
			}
			if _, err := lessons.RemoveLesson(q, rule.ID, By); err != nil {
				return err
			}
		default:
			return ErrReviewChanged
		}
	}
	return lessons.ReviseLessons(q, person, revisions, By)
}

func reviewedSources(q db.Q, before []ruleBefore, live []lessons.Lesson, claimed map[int64]bool) ([]Rule, error) {
	var from []Rule
	for _, old := range before {
		id, err := lessons.LiveSuccessor(q, old.ID)
		if err != nil {
			return nil, err
		}
		index := slices.IndexFunc(live, func(lesson lessons.Lesson) bool { return lesson.ID == id })
		if index < 0 || claimed[id] {
			return nil, ErrReviewChanged
		}
		rule := FromLesson(live[index])
		if rule.Text != old.Text {
			return nil, ErrReviewChanged
		}
		claimed[id] = true
		from = append(from, rule)
	}
	return from, nil
}

func reviewedRevision(after Rule, from []Rule, agents []lessons.RuleAgent) (lessons.Revision, error) {
	if len(from) == 0 || strings.TrimSpace(after.Text) == "" {
		return lessons.Revision{}, ErrReviewChanged
	}
	for _, old := range from {
		after.from = append(after.from, old.ID)
		after.Count += old.Count
		if after.Task == 0 && old.QuoteRef == after.QuoteRef {
			after.Task = old.Task
		}
	}
	if err := validateScopes([]outRule{{Rule: after}}, agents); err != nil {
		return lessons.Revision{}, ErrReviewChanged
	}
	return after.revision(), nil
}
