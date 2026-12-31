package taskmove

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

func TestDeviceMoveSkipsAnotherHoldersFinishedMove(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	own, _, err := actions.Begin(q, actions.KindAgentDeviceMove, "new", "own", "wait", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = actions.End(q, own.ID, actions.Done, "done", 2); err != nil {
		t.Fatal(err)
	}
	move, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "move", "wait", map[string]any{"agent": "old"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = actions.End(q, move.ID, actions.Failed, "offline", 4); err != nil {
		t.Fatal(err)
	}
	got, found, err := DeviceMove(q, "new", 1)
	if err != nil || !found || got.ID != own.ID {
		t.Fatalf("move: %+v %v %v", got, found, err)
	}
}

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
	for _, node := range []string{"old", "own", "shared", "private", "offline", "older", "newer"} {
		storetest.Exec(t, q, "INSERT INTO nodes(id, joined_at) VALUES(?, 1)", node)
	}
	offline := false
	p := Policy{DB: q, Self: "self", Offline: func(string) (string, bool) { return "old", offline }, Known: func(string) (bool, error) { return true, nil },
		PickFor: func(string, string) (string, error) { return "shared", nil },
		ShareOf: func(node string) (nodes.Share, error) {
			switch node {
			case "own", "self":
				return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil
			case "shared", "offline", "older", "newer":
				return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil
			default:
				return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
			}
		}, Takes: func(node string) hold.Reason {
			if node == "offline" {
				return hold.Reason{Kind: hold.DeviceOffline}
			}
			if node == "older" {
				return hold.Reason{Kind: hold.DeviceUnfit, Version: hold.VersionOlder, Cause: "it runs an old version", Name: "Older"}
			}
			if node == "newer" {
				return hold.Reason{Kind: hold.DeviceUnfit, Version: hold.VersionNewer, Cause: "it runs a new version", Name: "Newer"}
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
	if len(seen) != 7 || seen["self"].Node != "self" || seen["old"].Shared || !seen["own"].LoggedIn || seen["own"].Shared || !seen["shared"].Shared || seen["offline"].UnavailableReason == nil || *seen["offline"].UnavailableReason != "Offline" {
		t.Fatalf("places: %+v", seen)
	}
	for node, want := range map[string]string{"older": "Too old for new tasks", "newer": "Main computer needs an update"} {
		if seen[node].UnavailableReason == nil || *seen[node].UnavailableReason != want {
			t.Fatalf("%s: %+v, want %q", node, seen[node], want)
		}
	}
	if err := p.CheckTarget(Plan{Move: taskwrites.DeviceMove{To: "newer", Person: "p2"}}); err == nil || !strings.Contains(err.Error(), "Newer runs a new version") {
		t.Fatalf("move refusal lost its detail: %v", err)
	}
	offline = true
	p.RunWhy = func(_, _, _ string) (string, error) { return "Not logged in", nil }
	out, err = p.ListPlaces(1, "p2", login)
	if err != nil || !out.CanMove {
		t.Fatalf("offline source: %+v %v", out, err)
	}
	for _, place := range out.Places {
		if place.Node == "shared" && place.UnavailableReason != nil {
			t.Fatalf("a running move should retain its existing login wait: %+v", place)
		}
	}
	if _, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "move", "wait", nil, 1); err != nil {
		t.Fatal(err)
	}
	out, err = p.ListPlaces(1, "p2", login)
	if err != nil || out.CanMove {
		t.Fatalf("running move: %+v %v", out, err)
	}
}

func TestPlacesDropsTheOldDevicesWaitReasonOnceTheTaskMoved(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, device) VALUES(1, 'waiting', 'a1', 'p1', 1, 'p1', 'old')")
	storetest.Exec(t, q, `INSERT INTO meta(name, value, updated) VALUES('taskhold:1', '{"why": "old is offline"}', 1)`)
	p := teamMachines(q, "p1")
	waitReason := func() string {
		t.Helper()
		out, err := p.ListPlaces(1, "p1", nil)
		if err != nil || out.WaitReason == nil {
			t.Fatalf("a waiting task: %+v %v", out, err)
		}
		return *out.WaitReason
	}
	if why := waitReason(); why != "old is offline" {
		t.Fatalf("before the move: %q", why)
	}
	if moved, err := db.MoveTask(q, 1, "old", "new", 0, "", "p1"); err != nil || !moved {
		t.Fatalf("move: %v %v", moved, err)
	}
	if why := waitReason(); why != "Waiting for its agent or a helper" {
		t.Fatalf("after the move: %q", why)
	}
}

func TestPlacesShowsLiveCauseForTheTaskInHand(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 1, 'old')")
	const start = true
	if err := db.SetCurrentTask(q, "a1", 1, start); err != nil {
		t.Fatal(err)
	}
	p := teamMachines(q, "p1")
	var held hold.Reason
	p.LiveHold = func(string) hold.Reason { return held }
	for _, why := range []hold.Reason{
		{Kind: hold.DeviceOffline, Device: "old", Since: 60},
		{Kind: hold.UsageWall, Account: "a1", Until: 120},
		{},
	} {
		held = why
		out, err := p.ListPlaces(1, "p1", nil)
		if err != nil {
			t.Fatal(err)
		}
		if out.WaitReason != nil {
			t.Fatalf("begun task offered Start now: %+v", out)
		}
		want := why.WaitCause()
		if (want == nil) != (out.WaitCause == nil) || want != nil && *want != *out.WaitCause {
			t.Fatalf("cause %+v, want %+v", out.WaitCause, want)
		}
	}
	held = hold.Reason{Kind: hold.DeviceOffline, Device: "old"}
	storetest.Exec(t, q, `INSERT INTO meta(name, value, updated) VALUES('taskhold:1', '{"why":"a prompt is open"}', 1)`)
	out, err := p.ListPlaces(1, "p1", nil)
	if err != nil || out.WaitCause != nil {
		t.Fatalf("unrelated task hold got a live cause: %+v %v", out, err)
	}
}

// teamMachines is a policy under which every machine is person's, shared with the team and able to take work.
func teamMachines(q *sql.DB, person string) Policy {
	return Policy{DB: q, Self: "self", Offline: func(string) (string, bool) { return "", false }, Known: func(string) (bool, error) { return true, nil },
		PickFor: func(string, string) (string, error) { return "", nil },
		ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: person}, nil },
		Takes:   func(string) hold.Reason { return hold.Reason{} }}
}
