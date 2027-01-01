package nodes

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
)

// A runner's heartbeat names who is connected to GitHub there, which a launch there reads; a removed person it names is one to drop there.
func TestARunnersHeartbeatNamesWhoIsConnectedToGitHubThere(t *testing.T) {
	r := registry(t)
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)",
		"INSERT INTO people(id, display_name, role, created_at, removed_at, join_state) VALUES(2, 'Kim', 'member', 0, 1, 'removing')",
		"INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'member', 0)"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	b := runner.Beat{GitHub: []runner.BeatGitHub{{Person: "p2", Who: github.Who{ID: 42, Login: "kim-gh"}},
		{Person: "p3", Who: github.Who{ID: 43, Login: "lee-gh"}}, {Person: "a5"}}}
	r.Hear("n1", b, time.Now())
	if got := r.GitHub("n1"); got["p3"].Login != "lee-gh" || got["p2"].ID != 42 {
		t.Fatalf("connected on n1: %v", got)
	}
	if got := r.removedIn(b); !slices.Equal(got, []string{"p2"}) {
		t.Fatalf("to drop: %v", got)
	}
	if got := r.GitHub("n9"); len(got) != 0 {
		t.Fatalf("a runner never heard: %v", got)
	}
}

// A disconnect on a runner that is offline, or whose link is gone while its last heartbeat is recent, is refused with a plain reason
// and the connection stays listed; one dropped there is gone from the list at once, the others kept.
func TestAConnectionDroppedOnARunnerIsNotListedThere(t *testing.T) {
	r := registry(t)
	refused := func(when, want string) {
		t.Helper()
		no, ok := errors.AsType[*ghlogin.Refusal](GitHubLogins{R: r}.Drop("n1", "p2"))
		if !ok || !strings.Contains(no.Reason, want) {
			t.Fatalf("%s: %v", when, no)
		}
	}
	refused("never heard", "is offline")
	r.Hear("n1", runner.Beat{GitHub: []runner.BeatGitHub{{Person: "p2", Who: github.Who{ID: 42, Login: "kim-gh"}},
		{Person: "p3", Who: github.Who{ID: 43, Login: "lee-gh"}}}}, time.Now())
	refused("not linked", "did not answer")
	if got := r.GitHub("n1"); len(got) != 2 {
		t.Fatalf("after a refused drop: %v", got)
	}
	told := 0
	r.GitHubChanged = func() { told++ }
	r.githubGone("n1", "p2")
	if got := r.GitHub("n1"); len(got) != 1 || got["p3"].Login != "lee-gh" || told != 1 {
		t.Fatalf("after the drop: %v, told %d", got, told)
	}
}

// The author a runner's heartbeat carries is kept for the person whose machine it is, the last told winning, and a heartbeat with none
// leaves the kept one.
func TestARunnersHeartbeatAuthorIsKeptForItsPerson(t *testing.T) {
	r := registry(t)
	if _, err := r.DB.Exec("INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0), (2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DB.Exec("INSERT INTO nodes(id, joined_at, person) VALUES('kims', 1, 2)"); err != nil {
		t.Fatal(err)
	}
	author := func() string {
		name, email, ok, err := db.PersonAuthor(r.DB, "p2")
		if err != nil || !ok {
			return ""
		}
		return name + " <" + email + ">"
	}
	r.Hear("kims", runner.Beat{}, time.Now())
	if got := author(); got != "" {
		t.Fatalf("no author told: %q", got)
	}
	r.Hear("kims", runner.Beat{Author: &runner.BeatAuthor{Name: "Kim", Email: "kim@example.com"}}, time.Now())
	r.Hear("kims", runner.Beat{}, time.Now())
	if got := author(); got != "Kim <kim@example.com>" {
		t.Fatalf("kept: %q", got)
	}
	r.Hear("kims", runner.Beat{Author: &runner.BeatAuthor{Name: "Kim L", Email: "kim@example.org"}}, time.Now())
	if got := author(); got != "Kim L <kim@example.org>" {
		t.Fatalf("last told: %q", got)
	}
}
