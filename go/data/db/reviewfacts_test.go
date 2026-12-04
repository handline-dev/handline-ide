package db

import (
	"slices"
	"testing"
)

// The facts read for every agent at once answer what AgentWorks and ReviewLevel answer for each: a temp's finish counts for its agent, a
// level is its newest row under the model now, contract is always every.
func TestReviewFactsAnswerAsThePerAgentReads(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '', 0); " +
		"INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(7, 1, 'a1-2', 'p1', 0, 'a1')"); err != nil {
		t.Fatal(err)
	}
	readyAs(t, q, "a1", "m1", WorkScreen)
	readyAs(t, q, "a7", "m1", WorkDaemon)
	readyAs(t, q, "a2", "m1", WorkDocs, WorkContract)
	for _, l := range [][3]string{{"a1", WorkScreen, LevelOneInTwo}, {"a1", WorkScreen, LevelNever}, {"a1", WorkContract, LevelNever},
		{"a3", WorkDocs, LevelOneInFive}} {
		if err := SetReviewLevel(q, l[0], l[1], "m1", l[2], "p1", "set", 0); err != nil {
			t.Fatal(err)
		}
	}
	f, err := ReadReviewFacts(q)
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"a1", "a7", "a2", "a3", "a4"} {
		want, err := AgentWorks(q, agent)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Works(agent); !slices.Equal(got, want) || len(want) == 0 && agent != "a4" {
			t.Errorf("%s works %v, want %v", agent, got, want)
		}
		for _, w := range Works {
			for _, model := range []string{"m1", "m2"} {
				want, err := ReviewLevel(q, agent, w, model)
				if err != nil {
					t.Fatal(err)
				}
				if got := f.Level(agent, w, model); got != want {
					t.Errorf("%s %s %s: %+v, want %+v", agent, w, model, got, want)
				}
			}
		}
	}
	if l := f.Level("a7", WorkScreen, "m1"); l.Level != LevelNever {
		t.Errorf("a temp's level is its agent's: %+v", l)
	}
}
