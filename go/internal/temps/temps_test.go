package temps_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	. "github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/kit/yamlcompat"
)

func TestMain(m *testing.M) { storetest.Main(m, []string{"HANDLINE_AGENT", "HANDLINE_TERMINAL"}, nil) }

type rig struct {
	t       *testing.T
	home    string
	db      *sql.DB
	env     *Env
	room    string
	present map[string]bool
	idle    map[string]bool
	closed  []string
	handed  []string
	// handOffErr fails the next handoffs.
	handOffErr error
}

func newRig(t *testing.T) *rig {
	t.Helper()
	home := t.TempDir()
	d := teamtest.Seed(t, home, "team", "team/ui", "team/lander")
	teamtest.Set(t, home, "team/ui", "model", "opus", "effort", "high", "sandbox_allow", "2026-11-26 cert")
	r := &rig{t: t, home: home, db: d, present: map[string]bool{}, idle: map[string]bool{}}
	clock := time.Unix(1_000_000, 0)
	r.env = &Env{DB: d, Home: home, Now: func() time.Time { return clock },
		HandOff: func(tid int64, agent, _ string) error {
			r.handed = append(r.handed, agent)
			if r.handOffErr != nil {
				return r.handOffErr
			}
			_, err := d.Exec("UPDATE tasks SET owner = ? WHERE id = ?", agent, tid)
			return err
		},
		Room:    func(string, int64) (string, bool, hold.Reason) { return r.room, false, hold.Reason{} },
		Session: func(a string) (bool, bool) { return r.present[a], r.idle[a] },
		Close: func(a string) (bool, string) {
			r.closed = append(r.closed, a)
			r.present[a] = false
			return true, ""
		}}
	r.env.HireHandOff = r.env.HandOff
	return r
}

func (r *rig) key(name string) string { return teamtest.Key(r.t, r.home, name) }

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) agents() map[string]bool {
	r.t.Helper()
	out := map[string]bool{}
	for _, k := range paths.ListAgents(r.home) {
		ws, n, err := paths.AgentNamed(r.db, k)
		r.must(err)
		out[ws+"/"+n] = true
	}
	return out
}

// task is a task the lander queued for agent.
func (r *rig) task(agent string) int64 {
	r.t.Helper()
	lander := r.key("team/lander")
	tid, err := db.NewTask(r.db, "a typo", agent, lander, 0, db.DefaultPriority, "", 0, "")
	r.must(err)
	_, err = db.SetTaskQueued(r.db, tid, lander)
	r.must(err)
	return tid
}

func (r *rig) hire(agent string) (seat string, tid int64) {
	r.t.Helper()
	tid = r.task(agent)
	if seat = r.env.Hire(agent, tid, "note"); seat == "" {
		r.t.Fatal("no seat took it")
	}
	return seat, tid
}

// events is the payloads of agent's events of kind, oldest first, without spaces.
func (r *rig) events(agent, kind string) []string {
	r.t.Helper()
	rows, err := r.db.Query("SELECT payload FROM events WHERE agent = ? AND kind = ? ORDER BY id", agent, kind)
	r.must(err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		r.must(rows.Scan(&p))
		out = append(out, strings.ReplaceAll(p, " ", ""))
	}
	return out
}

// over ends seat's task and lets it go: done, session closed at its prompt, and the sweep after.
func (r *rig) over(seat string, tid int64) {
	r.t.Helper()
	_, err := r.db.Exec("UPDATE tasks SET done_evidence = 'fixed', done_at = 1 WHERE id = ?", tid)
	r.must(err)
	r.idle[seat] = true
	r.must(r.env.Sweep())
	r.must(r.env.Sweep())
}

// A seat is the agent's name and the lowest free number, with the agent's settings; its row names the agent and the task it is at work
// on, and the hire is a line in the agent's chat. A second task while the first seat is at work takes a new seat.
func TestAHireTakesASeatWithTheAgentsSettings(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	if _, name, _ := paths.AgentNamed(r.db, seat); name != "ui-2" {
		t.Fatalf("named %q", name)
	}
	if from, _ := paths.HiredFrom(r.db, seat); from != ui {
		t.Fatalf("hired from %q", from)
	}
	if at, _ := team.HiredFor(r.db, seat); at != tid || mustOwner(t, r.db, tid) != seat {
		t.Fatalf("at work on T%d, T%d is %s's", at, tid, mustOwner(t, r.db, tid))
	}
	cfg, err := team.NewRoster(r.home).Read(seat)
	r.must(err)
	if cfg["model"] != "opus" || cfg["effort"] != "high" || cfg["sandbox_allow"] != "2026-11-26 cert" {
		t.Fatalf("settings %v", cfg)
	}
	if got := r.events(ui, HiredEvent); len(got) != 1 || got[0] != `{"seat":"`+seat+`","task_id":`+itoa(tid)+`}` {
		t.Fatalf("hire lines in ui's chat: %v", got)
	}
	r.present[seat] = true
	// a seat's next task is a seat of the agent, the next number while the first is at work
	if next, _ := r.hire(seat); next == seat {
		t.Fatal("a seat at work took a second task")
	} else if _, name, _ := paths.AgentNamed(r.db, next); name != "ui-3" {
		t.Fatalf("second named %q", name)
	} else if from, _ := paths.HiredFrom(r.db, next); from != ui {
		t.Fatalf("second hired from %q", from)
	}
}

// With no room to start one, or when the handoff fails, no seat is at work and nothing else is left behind.
func TestNoRoomOrAFailedHandoffPutsNoSeatToWork(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	before := len(r.agents())
	var asked []string
	var askedTask int64
	r.env.Room = func(a string, task int64) (string, bool, hold.Reason) {
		asked = append(asked, a)
		askedTask = task
		return r.room, false, hold.Reason{}
	}
	tid := r.task(ui)
	r.room = "no account can take one more agent"
	if seat := r.env.Hire(ui, tid, ""); seat != "" {
		t.Fatalf("hired %s with no room", seat)
	}
	if after := len(r.agents()); after != before {
		t.Fatalf("%d agents, were %d", after, before)
	}
	if len(asked) != 1 || asked[0] != ui || askedTask != tid {
		t.Fatalf("room asked for %v, want the agent the seat would be of", asked)
	}
	r.room, r.handOffErr = "", errors.New("refused")
	if seat := r.env.Hire(ui, tid, ""); seat != "" {
		t.Fatalf("a failed handoff left %s at work", seat)
	}
	seats, err := team.TempsOf(r.db, ui)
	r.must(err)
	for _, s := range seats {
		if at, _ := team.HiredFor(r.db, s); at != 0 {
			t.Fatalf("%s at work on T%d", s, at)
		}
	}
	if len(r.events(ui, HiredEvent)) != 0 || mustOwner(t, r.db, tid) != ui {
		t.Fatalf("a failed hire left a line or moved T%d", tid)
	}
}

func TestFailedHireDoesNotClearAReplacementHire(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	first := r.task(ui)
	second := r.task(ui)
	var seat string
	r.env.HireHandOff = func(_ int64, target, _ string) error {
		seat = target
		r.must(team.SetHiredFor(r.db, seat, 0))
		r.must(team.SetHiredFor(r.db, seat, second))
		return errors.New("hire was replaced")
	}
	if got := r.env.Hire(ui, first, "note"); got != "" {
		t.Fatalf("failed hire returned %s", got)
	}
	if at, err := team.HiredFor(r.db, seat); err != nil || at != second {
		t.Fatalf("replacement hire = %d, %v", at, err)
	}
}

// Its task over, a seat's session is closed at its prompt; then it gives its desk back and sits idle, its row kept: the leave is a line
// in the agent's chat that says how the task ended, a word to it reaches the agent, and the agent's next task takes it, on a fresh
// conversation with no handoff.
func TestASeatStaysIdleOnceItsTaskIsOverAndTheNextHireTakesItFresh(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	r.present[seat] = true
	r.must(r.env.Sweep())
	if at, _ := team.HiredFor(r.db, seat); at != tid {
		t.Fatal("let go while its task is open")
	}
	_, err := r.db.Exec("UPDATE tasks SET done_evidence = 'fixed', done_at = 1 WHERE id = ?", tid)
	r.must(err)
	r.must(r.env.Sweep())
	if len(r.closed) != 0 {
		t.Fatal("closed mid-turn")
	}
	if to, _ := paths.Reaches(r.db, seat); to != seat {
		t.Fatalf("a word to the seat at work reaches %s", to)
	}
	r.idle[seat] = true
	r.must(r.env.Sweep())
	if at, _ := team.HiredFor(r.db, seat); len(r.closed) != 1 || at != tid {
		t.Fatalf("closed %v, at work on T%d; it leaves once its session is gone", r.closed, at)
	}
	r.must(r.env.Sweep())
	if at, _ := team.HiredFor(r.db, seat); at != 0 || !r.agents()["team/ui-2"] {
		t.Fatalf("at work on T%d, or its row went", at)
	}
	if got := r.events(ui, LeftEvent); len(got) != 1 || got[0] != `{"seat":"`+seat+`","task_id":`+itoa(tid)+`,"ended":"done"}` {
		t.Fatalf("leave lines in ui's chat: %v", got)
	}
	if to, _ := paths.Reaches(r.db, seat); to != ui {
		t.Fatalf("a word to the idle seat reaches %s", to)
	}
	if to, _ := paths.Reaches(r.db, ui); to != ui {
		t.Fatalf("a word to the agent reaches %s", to)
	}
	r.must(r.env.Sweep())
	if len(r.events(ui, LeftEvent)) != 1 {
		t.Fatal("an idle seat left again")
	}
	// what its last task left: a conversation to resume and a handoff
	_, err = r.db.Exec("INSERT INTO agent_state(agent, state, updated, resume_session, handoff) VALUES(?, 'IDLE', 1, 's-old', 'old work')", seat)
	r.must(err)
	note := paths.HandoffNoteFile(r.home, seat, 12)
	r.must(os.MkdirAll(filepath.Dir(note), 0o755))
	r.must(os.WriteFile(note, []byte("old work"), 0o644))
	next, tid2 := r.hire(ui)
	if next != seat {
		t.Fatalf("the next task took %s, not the idle seat %s", next, seat)
	}
	row, err := db.GetAgentState(r.db, seat)
	r.must(err)
	if row.ResumeSession.String != "" {
		t.Fatalf("resumes %q", row.ResumeSession.String)
	}
	if h, _ := db.GetHandoff(r.db, seat); h != "" {
		t.Fatalf("carries the handoff %q", h)
	}
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Fatal("its handoff note is still there")
	}
	// with both at work and then both idle, the lowest takes the next
	r.present[seat] = true
	third, tid3 := r.hire(ui)
	r.over(seat, tid2)
	r.over(third, tid3)
	if again, _ := r.hire(ui); again != seat {
		t.Fatalf("took %s, not the lowest idle seat %s", again, seat)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func mustOwner(t *testing.T, q db.Q, tid int64) string {
	t.Helper()
	var owner string
	if err := q.QueryRow("SELECT owner FROM tasks WHERE id = ?", tid).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	return owner
}

// A seat's task with someone else's turn on top (the founder's, a checker's) is still its work: it does not leave.
func TestASeatWhoseTaskWaitsOnATurnStaysAtWork(t *testing.T) {
	r := newRig(t)
	ui, lander := r.key("team/ui"), r.key("team/lander")
	seat, tid := r.hire(ui)
	r.must(db.PushTurn(r.db, tid, db.Turn{Agent: lander, By: seat, Since: 1}))
	r.present[seat] = true
	r.must(r.env.Sweep())
	r.present[seat] = false
	r.must(r.env.Sweep())
	if at, _ := team.HiredFor(r.db, seat); at != tid {
		t.Fatal("left while its task waits on a turn")
	}
}

// A seat that never started gives its task back once the agent is free, and then is idle, its leave saying the task was handed on; one
// that began keeps it.
func TestASeatThatNeverStartedGivesItsTaskBack(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	r.handed = nil
	r.must(r.env.Sweep())
	if len(r.handed) != 1 || r.handed[0] != ui || mustOwner(t, r.db, tid) != ui {
		t.Fatalf("given back to %v", r.handed)
	}
	r.must(r.env.Sweep())
	if at, _ := team.HiredFor(r.db, seat); at != 0 {
		t.Fatal("still at work with nothing to do")
	}
	if got := r.events(ui, LeftEvent); len(got) != 1 || !strings.Contains(got[0], `"ended":"handed_off"`) {
		t.Fatalf("leave lines %v", got)
	}
	began, tid2 := r.hire(ui)
	_, err := r.db.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_begin', json_object('task_id', ?))", began, tid2)
	r.must(err)
	r.handed = nil
	r.must(r.env.Sweep())
	if begun, _ := db.Begun(r.db, tid2); !begun || len(r.handed) != 0 {
		t.Fatalf("begun %v, given back to %v", begun, r.handed)
	}
}

// Waiting is a seat at work with no session that its task has not reached yet: another is not hired meanwhile. One whose session took
// its task and ended (it waits on the founder) holds no hire back, or every later task for the agent waits for good.
func TestASeatAtWorkWithNoSessionIsWaiting(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	res, err := r.db.Exec("INSERT INTO board_requests(ts, requester, target, body, state, kind) VALUES(1, 'daemon', ?, 'a typo', 'queued', 'task')", seat)
	r.must(err)
	rid, err := res.LastInsertId()
	r.must(err)
	_, err = r.db.Exec("INSERT INTO task_requests(task_id, request_id) VALUES(?, ?)", tid, rid)
	r.must(err)
	if !r.env.Waiting(ui) {
		t.Fatal("a seat at work with no session does not read as waiting")
	}
	r.present[seat] = true
	if r.env.Waiting(ui) {
		t.Fatal("a seat with a session reads as waiting to start")
	}
	r.present[seat] = false
	_, err = r.db.Exec("UPDATE board_requests SET state = 'landed' WHERE id = ?", rid)
	r.must(err)
	if r.env.Waiting(ui) {
		t.Fatal("a seat whose session took its task and ended reads as waiting to start")
	}
	if next := r.env.Hire(ui, r.task(ui), "note"); next == "" || next == seat {
		t.Fatalf("the next task went to seat %q, want a new one", next)
	}
}

func TestFinishedSeatWithdrawsSaysAndCanBeHiredAgain(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	_, err := r.db.Exec("UPDATE tasks SET done_evidence = 'fixed', done_at = 1 WHERE id = ?", tid)
	r.must(err)
	say, err := db.AddRequest(r.db, db.NewRequest{Requester: ui, Target: seat, Body: "hello", Kind: "say"})
	r.must(err)
	if r.env.Waiting(ui) {
		t.Fatal("a say alone must not hold back a hire")
	}
	r.must(r.env.Sweep())
	request, err := db.GetRequest(r.db, say)
	r.must(err)
	if request.State != "withdrawn" {
		t.Fatalf("say is %s", request.State)
	}
	if at, _ := team.HiredFor(r.db, seat); at != 0 {
		t.Fatalf("seat still holds task %d", at)
	}
	if next, _ := r.hire(ui); next != seat {
		t.Fatalf("next hire took %s, want %s", next, seat)
	}
}

func TestStalledSeatDoesNotHoldBackAHire(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, _ := r.hire(ui)
	_, err := db.AddRequest(r.db, db.NewRequest{Requester: ui, Target: seat, Body: "work", Kind: "task"})
	r.must(err)
	_, err = r.db.Exec("INSERT INTO agent_state(agent, state, updated) VALUES(?, 'STALLED', 1)", seat)
	r.must(err)
	if r.env.Waiting(ui) {
		t.Fatal("stalled seat reads as starting")
	}
}

func TestHandedOffSeatWithdrawsSays(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	_, err := r.db.Exec("UPDATE tasks SET owner = ? WHERE id = ?", r.key("team/lander"), tid)
	r.must(err)
	say, err := db.AddRequest(r.db, db.NewRequest{Requester: ui, Target: seat, Body: "hello", Kind: "say"})
	r.must(err)
	r.must(r.env.Sweep())
	request, err := db.GetRequest(r.db, say)
	r.must(err)
	if request.State != "withdrawn" {
		t.Fatalf("say is %s", request.State)
	}
	if at, _ := team.HiredFor(r.db, seat); at != 0 {
		t.Fatalf("seat still holds task %d", at)
	}
}

// A task that comes back to an idle seat, reopened, goes to the agent it is of.
func TestATaskReopenedOnAnIdleSeatGoesToItsAgent(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	r.over(seat, tid)
	_, err := r.db.Exec("UPDATE tasks SET done_evidence = NULL, done_at = NULL WHERE id = ?", tid)
	r.must(err)
	r.handed = nil
	r.must(r.env.Sweep())
	if len(r.handed) != 1 || r.handed[0] != ui || mustOwner(t, r.db, tid) != ui {
		t.Fatalf("given to %v", r.handed)
	}
	if at, _ := team.HiredFor(r.db, seat); at != 0 {
		t.Fatal("an idle seat went to work without a hire")
	}
}

// An agent's tasks go to a seat while a seat of it at work holds an open task, not once that task is over; a seat
// places nothing; Room says whether one more seat could start.
func TestPlacementReadsTheSeatsAtWorkAndTheRoom(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	if p := r.env.Placement(ui); !p.Auto || p.Seated || !p.Room {
		t.Fatalf("no seat: %+v", p)
	}
	seat, tid := r.hire(ui)
	if p := r.env.Placement(ui); !p.Seated {
		t.Fatalf("a seat at work: %+v", p)
	}
	if p := r.env.Placement(seat); p.Auto || p.Seated {
		t.Fatalf("for the seat itself: %+v", p)
	}
	r.room = "the machine is loaded"
	if p := r.env.Placement(ui); !p.Seated || p.Room || p.NoRoom != r.room {
		t.Fatalf("no room: %+v", p)
	}
	r.room = ""
	_, err := r.db.Exec("UPDATE tasks SET done_evidence = 'fixed', done_at = 1 WHERE id = ?", tid)
	r.must(err)
	if p := r.env.Placement(ui); p.Seated {
		t.Fatalf("the seat's task is over: %+v", p)
	}
}

// When a seat leaves, what it did reaches its agent as a notice, waking nothing: the done's evidence, or the handoff's note.
func TestASeatsResultReachesItsAgentAsANotice(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	r.present[seat] = true
	r.over(seat, tid)
	seat2, tid2 := r.hire(ui)
	_, err := db.AddEvent(r.db, seat2, "task_handoff", db.KV{K: "task_id", V: tid2}, db.KV{K: "to", V: r.key("team/lander")}, db.KV{K: "note", V: "needs a review"})
	r.must(err)
	_, err = r.db.Exec("UPDATE tasks SET owner = ? WHERE id = ?", r.key("team/lander"), tid2)
	r.must(err)
	r.idle[seat2] = true
	r.must(r.env.Sweep())
	r.must(r.env.Sweep())
	got, err := db.PendingNotices(r.db, ui)
	r.must(err)
	if len(got) != 2 || !strings.Contains(got[0].Body, "finished it: fixed") || !strings.Contains(got[1].Body, "handed it to") ||
		!strings.Contains(got[1].Body, "needs a review") {
		var bodies []string
		for _, n := range got {
			bodies = append(bodies, n.Body)
		}
		t.Fatalf("ui's notices: %q", bodies)
	}
}

// A task given to a seat goes to its agent, idle or at work on another task; the seat at work on that task keeps it.
func TestATaskForASeatGoesToItsAgentUnlessItIsAtWorkOnIt(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	seat, tid := r.hire(ui)
	for _, c := range []struct {
		key  string
		task int64
		want string
	}{{seat, tid, seat}, {seat, tid + 1, ui}, {ui, tid, ui}} {
		if to, err := paths.TakesTask(r.db, c.key, c.task); err != nil || to != c.want {
			t.Fatalf("T%d to %s goes to %s (%v), want %s", c.task, c.key, to, err, c.want)
		}
	}
	r.must(team.SetHiredFor(r.db, seat, 0))
	if to, _ := paths.TakesTask(r.db, seat, tid); to != ui {
		t.Fatalf("T%d to the idle seat goes to %s", tid, to)
	}
}

// A person's seat is no temp: it hires none, no hire takes it, the sweep leaves its idle session be and lists it nowhere among the
// agent's temps; once its person is removed its session stops at once, mid-turn too.
func TestAPersonsSeatIsNoTempAndStopsOnceItsPersonIsRemoved(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	_, err := r.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0), (3, 'Lee', 'member', 0)")
	r.must(err)
	kims, err := team.SeatFor(r.db, ui, "p2", 1)
	r.must(err)
	lees, err := team.SeatFor(r.db, ui, "p3", 1)
	r.must(err)
	var stopped []string
	r.env.Stop = func(a string) (bool, string) { stopped = append(stopped, a); return true, "" }
	if seat := r.env.Hire(kims, r.task(kims), "note"); seat != "" {
		t.Fatalf("Kim's seat hired %s", seat)
	}
	if p := r.env.Placement(kims); p.Auto {
		t.Fatal("Kim's seat would hire temps")
	}
	if seat, _ := r.hire(ui); seat == kims || seat == lees {
		t.Fatalf("a hire for the agent took a person's seat %s", seat)
	}
	temps, err := team.Temps(r.db)
	r.must(err)
	if temps[kims] != "" || temps[lees] != "" {
		t.Fatalf("the agent's temps list a person's seat: %v", temps)
	}
	for _, s := range []string{kims, lees} {
		r.present[s], r.idle[s] = true, true
	}
	r.must(r.env.Sweep())
	if len(r.closed) != 0 || len(stopped) != 0 {
		t.Fatalf("the sweep closed %v and stopped %v", r.closed, stopped)
	}
	r.idle[kims] = false // mid-turn
	_, err = r.db.Exec("UPDATE people SET removed_at = 5 WHERE id = 2")
	r.must(err)
	r.must(r.env.Sweep())
	if len(stopped) != 1 || stopped[0] != kims || len(r.closed) != 0 {
		t.Fatalf("with Kim removed the sweep stopped %v and closed %v, want her seat %s stopped", stopped, r.closed, kims)
	}
}

// A model set on a helper is its own for its task; reused for its next task it starts on its agent's again, its last task's account
// forgotten.
func TestAReusedHelperStartsOnItsAgentsModel(t *testing.T) {
	r := newRig(t)
	ui := r.key("team/ui")
	roster := team.NewRoster(r.home)
	seat, tid := r.hire(ui)
	if err := roster.SetKeys(seat, []yamlcompat.Pair{{Key: "model", Val: "sonnet"}}); err != nil {
		t.Fatal(err)
	}
	if _, m, _ := team.Parts(must(roster.Read(seat))); m != "sonnet" {
		t.Fatalf("the helper runs %s: want its own sonnet", m)
	}
	if err := db.SetAccount(r.db, seat, "work", "recorded"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(r.db, team.SettingsApplied+seat, "sonnet's flags"); err != nil {
		t.Fatal(err)
	}
	r.over(seat, tid)
	if again, _ := r.hire(ui); again != seat {
		t.Fatalf("took %s, not the idle seat", again)
	}
	if applied, _, _ := db.Meta(r.db, team.SettingsApplied+seat); applied != "" {
		t.Fatalf("reused, the helper still reads as restarted for %s: the same model set again would not be applied", applied)
	}
	if _, m, _ := team.Parts(must(roster.Read(seat))); m != "opus" {
		t.Fatalf("reused, the helper runs %s: want its agent's opus", m)
	}
	if acct := must(team.CurrentAccount(r.db, seat)); acct != "" {
		t.Fatalf("reused off its own model, the helper is still on %q: its next start would read as a move between tools", acct)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
