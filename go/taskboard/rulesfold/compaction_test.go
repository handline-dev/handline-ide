package rulesfold

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

type canonProject struct{ gitrun.Local }

func (canonProject) Git(_ string, _ time.Duration, args ...string) gitrun.Result {
	switch strings.Join(args, " ") {
	case "symbolic-ref -q refs/remotes/origin/HEAD":
		return gitrun.Result{Stdout: "refs/remotes/origin/main\n"}
	case "rev-parse -q --verify refs/remotes/origin/main^{commit}",
		"rev-parse --verify --quiet refs/remotes/origin/main^{commit}":
		return gitrun.Result{}
	case "show refs/remotes/origin/main:AGENTS.md":
		return gitrun.Result{Stdout: "Instructions from main.\n"}
	default:
		return gitrun.Result{RC: 1}
	}
}

func TestCanonReadsProjectInstructionsOnMain(t *testing.T) {
	t.Cleanup(gitrun.Place(func(string) (gitrun.Machine, error) { return canonProject{}, nil }))
	if got := mainAgentsFile(t.TempDir()); got != "Instructions from main.\n" {
		t.Fatalf("project instructions: %q", got)
	}
}

func TestFoldStagesCoveredRulesAndPreservesPartialOverlap(t *testing.T) {
	d := board(t)
	storetest.Exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'Project', '', 0)")
	storetest.Exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'builder', 'p1', 0), (2, 1, 'reviewer', 'p1', 0)")
	const shared = "Include the reason for a change."
	if _, err := db.SetInstruction(d, "w1", db.PartRules, shared, person, person, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetInstruction(d, "a2", db.PartBase, "Run focused tests.", person, person, 0); err != nil {
		t.Fatal(err)
	}
	full, err := lessons.AddCitedLesson(d, person, "Include the reason for a change.", 0, person, "")
	if err != nil {
		t.Fatal(err)
	}
	partial, err := lessons.AddCitedLesson(d, person, "Run only touched tests until review, then run the full suite.", 0, person, "")
	if err != nil {
		t.Fatal(err)
	}
	local, err := lessons.AddCitedLesson(d, person, "Run focused tests.", 0, person, "")
	if err != nil {
		t.Fatal(err)
	}
	model := func(_ context.Context, prompt, _ string) ([]byte, error) {
		for _, want := range []string{"CANON:", shared, "Partial overlap never warrants dropping", "Run focused tests."} {
			if !strings.Contains(prompt, want) {
				t.Errorf("missing %q from the fold prompt", want)
			}
		}
		return json.Marshal(map[string]any{
			"rules": []map[string]any{
				rule(full, shared, 1, "", ""),
				rule(partial, "Run only touched tests until review, then run the full suite.", 1, "", ""),
				rule(local, "Run focused tests.", 1, "", ""),
			},
			"rule_drops": []ruleDrop{{ID: full, Line: 1}, {ID: local, Line: 2}},
		})
	}
	const write = true
	res, err := Step(context.Background(), d, person, model, write)
	if err != nil || !res.Written || len(res.Review) != 1 || !strings.Contains(res.Review[0], shared) {
		t.Fatalf("review: %+v, %v", res, err)
	}
	review, err := lessons.CurrentRuleReview(d, person)
	if err != nil || review.ID == "" || review.Applied {
		t.Fatalf("queued review: %+v, %v", review, err)
	}
	if got := live(t, d); len(got) != 3 {
		t.Fatalf("rules changed before owner approval: %+v", got)
	}
	if err := ApplyRuleReview(d, person, review.ID, review.Plan); err != nil {
		t.Fatal(err)
	}
	if got := live(t, d); len(got) != 2 || got[0].ID != partial || got[1].ID != local {
		t.Fatalf("partial or out-of-scope rule removed: %+v", got)
	}
}

func TestDailyLessonPassMergesAndDropsWithoutOwnerItems(t *testing.T) {
	d := board(t)
	storetest.Exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'Project', '', 0)")
	storetest.Exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'builder', 'p1', 0)")
	const agent = "a1"
	if _, err := db.SetInstruction(d, agent, db.PartBase, "Run touched tests.", person, person, 0); err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, 3)
	for _, text := range []string{"Check both themes.", "Verify light and dark mode.", "Run touched tests."} {
		id, err := lessons.AddCitedLesson(d, agent, text, 0, agent, "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	now := time.Now()
	asked := 0
	daily := &Daily{DB: d, Now: func() time.Time { return now }, Log: func(string, ...any) {},
		Model: func(string) (Model, bool) {
			return func(_ context.Context, prompt, _ string) ([]byte, error) {
				asked++
				if !strings.Contains(prompt, "COMPACT LESSONS FOR:\n[\"a1\"]") {
					t.Error("the agent due for compaction is missing")
				}
				return json.Marshal(foldAnswer{
					Lessons:     []outLesson{{Agent: agent, Text: "Check light and dark themes.", Merges: ids[:2]}},
					LessonDrops: []lessonDrop{{Agent: agent, ruleDrop: ruleDrop{ID: ids[2], Line: 1}}},
				})
			}, true
		}}
	daily.run(context.Background(), person)
	daily.run(context.Background(), person)
	got := firstAgentLessons(t, d)
	if asked != 1 || len(got) != 1 || got[0].Text != "Check light and dark themes." {
		t.Fatalf("daily pass asked %d times and left %+v", asked, got)
	}
	var merged, removed int
	if err := d.QueryRow("SELECT COUNT(*), COUNT(merged_into) FROM lessons WHERE agent = ? AND removed_at IS NOT NULL", agent).
		Scan(&removed, &merged); err != nil || removed != 3 || merged != 2 {
		t.Fatalf("lesson history: %d removed, %d merged, %v", removed, merged, err)
	}
	if _, err := lessons.AddCitedLesson(d, agent, "Use small fixtures.", 0, agent, ""); err != nil {
		t.Fatal(err)
	}
	if due, err := Due(d, person, now); err != nil || due {
		t.Fatalf("a new lesson triggered a second pass that day: %v, %v", due, err)
	}
	if due, err := Due(d, person, now.Add(Every)); err != nil || !due {
		t.Fatalf("changed lessons did not trigger the next daily pass: %v, %v", due, err)
	}
}
