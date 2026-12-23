package proposalwrites

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/kit/actor"
)

func TestRuleCompactionCardIsReplacedAndOnlyApprovalApplies(t *testing.T) {
	r := newRig(t)
	person := actor.OwnerKey
	id, err := lessons.AddCitedLesson(r.db, person, "Use short labels.", 0, person, "")
	if err != nil {
		t.Fatal(err)
	}
	publish := func(after string) *Prop {
		t.Helper()
		plan, err := json.Marshal([]map[string]any{{
			"before": []map[string]any{{"id": id, "text": "Use short labels."}},
			"after":  map[string]any{"text": after, "for": []string{"all"}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if err := lessons.StageRuleReview(r.db, person, string(plan)); err != nil {
			t.Fatal(err)
		}
		if err := r.e.PublishRuleReviews(); err != nil {
			t.Fatal(err)
		}
		review, err := lessons.CurrentRuleReview(r.db, person)
		if err != nil {
			t.Fatal(err)
		}
		prop, err := r.e.load(review.ID)
		if err != nil || prop == nil {
			t.Fatalf("proposal did not publish: %v", err)
		}
		view := r.e.ProposalView(prop.id())
		diff, _ := view["diff"].(string)
		if view["subject"] != prop.subject() || !strings.Contains(diff, "Use short labels.") || !strings.Contains(diff, after) {
			t.Fatalf("proposal did not show what was approved: %+v", view)
		}
		return prop
	}
	first := publish("Use short labels everywhere.")
	accepted(t, r.decide(proposalNumber(first.id()), "reject", "", "deny"))
	if live, err := lessons.LiveLessons(r.db, person); err != nil || len(live) != 1 || live[0].ID != id {
		t.Fatalf("denial changed the rule: %+v, %v", live, err)
	}
	old := publish("Use short field labels.")
	if err := lessons.StageRuleReview(r.db, person, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.e.PublishRuleReviews(); err != nil {
		t.Fatal(err)
	}
	if view := r.e.ProposalView(old.id()); view["state"] != "withdrawn" {
		t.Fatalf("a fold with no changes left the old card open: %+v", view)
	}
	old = publish("Use short field labels.")
	next := publish("Keep field and button labels short.")
	if view := r.e.ProposalView(old.id()); view["state"] != "withdrawn" {
		t.Fatalf("superseded card: %+v", view)
	}
	if response := r.decide(proposalNumber(old.id()), "approve", old.subject(), "stale"); response["error"] == nil {
		t.Fatalf("superseded card accepted: %+v", response)
	}
	accepted(t, r.decide(proposalNumber(next.id()), "approve", next.subject(), "allow"))
	if live, err := lessons.LiveLessons(r.db, person); err != nil || len(live) != 1 ||
		!strings.HasPrefix(live[0].Text, "Keep field and button labels short.") {
		t.Fatalf("approval did not replace the rule: %+v, %v", live, err)
	}
}
