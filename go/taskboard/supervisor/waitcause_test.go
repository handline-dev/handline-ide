package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/hold"
)

func wantCause(t *testing.T, r *rig, tid int64, want hold.Cause) {
	t.Helper()
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, tid); rec == nil || rec.Cause == nil || *rec.Cause != want {
		t.Fatalf("T%d is kept as %+v, want cause %+v", tid, rec, want)
	}
}

// A queued task behind a busy agent names what keeps a temp from it, else the task ahead.
func TestTheCauseOfAQueuedTaskIsWhatKeepsAHelperFromIt(t *testing.T) {
	for _, c := range []struct {
		name   string
		noRoom bool
		why    string
		full   bool
		busy   hold.Reason
		want   func(first int64) hold.Cause
		on     string
	}{
		{name: "over pace", noRoom: true, want: func(int64) hold.Cause { return hold.Cause{Kind: hold.AccountsOverPace} }, on: "full"},
		{name: "CPU limit", noRoom: true, why: "Mac mini is at its CPU limit", full: true, busy: hold.Reason{Kind: hold.CPULimit, Device: "n2", Name: "Mac mini", Cause: "it is at its CPU limit"},
			want: func(int64) hold.Cause { return hold.Cause{Kind: hold.CPULimit, Device: "n2"} }, on: "full"},
		{name: "memory pressure", noRoom: true, why: "Mac mini is under memory pressure", busy: hold.Reason{Kind: hold.CPULimit, Device: "n2", Name: "Mac mini", Cause: "it is under memory pressure"},
			want: func(int64) hold.Cause { return hold.Cause{Kind: hold.CPULimit, Device: "n2"} }, on: "full"},
		{name: "behind the current task", noRoom: true, why: "no account can take one more agent",
			want: func(first int64) hold.Cause { return hold.Cause{Kind: hold.BehindTask, Task: first} }, on: "owner"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, temps, first, second := tempRig(t, c.noRoom)
			temps.why, temps.full, temps.busy = c.why, c.full, c.busy
			wantCause(t, r, second, c.want(first))
			if rec := readHold(r.DB, second); rec.On != c.on || c.on == "full" && !strings.Contains(rec.Why, c.why) {
				t.Fatalf("filed under %q, want %q: %s", rec.On, c.on, rec.Why)
			}
			if c.busy.IsBusy() && readHold(r.DB, second).Why != c.why {
				t.Fatalf("busy wait says %q, want %q", readHold(r.DB, second).Why, c.why)
			}
		})
	}
}

// A task in hand keeps its existing task state even when a device or account holds its agent.
func TestABegunTaskKeepsNoTaskHoldWhenItsAgentIsHeld(t *testing.T) {
	const noRoom = false
	r, _, first, _ := tempRig(t, noRoom)
	var held hold.Reason
	r.LiveHold = func(string) hold.Reason { return held }
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, first); rec != nil {
		t.Fatalf("nothing holds it: %+v", rec)
	}
	held = hold.Reason{Kind: hold.DeviceOffline, Device: "n2", Name: "Mac mini", Cause: "it is offline", Since: 60}
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, first); rec != nil {
		t.Fatalf("offline task got a task hold: %+v", rec)
	}
	held = hold.Reason{Kind: hold.UsageWall, Account: "a1", Until: 120, Cause: "waiting for a1's window"}
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, first); rec != nil {
		t.Fatalf("limited task got a task hold: %+v", rec)
	}
	held = hold.Reason{Kind: hold.SlotFull, Cause: "no slot"}
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, first); rec != nil {
		t.Fatalf("a hold with no cause is kept: %+v", rec)
	}
}

// The pause holds new starts only: a task in hand has no task hold, and a queued one gives no cause.
func TestThePauseHidesNoCauseOfATaskInHand(t *testing.T) {
	const noRoom = false
	r, _, first, second := tempRig(t, noRoom)
	r.Paused = func() hold.List { return hold.List{{Kind: hold.Paused}} }
	r.LiveHold = func(string) hold.Reason { return hold.Reason{Kind: hold.DevicesBusy, Cause: "every device is busy"} }
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, first); rec != nil {
		t.Fatalf("a task in hand got a task hold: %+v", rec)
	}
	if got := r.queuedHold(r.k("alice")); !got.None() {
		t.Fatalf("a paused start names %+v, task %d", got, second)
	}
}

func TestBegunCurrentTaskKeepsItsExistingBehindWait(t *testing.T) {
	const noRoom = false
	r, _, first, _ := tempRig(t, noRoom)
	r.LiveHold = func(string) hold.Reason {
		return hold.Reason{Kind: hold.DeviceOffline, Device: "n2", Name: "Mini", Cause: "it is offline"}
	}
	r.must(r.SweepHolds(r.clock))
	why, on, cause := r.behindWait(r.DB, r.k("alice"), first)
	if !strings.Contains(why, fmt.Sprintf("behind T%d", first)) || on != "owner" || cause != nil {
		t.Fatalf("begun wait: %q %q %+v", why, on, cause)
	}
}

type blockedDelivery string

func (b blockedDelivery) DeliveryBlock(db.Q, string) (string, bool) { return string(b), false }

// A queued task takes a cause only from the condition that produced its words.
func TestAQueuedTaskNamesOnlyTheCauseOfTheWaitItSays(t *testing.T) {
	offline := hold.Reason{Kind: hold.DeviceOffline, Device: "n2", Name: "Mac mini", Cause: "it is offline"}
	wall := hold.Reason{Kind: hold.UsageWall, Account: "a1", Cause: "waiting for the window of a1"}
	offlineCause, wallCause := offline.WaitCause(), wall.WaitCause()
	for _, c := range []struct {
		name  string
		held  hold.Reason
		setup func(r *rig, agent string)
		why   string
		cause *hold.Cause
	}{
		{name: "nothing else", held: offline, why: "Mac mini is offline", cause: offlineCause},
		{name: "stalled", held: offline, why: "is stalled", setup: func(r *rig, agent string) {
			r.must(sessiontest.Set(r.DB, agent, states.Stalled, 0, ""))
		}},
		{name: "delivery blocked", held: offline, why: "a dialog is open", setup: func(r *rig, _ string) {
			r.Stuck = blockedDelivery("a dialog is open")
		}},
		{name: "failed wake", held: wall, why: "could not be woken", setup: func(r *rig, agent string) {
			r.NoteFailure(agent, "could not be woken - no terminal")
		}},
		{name: "start refused by the hold", held: offline, why: "could not be started", cause: offlineCause, setup: func(r *rig, agent string) {
			r.NoteFailure(agent, "could not be started - alice: not started - "+offline.Text())
		}},
		{name: "no session", held: wall, why: wall.Cause, cause: wallCause, setup: func(r *rig, agent string) {
			r.noteHeld(agent, noted{why: "no live session", symptom: true})
		}},
		{name: "held by the gate", held: offline, why: "Waiting: Mac mini is offline", cause: offlineCause, setup: func(r *rig, agent string) {
			r.noteHeld(agent, noted{why: offline.Text(), cause: offline.WaitCause()})
		}},
		{name: "offline over a stale turn", held: offline, why: "Mac mini is offline", cause: offlineCause, setup: func(r *rig, _ string) {
			r.MidTurn = func(string) bool { return true }
		}},
		{name: "mid-turn at a limit", held: wall, why: "is mid-turn", setup: func(r *rig, _ string) {
			r.MidTurn = func(string) bool { return true }
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			r.bigTeam()
			r.agentUp(r.k("alice"))
			r.LiveHold = func(string) hold.Reason { return c.held }
			tid := r.newTask("alice", "carol", "the screen")
			if c.setup != nil {
				c.setup(r, r.k("alice"))
			}
			task, err := db.GetTask(r.DB, tid)
			r.must(err)
			why, _, cause, _, ok := r.taskReason(r.DB, task, r.clock)
			if !ok || !strings.Contains(why, c.why) {
				t.Fatalf("says %q (%v), want %q", why, ok, c.why)
			}
			if (cause == nil) != (c.cause == nil) || cause != nil && *cause != *c.cause {
				t.Fatalf("%q names %+v, want %+v", why, cause, c.cause)
			}
		})
	}
}
