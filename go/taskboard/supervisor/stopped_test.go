package supervisor

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/hold"
)

func TestStoppedOnTask(t *testing.T) {
	for _, name := range []string{"open", "closed", "owed move", "running", "parked", "stalled", "handoff", "in-flight", "limit", "login", "offline", "subagent", "background", "blocked", "ask", "other turn"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.agentUp("bob")
			request := r.task("bob", r.k("alice"), "work")
			_, err := r.DeliverQueued(r.DB, r.k("bob"))
			r.must(err)
			tasks, err := db.TasksForRequest(r.DB, request)
			r.must(err)
			const held = true
			r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
			switch name {
			case "closed":
				r.must(sessiontest.Close(r.DB, r.k("bob"), ""))
			case "owed move":
				r.must(sessiontest.Close(r.DB, r.k("bob"), ""))
				owed := sessionstate.End{Agent: r.k("bob"), ID: "owed", Step: "starting", StepAt: r.clock, Why: "forced", AskedBy: "p1", Next: "fresh", NextAccount: "beta"}
				_, _, err := sessionstate.AskEnd(r.DB, owed, sessionstate.EndNow)
				r.must(err)
			case "running", "parked", "stalled":
				state := map[string]string{"running": states.Running, "parked": states.Parked, "stalled": states.Stalled}[name]
				r.must(sessiontest.Set(r.DB, r.k("bob"), state, 0, ""))
			case "handoff":
				r.must(sessiontest.Set(r.DB, r.k("bob"), states.Handoff, 0, ""))
				r.must(sessiontest.Close(r.DB, r.k("bob"), ""))
			case "in-flight":
				r.must(sessiontest.Close(r.DB, r.k("bob"), ""))
				r.must(sessiontest.Handoff(r.DB, "h", r.k("bob"), "", "usage", r.clock+60))
			case "limit":
				r.Waits = fakeWaits{limit: map[string]bool{r.k("bob"): true}}
			case "login":
				r.must(sessiontest.Close(r.DB, r.k("bob"), ""))
				_, err := r.DB.Exec("UPDATE agent_state SET stop_kind = 'login', stop_tries = 3 WHERE agent = ?", r.k("bob"))
				r.must(err)
			case "offline":
				r.LiveHold = func(string) hold.Reason { return hold.Reason{Kind: hold.DeviceOffline} }
			case "subagent":
				r.Subagents = func(string) (int, int64) { return 1, r.clock }
			case "background":
				r.term.background = "work"
				r.must(r.TrackBackgroundWork(r.DB, r.k("bob"), mustState(r, r.k("bob"))))
			case "blocked":
				other := r.task("alice", r.k("bob"), "blocker")
				blockers, err := db.TasksForRequest(r.DB, other)
				r.must(err)
				_, err = r.DB.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1)", tasks[0].ID, blockers[0].ID)
				r.must(err)
			case "ask":
				ask := r.ask("bob", r.k("alice"), "question", "ask")
				r.must(db.LinkRequest(r.DB, tasks[0].ID, ask))
			case "other turn":
				_, err := r.DB.Exec("INSERT INTO task_turns(task_id, pos, agent, pushed_by, since) VALUES(?, 1, ?, ?, ?)", tasks[0].ID, r.k("alice"), r.k("bob"), r.clock)
				r.must(err)
			}
			got, err := r.StoppedOnTask(r.DB, r.k("bob"), r.clock+1)
			r.must(err)
			want := name == "open" || name == "closed" || name == "owed move"
			if (got != nil) != want {
				t.Fatalf("stopped = %+v, want %v", got, want)
			}
			if got != nil && (got.Task.ID != tasks[0].ID || got.Since != r.clock) {
				t.Fatalf("wrong task or clock: %+v", got)
			}
		})
	}
}

func TestStoppedOnTaskClockFollowsActivityAfterDelivery(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	request := r.task("bob", r.k("alice"), "work")
	_, err := r.DeliverQueued(r.DB, r.k("bob"))
	r.must(err)
	tasks, err := db.TasksForRequest(r.DB, request)
	r.must(err)
	const held = true
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
	r.turnEnded("bob", r.clock+20)
	got, err := r.StoppedOnTask(r.DB, r.k("bob"), r.clock+30)
	r.must(err)
	if got == nil || got.Since != r.clock+20 {
		t.Fatalf("activity did not move the clock: %+v", got)
	}
}

func TestStoppedOnBegunTaskWithoutDelivery(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	_, err := r.DB.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'work', ?, 'p1', ?, 'p1')", r.k("bob"), r.clock)
	r.must(err)
	r.must(ok1(db.AddEventAt(r.DB, r.clock, r.k("bob"), "task_begin", db.KV{K: "task_id", V: 1})))
	const held = true
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), 1, held))
	got, err := r.StoppedOnTask(r.DB, r.k("bob"), r.clock+600)
	r.must(err)
	if got == nil || got.Delivery != nil || got.Since != r.clock {
		t.Fatalf("begun task: %+v", got)
	}
	sent, err := r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock+600)
	r.must(err)
	if !sent {
		t.Fatal("begun task was not reminded")
	}
}
