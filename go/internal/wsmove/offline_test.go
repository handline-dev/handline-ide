package wsmove

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

// offline is the rig with shop on the MacBook Air, offline, whose remote it last said; reclaimed is what the move took back from it.
func offline(t *testing.T) (r *rigged, reclaimed *[]string) {
	r = rig(t)
	storetest.Exec(t, r.m.DB, `UPDATE workspaces SET machine = 'r1', added_folders = '["/w/notes"]',
		origins = '{"/w/shop":"git@example.com:o/shop.git"}'`)
	r.m.Online = func(string) bool { return false }
	r.m.Gone = func(node string) bool { return node == "r1" }
	r.sessions["a1"].busy = 1 << 30 // a turn that never ends: there, none can
	var got []string
	r.m.Reclaim = func(node, why string, agents []string) error {
		got = append(got, node+": "+why+": "+strings.Join(agents, ","))
		return nil
	}
	return r, &got
}

func TestAMoveOffAnOfflineMachineWaitsOnNoTurnClonesTheRemoteTakesTheSessionsBackAndSetsTheMachine(t *testing.T) {
	r, reclaimed := offline(t)
	said, err := r.m.Move("shop", "m0")
	if err != nil {
		t.Fatal(err)
	}
	if r.machineOf(t) != "m0" || strings.Join(r.mini.clones, ";") != "git@example.com:o/shop.git /w/shop" {
		t.Fatalf("machine %s clones %v", r.machineOf(t), r.mini.clones)
	}
	if strings.Join(*reclaimed, ";") != "r1: shop moved to Mac mini while it was offline: a1,a2" {
		t.Fatalf("reclaimed %v", *reclaimed)
	}
	if strings.Join(r.events, ",") != "hold,forget a1,forget a2,unhold" {
		t.Fatalf("a session there was waited on or closed: %v", r.events)
	}
	if !strings.Contains(said, "Work not pushed from MacBook Air stays there.") || !strings.Contains(said, "/w/notes has no remote, so it stays on MacBook Air.") {
		t.Fatalf("said %q", said)
	}
	if names, _ := db.MetaNames(r.m.DB, movedPrefix); len(names) != 0 || r.air.did("remove") {
		t.Fatalf("the folder on the offline machine is to be removed: %v", names)
	}
}

func TestAMoveOffAnOfflineMachineWithNoRemoteIsRefused(t *testing.T) {
	r, reclaimed := offline(t)
	storetest.Exec(t, r.m.DB, "UPDATE workspaces SET origins = '{}'")
	_, err := r.m.Move("shop", "m0")
	if err == nil || !strings.Contains(err.Error(), "shop has no remote: its only copy is on MacBook Air.") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "r1" || len(*reclaimed) != 0 || len(r.events) != 0 || len(r.mini.ops) != 0 {
		t.Fatalf("a refused move did something: %v %v %v", *reclaimed, r.events, r.mini.ops)
	}
}

func TestAFailedCloneLeavesTheProjectOnTheOfflineMachine(t *testing.T) {
	r, reclaimed := offline(t)
	r.mini.fail = "clone"
	_, err := r.m.Move("shop", "m0")
	if err == nil || !strings.Contains(err.Error(), "The clone on Mac mini failed, so shop stays on MacBook Air: no room left on the disk") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "r1" || len(*reclaimed) != 0 || len(r.held) != 0 {
		t.Fatalf("machine %s reclaimed %v", r.machineOf(t), *reclaimed)
	}
}

func TestAMachineOfflineUnderAMinuteIsNotMovedOffYet(t *testing.T) {
	r, reclaimed := offline(t)
	r.m.Gone = func(string) bool { return false }
	_, err := r.m.Move("shop", "m0")
	if err == nil || !strings.Contains(err.Error(), "MacBook Air went offline under a minute ago") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "r1" || len(*reclaimed) != 0 || len(r.mini.ops) != 0 {
		t.Fatal("a move went on")
	}
}
