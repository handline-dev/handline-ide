package proposalwrites

import (
	"errors"
	"time"

	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

// PublishRuleReviews presents the latest committed review plans as ordinary proposals. Retrying publication retains the existing card.
func (e *Env) PublishRuleReviews() error {
	heldMu.Lock()
	defer heldMu.Unlock()
	reviews, err := lessons.RuleReviews(e.DB)
	if err != nil || len(reviews) == 0 {
		return err
	}
	props := e.listing()
	for _, review := range reviews {
		if err := e.publishRuleReview(review, props); err != nil {
			return err
		}
	}
	return nil
}

func (e *Env) publishRuleReview(review lessons.RuleReview, props []*Prop) error {
	current := false
	for _, prop := range props {
		if prop.kind() != rulesfold.ReviewKind || prop.str("agent") != review.Person {
			continue
		}
		if prop.id() == review.ID {
			current = true
			continue
		}
		if state := prop.str("state"); state == "proposed" || state == "approved" {
			prop.set("state", "withdrawn")
			prop.set("decided", time.Now().Unix())
			if err := e.save(prop); err != nil {
				return err
			}
		}
	}
	if current || review.Applied || review.Plan == "" {
		return nil
	}
	prop := &Prop{}
	prop.set("id", review.ID)
	prop.set("kind", rulesfold.ReviewKind)
	prop.set("agent", review.Person)
	prop.set("state", "proposed")
	prop.set("created", review.CreatedAt)
	prop.set("set.compaction", review.Plan)
	return e.save(prop)
}

func (e *Env) applyRuleReview(prop *Prop, note string) (bool, string, error) {
	const tellAgents = false
	err := rulesfold.ApplyRuleReview(e.DB, prop.str("agent"), prop.id(), prop.str("set.compaction"))
	switch {
	case errors.Is(err, rulesfold.ErrReviewChanged), errors.Is(err, lessons.ErrLessonsFull):
		const applied = false
		return e.record(prop, applied, err.Error(), note, tellAgents)
	case err != nil:
		return false, "", err
	default:
		const applied = true
		return e.record(prop, applied, "Preferences updated.", note, tellAgents)
	}
}
