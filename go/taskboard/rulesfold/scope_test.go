package rulesfold

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/kit/storetest"
)

func TestTheFoldScopesAllRulesWithoutNewItems(t *testing.T) {
	d := board(t)
	storetest.Exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'Test', '', 0)")
	storetest.Exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'builder', 'p1', 0)")
	setRole := func(role string) {
		t.Helper()
		if _, err := db.SetInstruction(d, "a1", db.PartRole, role, person, person, 0); err != nil {
			t.Fatal(err)
		}
	}
	setRole("Builds screens.")
	first, err := lessons.AddCitedLesson(d, person, "Use short labels.", 0, person, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := lessons.AddCitedLesson(d, person, "Explain the change.", 0, person, "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	wantDue := func(want bool) {
		t.Helper()
		if due, err := Due(d, person, now); err != nil || due != want {
			t.Fatalf("Due = %v, %v, want %v", due, err, want)
		}
	}
	wantDue(true)
	specific := rule(first, "Use short labels.", 1, "", "")
	specific["for"] = []string{"a1"}
	general := rule(second, "Explain the change.", 1, "", "")
	a := &answer{rules: []map[string]any{specific}}
	const write = true
	if res, err := Step(context.Background(), d, person, a.model, write); err == nil || res.Written {
		t.Fatalf("partial scope pass wrote: %+v, %v", res, err)
	}
	wantDue(true)
	a.rules = append(a.rules, general)
	if res, err := Step(context.Background(), d, person, a.model, write); err != nil || !res.Written || res.Items != 0 || res.Next != (Cursors{}) {
		t.Fatalf("scope pass: %+v, %v", res, err)
	}
	if !strings.Contains(a.asked[1], "AGENTS:\n"+`[{"key":"a1","name":"builder","role":"Builds screens."}]`) {
		t.Fatalf("roster missing from prompt: %s", a.asked[1])
	}
	lessons := live(t, d)
	if len(lessons) != 2 || lessons[0].ID != first || !slices.Equal(lessons[0].For, []string{"a1"}) ||
		lessons[1].ID != second || !slices.Equal(lessons[1].For, []string{"all"}) {
		t.Fatalf("scoped rules: %+v", lessons)
	}
	now = time.Now()
	wantDue(false)

	setRole("Builds services.")
	wantDue(false)
	now = now.Add(Every)
	wantDue(true)
	a.during = func() { setRole("Reviews building plans.") }
	specific["for"] = []string{"all"}
	if res, err := Step(context.Background(), d, person, a.model, write); !errors.Is(err, ErrMoved) || res.Written {
		t.Fatalf("a roster change during a scope pass wrote: %+v, %v", res, err)
	}
	if lessons := live(t, d); !slices.Equal(lessons[0].For, []string{"a1"}) {
		t.Fatalf("scope changed during a failed pass: %+v", lessons)
	}
	wantDue(true)
	a.during = nil
	if res, err := Step(context.Background(), d, person, a.model, write); err != nil || !res.Written || res.Items != 0 {
		t.Fatalf("retry: %+v, %v", res, err)
	}
	wantDue(false)
}

func TestRuleScopesUseAgentKeysOrAll(t *testing.T) {
	agents := []lessons.RuleAgent{{Key: "a1", Name: "builder"}, {Key: "a2", Name: "reviewer"}}
	for _, scope := range [][]string{nil, {"builder"}, {"a3"}, {"all", "a1"}, {"a1", "a1"}} {
		if err := validateScopes([]outRule{{Rule: Rule{For: scope}}}, agents); err == nil {
			t.Errorf("accepted invalid scope %q", scope)
		}
	}
	for _, scope := range [][]string{{"all"}, {"a2", "a1"}} {
		if err := validateScopes([]outRule{{Rule: Rule{For: scope}}}, agents); err != nil {
			t.Errorf("rejected scope %q: %v", scope, err)
		}
	}
}
