package supervisor

import (
	"cmp"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// fakeTemps puts a task on a seat as go/internal/temps does (the lowest idle seat or a new one, marked at work, then the handoff) and gives
// it a session, or takes none with noRoom.
type fakeTemps struct {
	r          *rig
	noRoom     bool   // no further seat could start
	full       bool   // a load-spreading limit holds the helper
	why        string // why not, with noRoom; "" is the usage policy's pace
	busy       hold.Reason
	hired      []string
	roomByTask map[int64]bool
	roomForNew bool
}

func (f *fakeTemps) Hire(agent string, tid int64, note string) string {
	if _, person, err := paths.PersonSeat(f.r.DB, agent); err != nil || person != "" {
		return ""
	}
	if f.noRoom && !f.roomByTask[tid] {
		return ""
	}
	seat := f.r.seat(agent, tid)
	f.r.agentUp(seat)
	_, err := db.AddEvent(f.r.DB, agent, db.HiredEventKind, db.KV{K: "seat", V: seat}, db.KV{K: "task_id", V: tid})
	f.r.must(err)
	f.r.must(taskwrites.HandOffToHelper(f.r.DB, f.r.home, f.r.Env, tid, seat, note))
	f.hired = append(f.hired, seat)
	return seat
}

// seat is agent's lowest idle seat, or a new one, at work on tid (0: idle).
func (r *rig) seat(agent string, tid int64) string {
	r.t.Helper()
	seats, err := team.TempsOf(r.DB, agent)
	r.must(err)
	seat := ""
	for _, s := range seats {
		if at, _ := team.HiredFor(r.DB, s); at == 0 {
			seat = s
			break
		}
	}
	if seat == "" {
		seat, err = team.NewSeat(r.DB, agent, r.clock)
		r.must(err)
	}
	r.must(team.SetHiredFor(r.DB, seat, tid))
	return seat
}

func (f *fakeTemps) Waiting(string) bool { return false }

// Placement is as go/internal/temps reads it: a seat of agent at work still holds an open task; Room unless noRoom.
func (f *fakeTemps) Placement(agent string) team.Placement {
	if _, person, err := paths.PersonSeat(f.r.DB, agent); err != nil || person != "" {
		return team.Placement{}
	}
	p := team.Placement{Auto: true, Room: !f.noRoom}
	if f.noRoom {
		p.NoRoom = cmp.Or(f.why, usage.OverPaceAll)
		p.Full = f.full || usage.IsOverPace(p.NoRoom)
		p.Busy = f.busy
	}
	seats, err := team.TempsOf(f.r.DB, agent)
	f.r.must(err)
	for _, s := range seats {
		at, err := team.HiredFor(f.r.DB, s)
		f.r.must(err)
		held, err := team.Holds(f.r.DB, s)
		f.r.must(err)
		if at != 0 && held {
			p.Seated = true
		}
	}
	return p
}

func (f *fakeTemps) PlacementFor(agent string, task int64) team.Placement {
	p := f.Placement(agent)
	if f.roomByTask[task] {
		p.Room, p.Full, p.NoRoom = true, false, ""
	}
	return p
}

func (f *fakeTemps) PlacementForNew(agent, device string) team.Placement {
	p := f.Placement(agent)
	if device == "free" || f.roomForNew {
		p.Room, p.Full, p.NoRoom = true, false, ""
	}
	return p
}

// tempRig is alice mid-turn on T<first>, carol's, with T<second> from carol queued to her behind it.
func tempRig(t *testing.T, noRoom bool) (r *rig, temps *fakeTemps, first, second int64) {
	r = newRig(t)
	r.bigTeam()
	r.agentUp(r.k("alice"))
	temps = &fakeTemps{r: r, noRoom: noRoom}
	r.Temps = temps
	first = r.newTask("alice", "carol", "the screen")
	r.beginOnTop(first)
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
	second = r.newTask("alice", "carol", "a typo on the settings page")
	return r, temps, first, second
}

func TestUndeliveredQueuedTaskCanGoToHelper(t *testing.T) {
	const noRoom = false
	for _, delivered := range []bool{false, true} {
		t.Run(fmt.Sprintf("delivered=%v", delivered), func(t *testing.T) {
			r, temps, _, waiting := tempRig(t, noRoom)
			rid, err := db.AddRequest(r.DB, db.NewRequest{Requester: r.k("carol"), Target: r.k("alice"), Body: "waiting", Kind: "task"})
			r.must(err)
			r.must(db.LinkRequest(r.DB, waiting, rid))
			if delivered {
				_, err = r.DB.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", rid)
				r.must(err)
			}
			r.must(r.SweepTaskQueue(r.clock))
			request, err := db.GetRequest(r.DB, rid)
			r.must(err)
			if delivered && (len(temps.hired) != 0 || request.State != "queued") {
				t.Fatalf("delivered work moved: helpers %v, state %s", temps.hired, request.State)
			}
			if !delivered && (len(temps.hired) != 1 || request.State == "queued" || r.acting(waiting) != temps.hired[0]) {
				t.Fatalf("undelivered work did not move: helpers %v, state %s", temps.hired, request.State)
			}
		})
	}
}

func TestHandoffToBusyAgentGoesToHelper(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp(r.k("alice"))
	temps := &fakeTemps{r: r}
	r.Temps = temps
	current := r.newTask("alice", "carol", "current")
	r.beginOnTop(current)
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
	waiting := r.newTask("carol", "carol", "handed work")
	r.beginOnTop(waiting)
	r.turnCall("carol", "task.handoff", fmt.Sprintf(`{"task":%d,"to":%q,"note":"please take it","request_id":"hand"}`, waiting, r.k("alice")))
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 1 || r.acting(waiting) != temps.hired[0] {
		t.Fatalf("handed work stayed at %s; helpers %v", r.acting(waiting), temps.hired)
	}
}

func TestHelperHandbackStaysWithItsAgent(t *testing.T) {
	const noRoom = false
	r, temps, _, waiting := tempRig(t, noRoom)
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 1 {
		t.Fatalf("no helper: %v", temps.hired)
	}
	helper := temps.hired[0]
	r.refusedCall(helper, "task.handoff", fmt.Sprintf(`{"task":%d,"to":%q,"note":"cannot continue","request_id":"first"}`, waiting, r.k("alice")), "agent is busy")
	r.turnCall(helper, "task.handoff", fmt.Sprintf(`{"task":%d,"to":%q,"note":"cannot continue","request_id":"second"}`, waiting, r.k("alice")))
	r.must(team.SetHiredFor(r.DB, helper, 0))
	temps.hired = nil
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 0 || r.acting(waiting) != r.k("alice") {
		t.Fatalf("handback was hired again: %v", temps.hired)
	}
}

func TestBlockedNewWorkIsPlacedWhenFreed(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		busy   bool
		noRoom bool
	}{
		{name: "free"},
		{name: "busy", busy: true},
		{name: "no room", busy: true, noRoom: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			r := newRig(t)
			r.bigTeam()
			r.agentUp(r.k("alice"))
			temps := &fakeTemps{r: r, noRoom: scenario.noRoom}
			r.Temps = temps
			blocker := r.newTask("carol", "carol", "first")
			out := r.turnCall("carol", "task.new", fmt.Sprintf(`{"owner":%q,"title":"waiting","body":"the work","blocked_by":%d,"no_parent":true,"request_id":"blocked"}`, r.k("alice"), blocker))
			waiting := int64(out["result"].(map[string]any)["task"].(float64))
			task, err := db.GetTask(r.DB, waiting)
			r.must(err)
			if task.SentAt.Valid {
				t.Fatal("blocked work was sent")
			}
			if scenario.busy {
				current := r.newTask("alice", "carol", "current")
				r.beginOnTop(current)
				r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
			}
			r.done(blocker, "done")
			_, err = r.ReleaseEndedBlockers()
			r.must(err)
			r.must(r.SweepTaskQueue(r.clock))
			if scenario.busy && !scenario.noRoom {
				if len(temps.hired) != 1 || r.acting(waiting) != temps.hired[0] {
					t.Fatalf("work stayed with %s; helpers %v", r.acting(waiting), temps.hired)
				}
			} else if scenario.busy {
				r.must(r.SweepHolds(r.clock))
				hold := readHold(r.DB, waiting)
				if len(temps.hired) != 0 || hold == nil || !strings.Contains(hold.Why, "accounts over pace") {
					t.Fatalf("waiting reason = %+v; helpers %v", hold, temps.hired)
				}
			} else if current, held, _ := db.CurrentTask(r.DB, r.k("alice")); !held || current != waiting {
				t.Fatalf("free agent did not receive task: %d, %v", current, held)
			}
			for _, line := range r.term.typed {
				if strings.Contains(line, "is unblocked") {
					t.Fatalf("unexpected unblock notice: %s", line)
				}
			}
		})
	}
}

func TestPreviouslyBlockedOriginalDeliveryIsPlacedOnEitherReleasePath(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(fmt.Sprintf("manual=%v", manual), func(t *testing.T) {
			r := newRig(t)
			r.bigTeam()
			r.agentUp(r.k("alice"))
			temps := &fakeTemps{r: r}
			r.Temps = temps
			out := r.turnCall("carol", "task.new", fmt.Sprintf(`{"owner":%q,"title":"old waiting work","no_parent":true,"request_id":"new"}`, r.k("alice")))
			waiting := int64(out["result"].(map[string]any)["task"].(float64))
			delivery, err := db.LiveDelivery(r.DB, waiting, r.k("alice"))
			r.must(err)
			if delivery == nil {
				t.Fatal("missing task delivery")
			}
			_, err = r.DB.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", delivery.ID)
			r.must(err)
			blocker := r.newTask("carol", "carol", "blocker")
			r.must(db.AddBlock(r.DB, waiting, blocker))
			const held = false
			r.must(db.SetCurrentTask(r.DB, r.k("alice"), 0, held))
			current := r.newTask("alice", "carol", "current")
			r.beginOnTop(current)
			r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
			r.term.typed = nil
			if manual {
				r.turnCall("carol", "task.edit", fmt.Sprintf(`{"task":%d,"unblock":%d,"request_id":"unblock"}`, waiting, blocker))
			} else {
				r.done(blocker, "done")
				_, err := r.ReleaseEndedBlockers()
				r.must(err)
			}
			r.must(r.SweepTaskQueue(r.clock))
			if len(temps.hired) != 1 || r.acting(waiting) != temps.hired[0] {
				t.Fatalf("original task did not reach helper: %v", temps.hired)
			}
			if !strings.Contains(strings.Join(r.term.typed, "\n"), "stop work on it") {
				t.Fatalf("agent was not told to stop: %v", r.term.typed)
			}
		})
	}
}

func TestBlockingASeenUnbegunDeliveryTellsItsAgentToStop(t *testing.T) {
	for _, seen := range []string{"delivered_at", "typed_at", "landed_at", "read_at"} {
		t.Run(seen, func(t *testing.T) {
			r := newRig(t)
			r.bigTeam()
			r.agentUp(r.k("alice"))
			out := r.turnCall("carol", "task.new", fmt.Sprintf(`{"owner":%q,"title":"work","no_parent":true,"request_id":"new"}`, r.k("alice")))
			waiting := int64(out["result"].(map[string]any)["task"].(float64))
			delivery, err := db.LiveDelivery(r.DB, waiting, r.k("alice"))
			r.must(err)
			if delivery == nil {
				t.Fatal("missing task delivery")
			}
			_, err = r.DB.Exec("UPDATE board_requests SET delivered_at = CASE WHEN ? = 'delivered_at' THEN 1 END, typed_at = CASE WHEN ? = 'typed_at' THEN 1 END, "+
				"landed_at = CASE WHEN ? = 'landed_at' THEN 1 END, read_at = CASE WHEN ? = 'read_at' THEN 1 END WHERE id = ?", seen, seen, seen, seen, delivery.ID)
			r.must(err)
			blocker := r.newTask("carol", "carol", "blocker")
			r.term.typed = nil
			r.turnCall("carol", "task.edit", fmt.Sprintf(`{"task":%d,"blocked_by":%d,"request_id":"block"}`, waiting, blocker))
			if !strings.Contains(strings.Join(r.term.typed, "\n"), "stop work on it") {
				t.Fatalf("agent was not told to stop: %v", r.term.typed)
			}
		})
	}
}

func TestSeveralBlockedTasksGiveTheFreeAgentOneAndHelpersTheRest(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp(r.k("alice"))
	temps := &fakeTemps{r: r}
	r.Temps = temps
	blocker := r.newTask("carol", "carol", "first")
	var waiting []int64
	for number := 0; number < 3; number++ {
		out := r.turnCall("carol", "task.new", fmt.Sprintf(`{"owner":%q,"title":"waiting %d","blocked_by":%d,"no_parent":true,"request_id":"blocked%d"}`, r.k("alice"), number, blocker, number))
		waiting = append(waiting, int64(out["result"].(map[string]any)["task"].(float64)))
	}
	r.done(blocker, "done")
	_, err := r.ReleaseEndedBlockers()
	r.must(err)
	current, held, err := db.CurrentTask(r.DB, r.k("alice"))
	r.must(err)
	if !held || current != waiting[0] {
		t.Fatalf("current = %d, held %v", current, held)
	}
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 1 || r.acting(waiting[1]) != temps.hired[0] || r.acting(waiting[2]) != r.k("alice") {
		t.Fatalf("first helper: %v", temps.hired)
	}
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 2 || r.acting(waiting[2]) != temps.hired[1] {
		t.Fatalf("second helper: %v", temps.hired)
	}
}

func TestBlockingAnOriginalDeliveryKeepsBegunWork(t *testing.T) {
	for _, begun := range []bool{false, true} {
		t.Run(fmt.Sprintf("begun=%v", begun), func(t *testing.T) {
			r := newRig(t)
			r.bigTeam()
			r.agentUp(r.k("alice"))
			temps := &fakeTemps{r: r}
			r.Temps = temps
			out := r.turnCall("carol", "task.new", fmt.Sprintf(`{"owner":%q,"title":"work","no_parent":true,"request_id":"new"}`, r.k("alice")))
			waiting := int64(out["result"].(map[string]any)["task"].(float64))
			if begun {
				r.beginOnTop(waiting)
			}
			blocker := r.newTask("carol", "carol", "blocker")
			r.turnCall("carol", "task.edit", fmt.Sprintf(`{"task":%d,"blocked_by":%d,"request_id":"block"}`, waiting, blocker))
			current := r.newTask("alice", "carol", "current")
			r.beginOnTop(current)
			r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
			r.done(blocker, "done")
			_, err := r.ReleaseEndedBlockers()
			r.must(err)
			r.must(r.SweepTaskQueue(r.clock))
			if begun && (len(temps.hired) != 0 || r.acting(waiting) != r.k("alice")) {
				t.Fatalf("begun task moved: %v", temps.hired)
			}
			if !begun && (len(temps.hired) != 1 || r.acting(waiting) != temps.hired[0]) {
				t.Fatalf("unbegun task did not go to a helper: %v", temps.hired)
			}
		})
	}
}

func TestPersonChosenTaskStaysWhileWaitingWorkGoesToAHelper(t *testing.T) {
	for _, noRoom := range []bool{false, true} {
		t.Run(fmt.Sprintf("noRoom=%v", noRoom), func(t *testing.T) {
			r, temps, first, _ := tempRig(t, noRoom)
			r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
			r.must(db.SetTaskDeviceBy(r.DB, first, "machine", "p1"))
			r.overrun(first)
			r.must(r.SweepTaskQueue(r.clock))
			if current, _, err := db.CurrentTask(r.DB, r.k("alice")); err != nil || current != first {
				t.Fatalf("current = %d, err = %v", current, err)
			}
			if got := len(temps.hired); got != map[bool]int{false: 1, true: 0}[noRoom] {
				t.Fatalf("hired %d", got)
			}
		})
	}
}

func TestPersonsSeatKeepsItsChosenTaskAndWaitingWorkSaysOwner(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	_, err := r.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	r.must(err)
	seat, err := team.SeatFor(r.DB, r.k("alice"), "p2", r.clock)
	r.must(err)
	r.agentUp(seat)
	temps := &fakeTemps{r: r, noRoom: true}
	r.Temps = temps
	first := r.newTask(seat, "p2", "current")
	r.beginOnTop(first)
	r.must(db.SetTaskDeviceBy(r.DB, first, "machine", "p2"))
	r.must(sessiontest.Set(r.DB, seat, states.Idle, 0, ""))
	r.overrun(first)
	waiting := r.newTask(seat, "p2", "waiting")
	r.must(r.SweepTaskQueue(r.clock))
	r.must(r.SweepHolds(r.clock))
	if current, _, err := db.CurrentTask(r.DB, seat); err != nil || current != first || len(temps.hired) != 0 {
		t.Fatalf("current %d, helpers %v: %v", current, temps.hired, err)
	}
	if rec := readHold(r.DB, waiting); rec == nil || rec.On != "owner" {
		t.Fatalf("waiting reason: %+v", rec)
	}
}

func TestAutomaticDeviceDoesNotKeepAnIdleTask(t *testing.T) {
	const noRoom = false
	r, temps, first, second := tempRig(t, noRoom)
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
	r.must(db.SetTaskDevice(r.DB, first, "machine"))
	r.overrun(first)
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 0 {
		t.Fatalf("hired %v", temps.hired)
	}
	if current, _, err := db.CurrentTask(r.DB, r.k("alice")); err != nil || current != second {
		t.Fatalf("current = %d, err = %v", current, err)
	}
}

func (r *rig) told(agent string, tid int64) bool {
	r.t.Helper()
	var n int
	r.must(r.DB.QueryRow(`SELECT COUNT(*) FROM requests q JOIN task_requests l ON l.request_id = q.id WHERE q.target = ? AND l.task_id = ?`,
		agent, tid).Scan(&n))
	return n > 0
}

// A task queued to an agent mid-turn on another goes to a seat of it, which starts on it, and the agent's turn gets nothing of it.
func TestATaskForAnAgentMidTurnGoesToASeatOfIt(t *testing.T) {
	r, temps, first, second := tempRig(t, false)
	typed := len(r.term.typed)
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 1 {
		t.Fatalf("hired %v", temps.hired)
	}
	temp := temps.hired[0]
	if got := r.acting(second); got != temp {
		t.Fatalf("T%d is %s's, want the temp %s's", second, got, temp)
	}
	if cur, ok, _ := db.CurrentTask(r.DB, temp); !ok || cur != second {
		t.Fatalf("the temp holds %d %v", cur, ok)
	}
	if !r.told(temp, second) {
		t.Fatal("the temp was not given the task")
	}
	if r.told(r.k("alice"), second) {
		t.Fatal("alice was told of the task her temp took")
	}
	for _, s := range r.term.typed[typed:] {
		if strings.Contains(s, "typo") && !strings.Contains(s, "temp of") {
			t.Fatalf("typed to alice: %q", s)
		}
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k("alice")); cur != first {
		t.Fatalf("alice holds %d, not her own T%d", cur, first)
	}
	if from, _ := team.Temps(r.DB); from[temp] != r.k("alice") {
		t.Fatalf("temps %v", from)
	}
}

// With no room for a seat the task waits for the agent as it always did, and nobody else is given it.
func TestWithNoSeatTheTaskWaitsForTheBusyAgent(t *testing.T) {
	r, _, first, second := tempRig(t, true)
	r.must(r.SweepTaskQueue(r.clock))
	if got := r.acting(second); got != r.k("alice") {
		t.Fatalf("T%d went to %s", second, got)
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k("alice")); cur != first {
		t.Fatalf("alice holds %d", cur)
	}
	if r.told(r.k("alice"), second) {
		t.Fatal("alice was told of a task behind her current one")
	}
}

// A task left waiting for its busy agent because every account is over its pace says so, short, where the board shows why it waits.
func TestATaskWithNoSeatOverPaceSaysSoInItsWait(t *testing.T) {
	const noSeatCanStart = true
	r, _, _, second := tempRig(t, noSeatCanStart)
	r.must(r.SweepTaskQueue(r.clock))
	r.must(r.SweepHolds(r.clock))
	want := addr.Ref(r.k("alice")) + " is busy · accounts over pace"
	if rec := readHold(r.DB, second); rec == nil || rec.Why != want || rec.On != "full" {
		t.Fatalf("hold %+v, want %q", rec, want)
	}
}

func TestWaitingTaskNamesHelperCapacityAsFull(t *testing.T) {
	for _, reason := range []string{"machine is busy", "workspace has no slot"} {
		const noRoom = true
		r, temps, _, second := tempRig(t, noRoom)
		temps.why, temps.full = reason, true
		r.must(r.SweepHolds(r.clock))
		if rec := readHold(r.DB, second); rec == nil || rec.On != "full" || !strings.Contains(rec.Why, reason) {
			t.Fatalf("hold %+v for %q", rec, reason)
		}
	}
}

// Room short for another reason than pace leaves the wait as it was: behind the agent's current task.
func TestATaskWithNoSeatForAnotherReasonWaitsBehindTheCurrentTask(t *testing.T) {
	const noSeatCanStart = true
	r, temps, first, second := tempRig(t, noSeatCanStart)
	temps.why = "no account can take one more agent"
	r.must(r.SweepTaskQueue(r.clock))
	r.must(r.SweepHolds(r.clock))
	if rec := readHold(r.DB, second); rec == nil || !strings.HasPrefix(rec.Why, fmt.Sprintf("behind T%d", first)) {
		t.Fatalf("hold %+v", rec)
	}
}

// An agent not mid-turn hires nobody: one that is free takes the task itself, as before.
func TestAnIdleAgentTakesTheTaskItself(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp(r.k("alice"))
	temps := &fakeTemps{r: r}
	r.Temps = temps
	tid := r.newTask("alice", "carol", "a typo")
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 0 {
		t.Fatalf("hired %v", temps.hired)
	}
	if cur, ok, _ := db.CurrentTask(r.DB, r.k("alice")); !ok || cur != tid {
		t.Fatalf("alice holds %d %v", cur, ok)
	}
}

// One sweep hires one seat: the next task waits until that seat's session is up, so each hire meets the limits on its own.
func TestOneSweepHiresOneSeat(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	third := r.newTask("alice", "carol", "another typo")
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 1 || r.acting(second) != temps.hired[0] || r.acting(third) != r.k("alice") {
		t.Fatalf("hired %v; T%d is %s's, T%d %s's", temps.hired, second, r.acting(second), third, r.acting(third))
	}
}

// requests is the bodies of the says to agent, oldest first.
func (r *rig) says(agent string) []string {
	r.t.Helper()
	rows, err := r.DB.Query("SELECT body FROM requests WHERE target = ? AND kind = 'say' ORDER BY id", agent)
	r.must(err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		r.must(rows.Scan(&b))
		out = append(out, b)
	}
	return out
}

// The agent passes the founder's word on as a comment on the task its seat holds: it reaches the seat mid-turn, as the founder's own
// comment there does, which the agent is told too.
func TestTheAgentsCommentOnItsSeatsTaskReachesTheSeatAsTheFoundersDoes(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	r.must(sessiontest.Set(r.DB, seat, states.Running, 0, ""))
	r.term.typed, r.term.modes = nil, nil
	r.CommentChanged(second, 0, r.k("alice"), "added", "use the new copy", false, nil)
	r.CommentChanged(second, 0, r.k("human"), "added", "and keep the old link", false, nil)
	got := r.says(seat)
	if len(got) != 2 || !strings.Contains(got[0], "use the new copy") || !strings.Contains(got[1], "keep the old link") {
		t.Fatalf("the seat was told %q", got)
	}
	if len(r.term.typed) != 3 || len(r.term.modes) != 3 || r.term.modes[0] != r.term.modes[1] {
		t.Fatalf("typed %q as %v: the agent's comment and the founder's go the same way", r.term.typed, r.term.modes)
	}
	if said := r.says(r.k("alice")); len(said) != 1 || !strings.Contains(said[0], "keep the old link") || !strings.Contains(said[0], "answer <@p1> in one comment on T") {
		t.Fatalf("alice was told %q: the founder's comment, to answer, and not her own", said)
	}
}

// Once a seat's task is over and it sits idle, a comment on that task and a task handed to it reach the agent it is of.
func TestAnIdleSeatsWordsReachItsAgent(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	r.must(team.SetHiredFor(r.DB, seat, 0))
	r.CommentChanged(second, 0, r.k("carol"), "added", "thanks, one more thing", true, nil)
	if said := r.says(seat); len(said) != 0 {
		t.Fatalf("the idle seat was told %q", said)
	}
	if said := r.says(r.k("alice")); len(said) != 1 || !strings.Contains(said[0], "one more thing") {
		t.Fatalf("alice was told %q", said)
	}
	third := r.newTask("carol", "carol", "another typo")
	r.must(taskwrites.HandOffAsDaemon(r.DB, r.home, r.Env, third, seat, "yours"))
	if got := r.acting(third); got != r.k("alice") {
		t.Fatalf("handed to the idle seat, T%d is %s's", third, got)
	}
}

// A founder's message to an agent with a seat at work carries one line after the founder's words: task.request for new work, the tasks its
// seats hold, and where a word for one goes. An agent mid-turn with no seat at work gets only the first; a free one, none. The message
// still lands: the transcript ends with what was typed.
func TestTheFoundersMessageToABusyAgentSaysWhatRunsBesideIt(t *testing.T) {
	r, _, typed := typedRig(t)
	bob := r.k("bob")
	r.Temps = &fakeTemps{r: r}
	plain := r.founderSays(bob, "hi")
	if got, err := r.TellNow(r.DB, plain); err != nil || got != "sent" {
		t.Fatalf("%q %v", got, err)
	}
	eventually(t, func() bool { return len(typed()) == 1 })
	if typed()[0] != "hi" {
		t.Fatalf("a free agent with no seat at work: %q", typed()[0])
	}
	r.must(sessiontest.Set(r.DB, bob, states.Running, 0, ""))
	footer := r.newTask("bob", "carol", "the footer")
	r.seat(bob, footer)
	rid := r.founderSays(bob, "and the header?")
	if got, err := r.TellNow(r.DB, rid); err != nil || got != "sent" {
		t.Fatalf("%q %v", got, err)
	}
	eventually(t, func() bool { return len(typed()) == 2 })
	row, err := db.GetRequest(r.DB, rid)
	r.must(err)
	want := fmt.Sprintf("and the header?\n\nTo give this to a temp: `hl task request %s \"<title>\"`. "+
		"Your temps are on T%d \"the footer\"; a word for one goes there: `hl task comment T<n> add \"...\"`.", db.MsgNameOf(r.DB, row.Ref), footer)
	if typed()[1] != want {
		t.Fatalf("typed %q\nwant  %q", typed()[1], want)
	}
	eventually(t, func() bool { row, _ := db.GetRequest(r.DB, rid); return row.LandedAt.Valid })
}

// The founder's new work for a busy agent becomes a task with task.request, as that line says, and a seat of the agent takes it: it is
// the founder's, not one the agent queued for itself.
func TestTheFoundersNewWorkForABusyAgentGoesToASeatThroughTaskRequest(t *testing.T) {
	r, temps, first, _ := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock)) // the queued T<second> takes the first seat
	rid := r.founderSays(r.k("alice"), "also fix the footer")
	r.must(db.MarkLanded(r.DB, rid)) // alice read it, mid-turn, and acts on it
	res, _ := r.callAs("alice", fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.request","params":{"request":%d,"request_id":"q1"}}`, rid))["result"].(map[string]any)
	if res == nil {
		t.Fatal("task.request refused")
	}
	tid := int64(res["task"].(float64))
	r.clock += HireRetryS
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 2 || r.acting(tid) != temps.hired[1] {
		t.Fatalf("seats %v; T%d is %s's", temps.hired, tid, r.acting(tid))
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k("alice")); cur != first {
		t.Fatalf("alice holds %d, not her own T%d", cur, first)
	}
}

// Work given to a seat goes to its agent, idle or at work on another task: by task.new, an assignee change and a handoff. A seat at work
// on that same task keeps it, and the daemon's own hire still reaches the seat.
func TestATaskGivenToASeatGoesToItsAgent(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	alice := r.k("alice")
	if got := r.acting(second); got != seat {
		t.Fatalf("the daemon's hire: T%d is %s's, want the seat %s's", second, got, seat)
	}
	out := r.turnCall("carol", "task.new", fmt.Sprintf(`{"owner":%q,"title":"a third typo","body":"b","time_box":"1h","no_parent":true,"request_id":"n1"}`, seat))
	opened := int64(out["result"].(map[string]any)["task"].(float64))
	if got := r.owner(opened); got != alice {
		t.Fatalf("task.new to the seat at work on T%d: assignee %s", second, got)
	}
	edited := r.newTask("carol", "carol", "a fourth typo")
	r.turnCall("carol", "task.edit", fmt.Sprintf(`{"task":%d,"owner":%q,"request_id":"e1"}`, edited, seat))
	if got := r.owner(edited); got != alice {
		t.Fatalf("assignee changed to the seat: %s", got)
	}
	handed := r.newTask("carol", "carol", "a fifth typo")
	r.must(taskwrites.HandOffAsDaemon(r.DB, r.home, r.Env, handed, seat, "yours"))
	if got := r.acting(handed); got != alice {
		t.Fatalf("handed to the seat at work on another task, T%d is %s's", handed, got)
	}
	// the seat at work on it keeps it: naming it again changes nothing, where a move to alice would be an edit
	r.refusedCall("carol", "task.edit", fmt.Sprintf(`{"task":%d,"owner":%q,"request_id":"e2"}`, second, seat), "nothing to edit")
	if got := r.owner(second); got != seat {
		t.Fatalf("the seat at work on T%d lost it: %s", second, got)
	}
}

func (r *rig) owner(tid int64) string {
	r.t.Helper()
	var o string
	r.must(r.DB.QueryRow("SELECT owner FROM tasks WHERE id = ?", tid).Scan(&o))
	return o
}

// Landing is serial: a task for its workspace's land_by agent mid-turn waits for it, and no seat of it is hired; land_by naming another
// agent leaves the hire as it was.
func TestTheLandByAgentGetsNoTemp(t *testing.T) {
	for _, landBy := range []string{"alice", "bob", "bob,alice"} { // the last names two landers, alice one of them
		r, temps, first, second := tempRig(t, false)
		ws, ok, err := team.WorkspaceID(r.DB, "alice")
		r.must(err)
		if !ok {
			t.Fatal("no workspace alice")
		}
		var keys []string
		for _, n := range strings.Split(landBy, ",") {
			keys = append(keys, r.k(n))
		}
		r.must(team.SetRule(r.DB, ws, team.RuleLandBy, strings.Join(keys, ","), "p1", 1))
		hold, _ := r.ForTemps(r.DB, r.k("carol"), r.k("alice"), "")
		r.must(r.SweepTaskQueue(r.clock))
		if landBy == "bob" {
			if !hold || len(temps.hired) != 1 {
				t.Fatalf("land_by %s: hired %v", landBy, temps.hired)
			}
			continue
		}
		if len(temps.hired) != 0 {
			t.Fatalf("hired %v for the land_by agent", temps.hired)
		}
		if hold {
			t.Fatal("a new task for the land_by agent is held for a temp")
		}
		if got := r.acting(second); got != r.k("alice") {
			t.Fatalf("T%d went to %s", second, got)
		}
		if cur, _, _ := db.CurrentTask(r.DB, r.k("alice")); cur != first {
			t.Fatalf("alice holds %d", cur)
		}
	}
}

// A seat of an agent hired before it became land_by does not keep the tasks waiting for it from it once it is free.
func TestALandByAgentWithASeatAtWorkTakesItsTasks(t *testing.T) {
	r, temps, first, _ := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 1 {
		t.Fatalf("hired %v", temps.hired)
	}
	ws, _, err := team.WorkspaceID(r.DB, "alice")
	r.must(err)
	r.must(team.SetRule(r.DB, ws, team.RuleLandBy, alice, "p1", 1))
	third := r.newTask("alice", "carol", "the footer")
	r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"shipped","request_id":"d1"}`, first))
	r.must(sessiontest.Set(r.DB, alice, states.Idle, 0, ""))
	r.clock += HireRetryS
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 1 {
		t.Fatalf("hired %v for the land_by agent", temps.hired)
	}
	if cur, _, _ := db.CurrentTask(r.DB, alice); cur != third {
		t.Fatalf("alice holds %d, want T%d", cur, third)
	}
}
