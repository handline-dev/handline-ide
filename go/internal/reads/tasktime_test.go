package reads

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/scheduler/tick"
)

func segmentsOf(t *testing.T, e *Env, tid, now int64) []string {
	t.Helper()
	got, err := e.taskTimeAt(tid, now)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range got.(map[string]any)["segments"].([]map[string]any) {
		from, _ := time.Parse(time.RFC3339, s["from"].(string))
		out = append(out, fmt.Sprintf("%v %v %d-%d", s["kind"], s["text"], from.Unix(), from.Unix()+s["seconds"].(int64)))
	}
	return out
}

type ownerWaitClockPorts struct {
	tick.TimeboxPorts
	waiting bool
}

func (p *ownerWaitClockPorts) TaskDoing(db.Q, *db.Task) bool { return true }
func (p *ownerWaitClockPorts) OwnerWaits(db.Q, string) bool  { return p.waiting }

func TestOwnerWaitKeepsTaskClockAndTimeBoxTogether(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, timeout_s) VALUES(1, 'a', 'bob', 'amy', 1000, 100)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(1000, 'bob', 'task_start', '{"task_id": 1}')`)
	ports := &ownerWaitClockPorts{}
	clock := &tick.Timebox{Ports: ports}
	tk := &tick.Tick{Q: e.DB}
	clock.SweepTaskTimeouts(tk, 1000)
	ports.waiting = true
	clock.SweepTaskTimeouts(tk, 1040)
	row, err := queryOne(e.DB, "SELECT * FROM tasks WHERE id = 1")
	if err != nil {
		t.Fatal(err)
	}
	paused := taskClock(row, "doing", &taskFacts{}).(map[string]any)["left_s"]
	timeline, err := e.taskTimeAt(1, 1100)
	if err != nil {
		t.Fatal(err)
	}
	left := timeline.(map[string]any)["box"].(map[string]any)["left_s"]
	if paused != int64(60) || left != paused {
		t.Fatalf("paused clock %v, timeline %v; want 60", paused, left)
	}
	ports.waiting = false
	clock.SweepTaskTimeouts(tk, 1200)
	row, err = queryOne(e.DB, "SELECT * FROM tasks WHERE id = 1")
	if err != nil {
		t.Fatal(err)
	}
	timeline, err = e.taskTimeAt(1, 1210)
	if err != nil {
		t.Fatal(err)
	}
	left = timeline.(map[string]any)["box"].(map[string]any)["left_s"]
	if left != int64(50) || row.i("timeout_at")-1210 != left {
		t.Fatalf("deadline %v, timeline %v; want 50 left", row.i("timeout_at"), left)
	}
}

// wantSegments fails unless task tid's segments at now read want, in order.
func wantSegments(t *testing.T, e *Env, tid, now int64, want ...string) {
	t.Helper()
	if got := segmentsOf(t, e, tid, now); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("segments:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOwnerWaitEventsPauseTaskTimeAndItsBox(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, timeout_s) VALUES(1, 'a', 'bob', 'amy', 100, 100)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES
		(100, 'bob', 'task_start', '{"task_id": 1}'),
		(140, 'bob', 'owner_wait', '{"task_id": 1, "on": true}'),
		(200, 'bob', 'owner_wait', '{"task_id": 1, "on": false}')`)
	wantSegments(t, e, 1, 210, "working  100-140", "waiting needs you 140-200", "working  200-210")
	got, err := e.taskTimeAt(1, 210)
	if err != nil {
		t.Fatal(err)
	}
	if left := got.(map[string]any)["box"].(map[string]any)["left_s"]; left != int64(50) {
		t.Fatalf("box left = %v, want 50", left)
	}
}

// A task queued, then waiting on the founder's answer, then blocked by another task, then worked, with its holder at an account's wall and
// restarting in the middle of the work.
func TestATasksTimeIsItsWaitsAndItsWorkInOrderWithNoGap(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at) VALUES(1, 'a', 'bob', 'amy', 100, 400)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at) VALUES(2, 'b', 'cy', 'bob', 200, 300)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, state_at, kind) VALUES(1, 110, 'bob', 'p1', 'which one?', 'answered', 200, 'ask')")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
	for _, ev := range []struct {
		ts        int
		who, kind string
		payload   string
	}{
		{110, "bob", "task_start", `{"task_id": 1}`},
		{200, "bob", "block_task", `{"task_id": 1, "blocks_on": 2}`},
		{320, "bob", "park", `{"kind": "usage"}`},
		{339, "bob", "wake", `{}`},
		{340, "bob", "launching", `{}`},
		{350, "bob", "SessionStart", `{}`},
	} {
		run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, ?)", ev.ts, ev.who, ev.kind, ev.payload)
	}
	wantSegments(t, e, 1, 1000, "queued queued 100-110", "waiting needs you 110-200", "waiting blocked by T2 200-300", "working  300-320",
		"waiting wall 320-339", "working  339-340", "starting agent starting 340-350", "working  350-400")
}

// An open task runs to now, and a report waits on whoever accepts it.
func TestAnOpenTasksTimeRunsToNowAndAReportWaitsOnItsAccepter(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 100)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(100, 'bob', 'task_start', '{"task_id": 1}'), (150, 'bob', 'task_report', '{"task_id": 1, "to": "amy"}')`)
	wantSegments(t, e, 1, 200, "working  100-150", "waiting waiting on amy 150-200")
}

// Where a founder ask and a blocker overlap, the stretch shows the founder: the wait the founder can end first.
func TestAFounderAskOverABlockerShowsAsTheFounderWait(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 100), (2, 'b', 'cy', 'bob', 100)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, state_at, kind) VALUES(1, 160, 'bob', 'p1', 'which one?', 'answered', 200, 'ask')")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(100, 'bob', 'task_start', '{"task_id": 1}'), (150, 'bob', 'block_task', '{"task_id": 1, "blocks_on": 2}')`)
	wantSegments(t, e, 1, 300, "working  100-150", "waiting blocked by T2 150-160", "waiting needs you 160-200", "waiting blocked by T2 200-300")
}

// Two stretches that touch and read the same are one segment, not two blocks side by side.
func TestTouchingStretchesThatReadTheSameAreOneSegment(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 100)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, state_at, kind) VALUES(1, 110, 'bob', 'p1', 'one?', 'answered', 150, 'ask'), "+
		"(2, 150, 'bob', 'p1', 'two?', 'answered', 200, 'ask')")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 2)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(100, 'bob', 'task_start', '{"task_id": 1}')`)
	wantSegments(t, e, 1, 250, "working  100-110", "waiting needs you 110-200", "working  200-250")
}

// Blocked twice on the same task with no unblock between: one wait, not a first span left open to the end.
func TestASecondBlockOnTheSameTaskDoesNotLeaveTheFirstOpen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at) VALUES(1, 'a', 'bob', 'amy', 100, 400), (2, 'b', 'cy', 'bob', 100, 300)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(100, 'bob', 'task_start', '{"task_id": 1}'), `+
		`(150, 'bob', 'block_task', '{"task_id": 1, "blocks_on": 2}'), (200, 'bob', 'block_task', '{"task_id": 1, "blocks_on": 2}'), `+
		`(250, 'bob', 'unblock_task', '{"task_id": 1, "blocks_on": 2}')`)
	wantSegments(t, e, 1, 1000, "working  100-150", "waiting blocked by T2 150-250", "working  250-400")
}

// A founder ask closed with no time on record ends by the task's next event, not at the task's end.
func TestAClosedFounderAskWithNoTimeEndsByTheNextEvent(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at) VALUES(1, 'a', 'bob', 'amy', 100, 400)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 120, 'bob', 'p1', 'which one?', 'answered', 'ask')")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(100, 'bob', 'task_start', '{"task_id": 1}'), (180, 'bob', 'edit_task', '{"task_id": 1}')`)
	wantSegments(t, e, 1, 1000, "working  100-120", "waiting needs you 120-180", "working  180-400")
}

// A delivery that landed in the holder's session is the work begun, with no task_start; a delivery to someone else is not.
func TestADeliveredTaskWithNoStartShowsWorking(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at) VALUES(1, 'a', 'bob', 'amy', 100, 400)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, landed_at) VALUES(1, 100, 'amy', 'bob', 'T1', 'landed', 150)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, landed_at) VALUES(2, 100, 'amy', 'cy', 'T1', 'landed', 120)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 2)")
	wantSegments(t, e, 1, 1000, "queued queued 100-150", "working  150-400")
}

// A turn on the founder is the founder's wait, and an open child waits the task as a blocker does.
func TestTheFoundersTurnAndAnOpenChildAreWaits(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 100)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, done_at) VALUES(2, 'part', 'cy', 'bob', 300, 1, 350)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(100, 'bob', 'task_start', '{"task_id": 1}'),
		(150, 'bob', 'task_turn_push', '{"task_id": 1, "to": "p1"}'), (250, 'p1', 'task_turn_pop', '{"task_id": 1, "agent": "p1"}')`)
	wantSegments(t, e, 1, 400, "working  100-150", "waiting needs you 150-250", "working  250-300", "waiting waiting on T2 300-350", "working  350-400")
}

// A start with no sign of its session being up reads as starting for at most WakeCapS.
func TestAStartWithNoHookIsStartingForAtMostTheCap(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 100)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(100, 'bob', 'task_start', '{"task_id": 1}'), (200, 'bob', 'launching', '{}')`)
	wantSegments(t, e, 1, 1000, "working  100-200", fmt.Sprintf("starting agent starting 200-%d", 200+WakeCapS), fmt.Sprintf("working  %d-1000", 200+WakeCapS))
}

// The box splits the time its clock ran since it last started over - who worked, the waking - and what is left, adding up to its length.
func TestTheBoxSplitsWhatItsClockRanSinceItLastStartedOver(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, timeout_s) VALUES(1, 'a', 'bob', 'amy', 100, 1000)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES
		(100, 'bob', 'task_start', '{"task_id": 1}'),
		(150, 'amy', 'release_task', '{"task_id": 1}'),
		(200, 'bob', 'task_start', '{"task_id": 1}'),
		(300, 'bob', 'launching', '{}'), (310, 'bob', 'SessionStart', '{}'),
		(400, 'bob', 'task_turn_push', '{"task_id": 1, "to": "p1"}'),
		(900, 'p1', 'task_turn_pop', '{"task_id": 1, "agent": "p1"}'),
		(950, 'bob', 'task_turn_push', '{"task_id": 1, "to": "rev"}')`)
	got, err := e.taskTimeAt(1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got.(map[string]any)["box"])
	// bob 200-300, 310-400, 900-950; waking 300-310; rev 950-1000; the founder's turn and the box before the release do not count
	if want := `{"left_s":700,"length_s":1000,"start":"` + ts(int64(200)).(string) + `","waking_s":10,"worked":[{"agent":"bob","seconds":240},{"agent":"rev","seconds":50}]}`; string(b) != want {
		t.Fatalf("got %s\nwant %s", b, want)
	}
	run(t, e, "UPDATE tasks SET done_at = 1000 WHERE id = 1")
	if got, _ := e.taskTimeAt(1, 1000); got.(map[string]any)["box"] != nil {
		t.Fatalf("an ended task has no box: %v", got)
	}
}
