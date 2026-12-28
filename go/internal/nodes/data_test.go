package nodes

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func ownersRegistry(t *testing.T) *Registry {
	t.Helper()
	r := registry(t)
	r.Copy = &Copy{Dir: t.TempDir()}
	storetest.Exec(t, r.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(1, 'Pat', 'owner', 0)")
	storetest.Exec(t, r.DB, "UPDATE nodes SET person = 1 WHERE id = 'n1'")
	if err := owners.Keep(protected.New(r.Home), "p1", "owner"); err != nil {
		t.Fatal(err)
	}
	return r
}

func chatsOf(t *testing.T, r *Registry) []any {
	t.Helper()
	got, err := r.dataStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got.(map[string]any)["chats"].([]any)
}

// A machine keeps a copy until its owner turns it off: off, its pulls are refused and it leaves the list; on, it is listed again.
func TestKeepCopyTurnsAMachinesCopyOffAndOn(t *testing.T) {
	r := ownersRegistry(t)
	now := time.Now()
	r.Copy.set("n1", &now)
	if got := chatsOf(t, r); len(got) != 2 || got[1].(map[string]any)["node"] != "n1" {
		t.Fatalf("by default %v", got)
	}
	if _, err := r.keepCopy(nil, map[string]any{"node": "n1", "on": false}); err != nil {
		t.Fatal(err)
	}
	if got := chatsOf(t, r); len(got) != 1 {
		t.Fatalf("off, still listed: %v", got)
	}
	if r.CopyOf("n1") != nil {
		t.Fatal("off, its copy is still shown as held")
	}
	link := &rpc.Conn{}
	r.links["n1"] = link
	_, err := r.copyPull(link, map[string]any{})
	var refused *rpc.Error
	if !errors.As(err, &refused) || refused.Data["gate"] != "off" {
		t.Fatalf("off, a pull is answered %v", err)
	}
	if _, err := r.keepCopy(nil, map[string]any{"node": "n1", "on": true}); err != nil {
		t.Fatal(err)
	}
	if got := chatsOf(t, r); len(got) != 2 {
		t.Fatalf("on again: %v", got)
	}
	if _, err := r.copyPull(link, map[string]any{}); err != nil {
		if errors.As(err, &refused) && refused.Data["gate"] == "off" {
			t.Fatalf("on again, a pull is still refused: %v", err)
		}
	}
}

// keep_copy names a machine that exists, is not the main computer and is an owner's.
func TestKeepCopyRefusesWhatCannotKeepOne(t *testing.T) {
	r := ownersRegistry(t)
	storetest.Exec(t, r.DB, "INSERT INTO nodes(id, joined_at, working) VALUES('n2', 2, 1)")
	if _, err := r.keepCopy(nil, map[string]any{"node": "nope", "on": false}); err == nil {
		t.Fatal("a machine that does not exist")
	}
	if _, err := r.keepCopy(nil, map[string]any{"node": "n2", "on": false}); err == nil {
		t.Fatal("a machine of no owner")
	}
	if _, err := r.keepCopy(nil, map[string]any{"node": "n1"}); err == nil {
		t.Fatal("no on")
	}
}

// Each state of a copy: level with the master, behind by seconds, paused over the relay, stopped past what the master keeps.
func TestEachStateOfAMachinesCopy(t *testing.T) {
	r := ownersRegistry(t)
	now := time.Now()
	for _, c := range []struct {
		name    string
		held    time.Duration // how long ago it last held all; 0 for never
		door    string
		state   string
		behind  bool
		why     string
		metered bool
	}{
		{"level", time.Second, "10.0.0.2", "live", false, "", false},
		{"behind", 40 * time.Second, "10.0.0.2", "behind", true, "", false},
		{"never caught up", 0, "10.0.0.2", "behind", false, "", false},
		{"relay", 40 * time.Second, rpc.RelayDoor, "paused", false, "relay", false},
		{"phone data", 40 * time.Second, "10.0.0.2", "paused", false, "cellular", true},
		{"stopped", boardcopy.Keep + time.Minute, "10.0.0.2", "stopped", false, "", false},
		{"stopped over the relay", boardcopy.Keep + time.Minute, rpc.RelayDoor, "stopped", false, "", false},
	} {
		if c.held > 0 {
			at := now.Add(-c.held)
			r.Copy.set("n1", &at)
		} else {
			r.Copy.set("n1", nil)
		}
		r.links["n1"] = &rpc.Conn{Door: c.door}
		r.beats["n1"] = heard{at: now, beat: runner.Beat{Metered: c.metered}}
		row := r.copyState("n1", now)
		_, hasBehind := row["behind_s"]
		if row["state"] != c.state || hasBehind != c.behind || (row["why"] != nil && row["why"] != c.why) || (c.why != "" && row["why"] != c.why) {
			t.Errorf("%s: %v", c.name, row)
		}
		if _, since := row["since"]; since != (c.state == "stopped" || c.state == "paused") && c.held > 0 {
			t.Errorf("%s: since %v", c.name, row)
		}
	}
	r.links["n1"] = nil
	r.Copy.set("n1", nil)
	if row := r.copyState("n1", now); row["state"] != "behind" {
		t.Errorf("not linked: %v", row)
	}
}

// On phone data a pull is refused, and the copy resumes with no one's word once the machine says it is not metered again.
func TestCopyPullWaitsOnPhoneDataAndResumes(t *testing.T) {
	r := ownersRegistry(t)
	link := &rpc.Conn{Door: "10.0.0.2"}
	r.links["n1"] = link
	var refused *rpc.Error
	r.beats["n1"] = heard{at: time.Now(), beat: runner.Beat{Metered: true}}
	if _, err := r.copyPull(link, map[string]any{}); !errors.As(err, &refused) || refused.Data["gate"] != "cellular" {
		t.Fatalf("on phone data a pull is answered %v", err)
	}
	r.beats["n1"] = heard{at: time.Now(), beat: runner.Beat{}}
	if _, err := r.copyPull(link, map[string]any{}); errors.As(err, &refused) && refused.Data["gate"] == "cellular" {
		t.Fatalf("off phone data a pull is still refused: %v", err)
	}
}

// A heartbeat tells the owner's machines the copy holders: those that keep a copy and hold something, with what each held last.
func TestCopyHoldersListTheMachinesKeepingACopyThatHoldSomething(t *testing.T) {
	r := ownersRegistry(t)
	if got, err := r.CopyHolders(); err != nil || len(got) != 0 {
		t.Fatalf("before a pull: %v %v", got, err)
	}
	r.Copy.pulled("n1", 42)
	got, err := r.CopyHolders()
	if err != nil || len(got) != 1 || got[0].Node != "n1" || got[0].Upto != 42 {
		t.Fatalf("holders %v %v", got, err)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET keep_copy = 0 WHERE id = 'n1'")
	if got, err := r.CopyHolders(); err != nil || len(got) != 0 {
		t.Fatalf("off, still listed: %v %v", got, err)
	}
}

// A machine another person shares keeps a copy of the board and is a candidate to take it over; the same person's personal machine
// keeps none, and its pull is refused for that.
func TestASharedMachineOfAnotherPersonKeepsACopyAPersonalOneDoesNot(t *testing.T) {
	r := ownersRegistry(t)
	storetest.Exec(t, r.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Sam', 'member', 0)")
	storetest.Exec(t, r.DB, "INSERT INTO nodes(id, joined_at, working, person, share, door) VALUES('shared', 2, 1, 2, 'team', '10.0.0.3:1'), ('mine', 3, 1, 2, NULL, '10.0.0.4:1')")
	r.Copy.pulled("shared", 7)
	r.Copy.pulled("mine", 9)
	got, err := r.CopyHolders()
	if err != nil || len(got) != 1 || got[0].Node != "shared" {
		t.Fatalf("holders %v %v", got, err)
	}
	if chats := chatsOf(t, r); len(chats) != 3 { // the main computer, the owner's n1 and the shared one
		t.Fatalf("chats %v", chats)
	}
	doors, err := BoardDoors(r.DB, r.Home)
	if err != nil || len(doors) != 1 || doors[0].Node != "shared" {
		t.Fatalf("doors %v %v", doors, err)
	}
	if only, err := Doors(r.DB, r.Home); err != nil || len(only) != 0 {
		t.Fatalf("owners' doors %v %v", only, err)
	}
	var refused *rpc.Error
	if holds, err := r.holdsBoard("mine"); err != nil || holds {
		t.Fatalf("a personal machine of another person holds the board: %v %v", holds, err)
	}
	if _, err := r.keepCopy(nil, map[string]any{"node": "mine", "on": true}); !errors.As(err, &refused) {
		t.Fatalf("keep_copy on a personal machine of another person: %v", err)
	}
	if _, err := r.keepCopy(nil, map[string]any{"node": "shared", "on": true}); err != nil {
		t.Fatalf("keep_copy on a shared machine: %v", err)
	}
}

// An owner's machine may keep every person's store; another person's personal machine only its own person's, and a pull of another
// person's store is refused there.
func TestAMachineMayKeepTheStoreOfItsOwnPersonOrAnySharedOne(t *testing.T) {
	r := ownersRegistry(t)
	r.Copy.Stores = func() []string { return []string{"p1", "p2"} }
	r.Copy.StoreDir = func(person string) string { return t.TempDir() }
	storetest.Exec(t, r.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	storetest.Exec(t, r.DB, "INSERT INTO nodes(id, joined_at, working, person) VALUES('n2', 2, 1, 2)")
	for node, want := range map[string][]string{"n1": {"p1", "p2"}, "n2": {"p2"}} {
		link := &rpc.Conn{}
		r.links[node] = link
		got, err := r.copyStores(link, nil)
		if err != nil {
			t.Fatal(err)
		}
		if list := got.(map[string]any)["stores"].([]string); !slices.Equal(list, want) {
			t.Fatalf("%s is told %v, want %v", node, list, want)
		}
	}
	var refused *rpc.Error
	if _, err := r.copyPull(r.links["n2"], map[string]any{"store": "p1"}); !errors.As(err, &refused) || refused.Data["gate"] != "owner" {
		t.Fatalf("another person's machine pulling a store of p1: %v", err)
	}
	if _, err := r.copyPull(r.links["n2"], map[string]any{"store": "p2"}); err != nil {
		if errors.As(err, &refused) && refused.Data["gate"] == "owner" {
			t.Fatalf("a person's own machine is refused its own store: %v", err)
		}
	}
}
