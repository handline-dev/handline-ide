package nodes

import (
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/internal/runner"
)

// A runner's heartbeat names who is connected to GitHub there, which a launch there reads; a removed person it names is one to drop there.
func TestARunnersHeartbeatNamesWhoIsConnectedToGitHubThere(t *testing.T) {
	r := registry(t)
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)",
		"INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Kim', 'member', 0, 1)",
		"INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'member', 0)"} {
		if _, err := r.DB.Exec(q); err != nil {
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
