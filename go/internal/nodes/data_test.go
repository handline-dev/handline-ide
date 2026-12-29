package nodes

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/store"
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
	r.ShareOf = storedShare(r)
	storetest.Exec(t, r.DB, "UPDATE nodes SET share = 'team' WHERE id = 'n1'")
	return r
}

// storedShare stands in for settingsreg.ShareOf, which adds the approval: what each machine's row says.
func storedShare(r *Registry) func(string) (Share, error) {
	return func(node string) (Share, error) {
		share, _, _, err := db.NodeShare(r.DB, node)
		if err != nil || !share.Valid {
			return Share{Mode: config.ShareOff}, err
		}
		return Share{Mode: share.String}, nil
	}
}

func chatsOf(t *testing.T, r *Registry) []any {
	t.Helper()
	got, err := r.dataStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got.(map[string]any)["chats"].([]any)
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
		{"cellular data", 40 * time.Second, "10.0.0.2", "paused", false, "cellular", true},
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

// A heartbeat tells the owner's machines the copy holders: those that keep a copy and hold something, with what each held last.
func TestCopyHoldersListTheMachinesKeepingACopyThatHoldSomething(t *testing.T) {
	r := ownersRegistry(t)
	if got, err := r.CopyHolders(); err != nil || len(got) != 0 {
		t.Fatalf("before a pull: %v %v", got, err)
	}
	r.Copy.pulled("n1", 42)
	current(r, "n1")
	got, err := r.CopyHolders()
	if err != nil || len(got) != 1 || got[0].Node != "n1" || got[0].Upto != 42 {
		t.Fatalf("holders %v %v", got, err)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET share = 'off' WHERE id = 'n1'")
	if got, err := r.CopyHolders(); err != nil || len(got) != 0 {
		t.Fatalf("unshared, still listed: %v %v", got, err)
	}
}

// current has each machine say it runs this build.
func current(r *Registry, nodes ...string) {
	for _, n := range nodes {
		r.beats[n] = heard{at: time.Now(), beat: runner.Beat{Version: "v1", Schema: store.LatestVersion()}}
	}
}

// A machine whose build cannot open the board is left out of the copy holders, so the next freshest is named, and data.status says
// it needs an update; one that is behind with a board it can open stays.
func TestAMachineThatCannotOpenTheBoardDoesNotTakeOver(t *testing.T) {
	r := ownersRegistry(t)
	r.Copy.pulled("n1", 42)
	need, err := store.NeededVersion(r.DB)
	if err != nil {
		t.Fatal(err)
	}
	for schema, opens := range map[int]bool{need: true, need - 1: false, 0: false} {
		r.beats["n1"] = heard{at: time.Now(), beat: runner.Beat{Version: "v0", Schema: schema}}
		got, err := r.CopyHolders()
		if err != nil || (len(got) == 1) != opens {
			t.Fatalf("step %d of %d: holders %v %v", schema, need, got, err)
		}
		if row := chatsOf(t, r)[1].(map[string]any); (row["update_needed"] == true) == opens {
			t.Fatalf("step %d of %d: %v", schema, need, row)
		}
	}
	delete(r.beats, "n1") // not heard from: not named, and nothing to say of it
	if got, err := r.CopyHolders(); err != nil || len(got) != 0 {
		t.Fatalf("unheard, listed: %v %v", got, err)
	}
	if row := chatsOf(t, r)[1].(map[string]any); row["update_needed"] != nil {
		t.Fatalf("unheard: %v", row)
	}
}

// A shared machine keeps a copy of the board and is a candidate to take it over, whoever owns it; an unshared one keeps none, an
// owner's included, and its pulls are refused.
func TestOnlyASharedMachineKeepsACopyAnOwnersUnsharedOneDoesNot(t *testing.T) {
	r := ownersRegistry(t)
	storetest.Exec(t, r.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Sam', 'member', 0)")
	storetest.Exec(t, r.DB, "INSERT INTO nodes(id, joined_at, working, person, share, door) VALUES('shared', 2, 1, 2, 'team', '10.0.0.3:1'), ('mine', 3, 1, 1, NULL, '10.0.0.4:1')")
	r.Copy.pulled("shared", 7)
	r.Copy.pulled("mine", 9)
	current(r, "shared", "mine")
	got, err := r.CopyHolders()
	if err != nil || len(got) != 1 || got[0].Node != "shared" {
		t.Fatalf("holders %v %v", got, err)
	}
	if chats := chatsOf(t, r); len(chats) != 3 { // the main computer, the shared n1 and the shared one
		t.Fatalf("chats %v", chats)
	}
	doors, err := r.BoardDoors()
	if err != nil || len(doors) != 1 || doors[0].Node != "shared" {
		t.Fatalf("doors %v %v", doors, err)
	}
	link := &rpc.Conn{}
	r.links["mine"] = link
	for _, pull := range []map[string]any{{}, {"store": "p1"}} {
		var refused *rpc.Error
		if _, err := r.copyPull(link, pull); !errors.As(err, &refused) || refused.Data["gate"] != "owner" {
			t.Fatalf("an owner's unshared machine pulling %v: %v", pull, err)
		}
	}
	if holds, err := r.Holds(r.Self); err != nil || !holds {
		t.Fatalf("the main computer holds its data: %v %v", holds, err)
	}
}

// A shared machine may keep every person's store, and an unshared one none, its own person's included.
func TestOnlyASharedMachineIsToldTheStores(t *testing.T) {
	r := ownersRegistry(t)
	r.Copy.Stores = func() []string { return []string{"p1", "p2"} }
	r.Copy.StoreDir = func(person string) string { return t.TempDir() }
	storetest.Exec(t, r.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	storetest.Exec(t, r.DB, "INSERT INTO nodes(id, joined_at, working, person) VALUES('n2', 2, 1, 2)")
	for node, want := range map[string][]string{"n1": {"p1", "p2"}, "n2": {}} {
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
}
