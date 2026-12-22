package rulesfold

import (
	"maps"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
)

type foldInput struct {
	person      string
	cursor      Cursors
	batch       Batch
	rescope     bool
	firstReview bool
	before      []kept
	agents      []lessons.RuleAgent
	have        map[string][]lessons.Lesson
	compact     map[string][]lessons.Lesson
	canon       []canonLine
	now         time.Time
	reviewOwner bool
}

type passOptions struct {
	now                            time.Time
	write, ownerBatch, reviewOwner bool
}

func readFoldInput(q db.Q, person string, options passOptions) (foldInput, error) {
	input := foldInput{person: person, now: options.now, reviewOwner: options.reviewOwner}
	var err error
	input.cursor, err = ReadCursors(q, person)
	if err != nil {
		return input, err
	}
	input.batch.Next = input.cursor
	input.agents, err = ruleAgents(q, person)
	if err != nil {
		return input, err
	}
	input.compact, err = agentCompactions(q, input.agents, options.now)
	if err != nil {
		return input, err
	}
	if options.ownerBatch {
		if err := input.readOwner(q); err != nil {
			return input, err
		}
	}
	if input.batch.Next == input.cursor && !input.asksModel() {
		return input, nil
	}
	input.before, err = keptRules(q, person)
	if err != nil {
		return input, err
	}
	if options.ownerBatch {
		input.rescope = input.rescope || slices.ContainsFunc(input.before, func(rule kept) bool { return len(rule.For) == 0 })
	}
	input.have, err = agentLessons(q, input.batch.Items)
	if err != nil {
		return input, err
	}
	maps.Copy(input.have, input.compact)
	if input.asksModel() {
		input.canon, err = readCanon(q, input.agents)
	}
	return input, err
}

func (input *foldInput) readOwner(q db.Q) error {
	var err error
	input.batch, err = ReadBatch(q, input.person, input.cursor, Budget)
	if err != nil {
		return err
	}
	input.rescope, err = lessons.RulesNeedScope(q, input.person, input.agents)
	if err != nil {
		return err
	}
	if input.reviewOwner {
		input.firstReview, err = firstCanonReview(q, input.person, input.agents)
		if err != nil {
			return err
		}
	}
	return withAgents(q, input.person, input.batch.Items)
}

func firstCanonReview(q db.Q, person string, agents []lessons.RuleAgent) (bool, error) {
	if len(agents) == 0 {
		return false, nil
	}
	checked, err := db.Cursor(q, cursorName(person, sourceCanon))
	if err != nil || checked != 0 {
		return false, err
	}
	live, err := lessons.LiveLessons(q, person)
	return len(live) != 0, err
}

func (input foldInput) asksModel() bool {
	return input.ownerPass() || len(input.compact) != 0
}

func (input foldInput) ownerPass() bool {
	return len(input.batch.Items) != 0 || input.rescope || input.firstReview
}

func (input foldInput) rules(out foldAnswer) ([]Rule, reviewPlan, error) {
	switch {
	case len(input.batch.Items) != 0:
		candidates, err := check(input.before, out.Rules, input.batch.Items, input.rescope)
		if err != nil {
			return nil, nil, err
		}
		immediate, proposed := partitionReview(input.before, candidates)
		if input.reviewOwner {
			proposed = reviewDrops(proposed, out.RuleDrops, immediate, input.canon, input.agents)
		} else {
			proposed = nil
		}
		rules, err := fit(input.person, immediate)
		return rules, proposed, err
	case input.rescope:
		rules, err := rescopeRules(input.before, out.Rules)
		if err != nil {
			return nil, nil, err
		}
		if input.reviewOwner {
			return rules, reviewDrops(nil, out.RuleDrops, rules, input.canon, input.agents), nil
		}
		return rules, nil, nil
	default:
		rules := existingRules(input.before)
		if !input.firstReview {
			return rules, nil, nil
		}
		return rules, reviewDrops(nil, out.RuleDrops, rules, input.canon, input.agents), nil
	}
}

func (input foldInput) verify(q db.Q) error {
	cursor, err := ReadCursors(q, input.person)
	if err != nil {
		return err
	}
	again, err := keptRules(q, input.person)
	if err != nil {
		return err
	}
	if cursor != input.cursor || !sameRules(input.before, again) {
		return ErrMoved
	}
	agents, err := ruleAgents(q, input.person)
	if err != nil {
		return err
	}
	if !slices.Equal(input.agents, agents) {
		return ErrMoved
	}
	for agent, seen := range input.compact {
		current, err := lessons.LiveLessons(q, agent)
		if err != nil {
			return err
		}
		if !slices.EqualFunc(seen, current, func(before, after lessons.Lesson) bool { return before.ID == after.ID }) {
			return ErrMoved
		}
	}
	return nil
}

func (input foldInput) write(q db.Q, res *Result, drops []lessonDrop, plan reviewPlan) error {
	if err := input.verify(q); err != nil {
		return err
	}
	if input.ownerPass() {
		if err := input.writeOwner(q, *res, plan); err != nil {
			return err
		}
	}
	for _, drop := range drops {
		if _, err := lessons.RemoveLesson(q, drop.ID, By); err != nil {
			return err
		}
	}
	written, skipped, err := applyLessons(q, res.Lessons)
	if err != nil {
		return err
	}
	res.Lessons = written
	res.Skipped = append(res.Skipped, skipped...)
	if err := input.markCompacted(q); err != nil {
		return err
	}
	if input.ownerPass() || input.batch.Next != input.cursor {
		return writeCursors(q, input.person, input.batch.Next)
	}
	return nil
}

func (input foldInput) writeOwner(q db.Q, res Result, plan reviewPlan) error {
	if err := lessons.SetRuleRoster(q, input.person, input.agents); err != nil {
		return err
	}
	if err := apply(q, input.person, res); err != nil || !input.reviewOwner {
		return err
	}
	if err := stageReview(q, input.person, plan); err != nil {
		return err
	}
	return db.SetCursor(q, cursorName(input.person, sourceCanon), 1)
}

func (input foldInput) recheckLessonDrops(q db.Q, revisions []Lesson, requested []lessonDrop) ([]lessonDrop, error) {
	drops := allowedLessonDrops(requested, input.compact, revisions, input.canon)
	if len(drops) == 0 {
		return nil, nil
	}
	current, err := readCanon(q, input.agents)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(drops, func(drop lessonDrop) bool {
		text := input.canon[drop.Line-1].Text
		return !slices.ContainsFunc(current, func(line canonLine) bool {
			return line.Text == text && slices.Contains(line.For, drop.Agent)
		})
	}), nil
}

func (input foldInput) markCompacted(q db.Q) error {
	for agent := range input.compact {
		live, err := lessons.LiveLessons(q, agent)
		if err != nil {
			return err
		}
		if err := lessons.MarkCompacted(q, agent, live, input.now); err != nil {
			return err
		}
	}
	return nil
}
