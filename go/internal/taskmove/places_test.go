package taskmove

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

func TestPlacesUsesMovePolicyAndDoesNotShowOtherPeoplesPrivateMachines(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	storetest.Exec(t, q, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')")
	const start = true
	if err := db.SetCurrentTask(q, "a1", 1, start); err != nil {
		t.Fatal(err)
	}
	for _, node := range []string{"old", "own", "shared", "private", "off"} {
		storetest.Exec(t, q, "INSERT INTO nodes(id, joined_at, working) VALUES(?, 1, 1)", node)
	}
	offline := false
	p := Policy{DB: q, Self: "self", Offline: func(string) (string, bool) { return "old", offline }, IsOn: func(string) (bool, error) { return true, nil },
		PickFor: func(string, string) (string, error) { return "shared", nil },
		ShareOf: func(node string) (nodes.Share, error) {
			switch node {
			case "own", "self":
				return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil
			case "shared", "off":
				return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil
			default:
				return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
			}
		}, Takes: func(node string) hold.Reason {
			if node == "off" {
				return hold.Reason{Kind: hold.DeviceOff}
			}
			return hold.Reason{}
		}}
	login := func(_, _, node string) (bool, error) { return node == "own", nil }
	out, err := p.ListPlaces(1, "p2", login)
	if err != nil {
		t.Fatal(err)
	}
	if out.CanMove || out.Shared == nil || *out.Shared != "shared" {
		t.Fatalf("online source: %+v", out)
	}
	seen := map[string]Place{}
	for _, place := range out.Places {
		seen[place.Node] = place
	}
	if len(seen) != 4 || seen["self"].Node != "self" || seen["old"].Shared || !seen["own"].LoggedIn || seen["own"].Shared || !seen["shared"].Shared {
		t.Fatalf("places: %+v", seen)
	}
	offline = true
	out, err = p.ListPlaces(1, "p2", login)
	if err != nil || !out.CanMove {
		t.Fatalf("offline source: %+v %v", out, err)
	}
	if _, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "move", "wait", nil, 1); err != nil {
		t.Fatal(err)
	}
	out, err = p.ListPlaces(1, "p2", login)
	if err != nil || out.CanMove {
		t.Fatalf("running move: %+v %v", out, err)
	}
}
