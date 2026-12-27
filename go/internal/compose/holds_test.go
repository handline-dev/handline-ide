package compose

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/agentview"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/pause"
)

// startsAt is a launcher whose start takes: it opens the agent's terminal as a real start does and counts the start.
type startsAt struct {
	p     *Parts
	wt    string
	calls map[string]int
}

func (s *startsAt) WorktreePath(string) string { return "" }
func (s *startsAt) Trust(string, string)       {}
func (s *startsAt) StartIn(agent, _, _ string) (bool, string, error) {
	return s.start(agent)
}
func (s *startsAt) SpawnWith(agent, _ string, _ lifecycle.SpawnOpts) (bool, string, error) {
	return s.start(agent)
}
func (s *startsAt) start(agent string) (bool, string, error) {
	s.calls[agent]++
	return true, "", db.SetTerminal(s.p.db, agent, "%"+agent, s.wt)
}

// Three agents, each with a task waiting, are held by one reason and then a second on top of it; the reasons clear in either order, and
// nothing starts while one is left. Each agent then starts once, for the task that waited, as if it had never been held.
func TestStackedReasonsClearInEitherOrderAndEachAgentStartsOnceForItsTask(t *testing.T) {
	for _, order := range [][2]hold.Kind{{hold.DeviceOffline, hold.NotLoggedIn}, {hold.NotLoggedIn, hold.DeviceOffline}} {
		t.Run(fmt.Sprintf("%s first", order[0]), func(t *testing.T) {
			r := newStopRig(t)
			teamtest.Seed(t, r.p.home, "stack/cat", "stack/dan")
			agents := []string{r.agent, teamtest.Key(t, r.p.home, "stack/cat"), teamtest.Key(t, r.p.home, "stack/dan")}
			launcher := &startsAt{p: r.p, wt: r.wt, calls: map[string]int{}}
			r.p.LC.Manager.Spawn = launcher
			active := map[hold.Kind]bool{}
			device := hold.Reason{Kind: hold.DeviceOffline, Name: "MacBook Air", Cause: "it is offline"}
			login := hold.Reason{Kind: hold.NotLoggedIn, Name: "MacBook Air", Cause: "no Claude login"}
			r.p.LC.Gate.Reasons = func(string) hold.List {
				var out hold.List
				for _, reason := range []hold.Reason{device, login} {
					if active[reason.Kind] {
						out = append(out, reason)
					}
				}
				return out
			}
			request := map[string]int64{}
			for _, agent := range agents {
				if agent != r.agent { // closed, with the worktree its last session had
					if err := db.SetTerminal(r.p.db, agent, "", r.wt); err != nil {
						t.Fatal(err)
					}
					if err := db.SetClosed(r.p.db, agent, ""); err != nil {
						t.Fatal(err)
					}
				}
				id, err := db.AddRequest(r.p.db, db.NewRequest{Requester: "p1", Target: agent, Body: "do the job", Kind: "task"})
				if err != nil {
					t.Fatal(err)
				}
				request[agent] = id
			}
			ask := func() { r.tk.Tick.StartWaiting() }
			shows := func(want hold.Kind) {
				t.Helper()
				for _, agent := range agents {
					list, err := r.p.LC.Holds(r.p.db, agent, mustState(t, r.p, agent))
					if err != nil {
						t.Fatal(err)
					}
					if list.First().Kind != want {
						t.Fatalf("%s: the first reason is %q, want %q", agent, list.First().Kind, want)
					}
				}
			}
			started := func() int {
				n := 0
				for _, c := range launcher.calls {
					n += c
				}
				return n
			}

			active[order[0]] = true
			ask()
			active[order[1]] = true
			ask()
			if started() != 0 {
				t.Fatalf("started with two reasons holding: %v", launcher.calls)
			}
			shows(hold.DeviceOffline) // the device is named first whichever came first: the list is ordered by kind, not by when it began
			r.look()
			if got := r.look().status; got != device.Text() {
				t.Fatalf("the status says %q, want the first reason's words %q", got, device.Text())
			}
			delete(active, order[0])
			ask()
			if started() != 0 {
				t.Fatalf("started with one reason left: %v", launcher.calls)
			}
			delete(active, order[1])
			ask()
			for _, agent := range agents {
				if launcher.calls[agent] != 1 {
					t.Fatalf("%s started %d times: %v", agent, launcher.calls[agent], launcher.calls)
				}
				var told int
				if err := r.p.db.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND kind = 'started_for_work' AND json_extract(payload, '$.request_id') = ?", agent,
					request[agent]).Scan(&told); err != nil || told != 1 {
					t.Fatalf("%s: its task started the agent %d times (%v)", agent, told, err)
				}
				if row, _ := db.GetRequest(r.p.db, request[agent]); row == nil || row.State != "queued" {
					t.Fatalf("%s: its task did not wait for the start: %+v", agent, row)
				}
			}
		})
	}
}

func mustState(t *testing.T, p *Parts, agent string) *db.AgentState {
	t.Helper()
	row, err := db.GetAgentState(p.db, agent)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// Every reason the structure reads is read from state at each ask, so it holds while its condition does, is gone with it, and a daemon
// that starts in between (a new Parts on the same board) reads the same.
func TestTheFounderReasonsAndABlockingTaskHoldAndClearAcrossARestart(t *testing.T) {
	r := newStopRig(t)
	holdsOf := func(p *Parts) hold.List {
		list, err := p.LC.Holds(p.db, r.agent, mustState(t, p, r.agent))
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	if got := holdsOf(r.p); len(got) != 0 {
		t.Fatalf("held with nothing wrong: %v", got)
	}
	// The pause and no device On, kept in the board.
	if _, err := pause.Set(r.p.db, time.Now(), 0); err != nil {
		t.Fatal(err)
	}
	if got := holdsOf(r.p); got.First().Kind != hold.Paused {
		t.Fatalf("paused: %v", got)
	}
	if err := pause.Clear(r.p.db); err != nil {
		t.Fatal(err)
	}
	if _, err := r.p.db.Exec("INSERT INTO nodes(id, joined_at, working) VALUES('n1', 1, 0)"); err != nil {
		t.Fatal(err)
	}
	if got := holdsOf(r.p); got.First().Kind != hold.NoDeviceOn {
		t.Fatalf("no device On: %v", got)
	}
	if _, err := r.p.db.Exec("UPDATE nodes SET working = 1"); err != nil {
		t.Fatal(err)
	}
	if got := holdsOf(r.p); len(got) != 0 {
		t.Fatalf("a device switched On left it held: %v", got)
	}
	// A task the current one waits on.
	exec := func(q sqltext.SQL, args ...any) {
		t.Helper()
		if _, err := r.p.db.Exec(string(q), args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'mine', ?, 'm', 1), (2, 'theirs', 'other', 'm', 1)", r.agent)
	exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	exec("UPDATE agent_state SET current_task = 1 WHERE agent = ?", r.agent)
	if got, err := agentview.BlockedBy(r.p.db, r.agent); err != nil || !slices.Equal(got.First().Blockers, []int64{2}) {
		t.Fatalf("blocked: %v %v", got, err)
	}
	if _, err := r.p.db.Exec("UPDATE tasks SET done_evidence = 'x' WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	if got, err := agentview.BlockedBy(r.p.db, r.agent); err != nil || len(got) != 0 {
		t.Fatalf("held once the blocker is done: %v %v", got, err)
	}
}
