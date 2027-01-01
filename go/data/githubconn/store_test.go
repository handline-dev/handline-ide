package githubconn

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/kit/storetest"
)

func TestLoginIdentityIsKeptAndNeverReused(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	first, err := Begin(q, "p1", "node", 10)
	if err != nil || first.Last != 1 || first.Attempt == "" {
		t.Fatalf("first %+v %v", first, err)
	}
	if _, err := Begin(q, "p1", "other-node", 11); err == nil {
		t.Fatal("two devices began logins for one person")
	}
	if _, err := Apply(q, "p1", "node", Event{Kind: Cancel, Attempt: first.Attempt}); err != nil {
		t.Fatal(err)
	}
	second, err := Begin(q, "p1", "node", 20)
	if err != nil || second.Last != 2 || second.Attempt == first.Attempt {
		t.Fatalf("second %+v %v", second, err)
	}
	if _, err := Apply(q, "p1", "node", Event{Kind: Cancel, Attempt: first.Attempt}); err == nil {
		t.Fatal("an old cancel cleared a newer attempt")
	}
	reloaded, err := Get(q, "p1", "node")
	if err != nil || reloaded != second {
		t.Fatalf("reloaded %+v %v", reloaded, err)
	}
}

func TestDisconnectedReplacementStaysFencedAfterRestart(t *testing.T) {
	for _, report := range []string{"old", "replacement", "absent"} {
		t.Run(report, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "board.db")
			q, err := storetest.OpenAt(t, path)
			if err != nil {
				t.Fatal(err)
			}
			old := github.Who{ID: 4, Login: "old", Conn: "4-aa"}
			if _, err := Apply(q, "p1", "node", Event{Kind: Report, Present: true, Who: old}); err != nil {
				t.Fatal(err)
			}
			started, err := Begin(q, "p1", "node", 10)
			if err != nil {
				t.Fatal(err)
			}
			replacement := github.Who{ID: 5, Login: "new", Conn: started.Attempt}
			if _, err := Apply(q, "p1", "node", Event{Kind: Disconnect}); err != nil {
				t.Fatal(err)
			}
			if err := q.Close(); err != nil {
				t.Fatal(err)
			}
			q, err = storetest.OpenAt(t, path)
			if err != nil {
				t.Fatal(err)
			}
			defer q.Close()
			event := Event{Kind: Report}
			if report == "old" {
				event.Present, event.Who = true, old
			}
			if report == "replacement" {
				event.Present, event.Who = true, replacement
			}
			result, err := Apply(q, "p1", "node", event)
			if err != nil {
				t.Fatal(err)
			}
			if report != "absent" && (!result.Drop || result.Through != started.Last || result.Row.State != Disconnecting) {
				t.Fatalf("%s report: %+v", report, result)
			}
			if report != "absent" {
				result, err = Apply(q, "p1", "node", Event{Kind: Report})
				if err != nil {
					t.Fatal(err)
				}
			}
			if result.Row.State != NotConnected {
				t.Fatalf("after removal: %+v", result.Row)
			}
			late, err := Apply(q, "p1", "node", Event{Kind: Report, Present: true, Who: replacement})
			if err != nil || !late.Drop || late.Through != started.Last || late.Row.State != NotConnected {
				t.Fatalf("late replacement: %+v, %v", late, err)
			}
		})
	}
}
