package nodes

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

// unsharedRegistry is n1, p1's machine shared with p3 only, with a session each for an agent of p2 (not allowed), p1 (its own person)
// and p3 (named), each working a task.
func unsharedRegistry(t *testing.T) *Registry {
	t.Helper()
	r := registry(t)
	r.Self = "m0"
	storetest.Exec(t, r.DB, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w/shop', 1)")
	for i, owner := range []string{"p2", "p1", "p3"} {
		id := i + 1
		storetest.Exec(t, r.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(?, 1, ?, ?, 0)", id, "agent"+owner, owner)
		storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'n1', ?, ?)", "a"+string(rune('0'+id)), "%"+string(rune('a'+i)), 10+id)
		storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(?, 'work', ?, 'p1', 1, 'p1', 1)", 10+id, "a"+string(rune('0'+id)))
		storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task, terminal) VALUES(?, 'RUNNING', 1, ?, ?)",
			"a"+string(rune('0'+id)), 10+id, term.RunnerHandle("n1", "%"+string(rune('a'+i))))
	}
	storetest.Exec(t, r.DB, "DELETE FROM node_sessions WHERE agent = 'bob'")
	r.ShareOf = func(string) (Share, error) {
		return Share{Mode: config.SharePeople, With: []string{"p3"}, Person: "p1"}, nil
	}
	return r
}

// Only a session whose person the machine's Share does not allow is read: not its own person's, not one it names.
func TestUnsharedOnReadsOnlyTheSessionsTheShareDoesNotAllow(t *testing.T) {
	r := unsharedRegistry(t)
	got, err := r.UnsharedOn("n1")
	want := Unshared{Agent: "a1", Person: "p2", Task: 11, Since: 11}
	if err != nil || len(got) != 1 || got[0].Agent != want.Agent || got[0].Person != want.Person || got[0].Task != want.Task || got[0].Since != want.Since {
		t.Fatalf("unshared %+v (%v)", got, err)
	}
	r.ShareOf = func(string) (Share, error) { return Share{Mode: config.ShareTeam, Person: "p1"}, nil }
	if got, err := r.UnsharedOn("n1"); err != nil || len(got) != 0 {
		t.Fatalf("shared with the team: %+v (%v)", got, err)
	}
	r.ShareOf = func(string) (Share, error) { return Share{Mode: config.ShareOff, Person: "p1"}, nil }
	if got, err := r.UnsharedOn("n1"); err != nil || len(got) != 2 {
		t.Fatalf("off keeps only its own person's: %+v (%v)", got, err)
	}
}

// Stopping takes the session back, clears its terminal, comments its task that a person moves it, and leaves the others; a session
// of an allowed person is refused and one already ended counts as taken.
func TestStopUnsharedTakesBackAndSaysAPersonMovesTheWork(t *testing.T) {
	r := unsharedRegistry(t)
	if _, err := r.StopUnshared("n1", []string{"a2"}); err == nil || !strings.Contains(err.Error(), "still shares") {
		t.Fatalf("an allowed session: %v", err)
	}
	got, err := r.StopUnshared("n1", []string{"a1", "a9"})
	if err != nil || len(got) != 1 || got[0].Agent != "a1" || got[0].Task != 11 {
		t.Fatalf("taken %+v (%v)", got, err)
	}
	want := "Taken back from box (it is no longer shared with the person it runs for); its work continues when a person moves it."
	if got[0].Comment != want {
		t.Fatalf("comment %q", got[0].Comment)
	}
	if on, _ := r.agentsOn("n1"); len(on) != 2 {
		t.Fatalf("left %v", on)
	}
	if h, _ := db.Terminal(r.DB, "a1"); h != "" {
		t.Fatalf("a1's terminal %q", h)
	}
	if h, _ := db.Terminal(r.DB, "a2"); h == "" {
		t.Fatal("a2's terminal was cleared")
	}
	if again, err := r.StopUnshared("n1", []string{"a1"}); err != nil || len(again) != 0 {
		t.Fatalf("already ended: %+v (%v)", again, err)
	}
	if r.fenced["a1"] {
		t.Fatal("a1 stays fenced")
	}
}
