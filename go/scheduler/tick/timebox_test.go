package tick

import (
	"database/sql"
	"fmt"
	"github.com/handline/handline/go/kit/actor"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// tbPorts scripts the timebox's foreign calls and keeps the notices it sent.
type tbPorts struct {
	TimeboxPorts
	cpu         map[string]float64 // each job's CPU time by its name; absent is not read
	doing       map[int64]bool
	ownerWait   map[string]bool
	stoppedTask bool
	sendOK      bool
	closed      map[string]bool // agents with no open session
	sent        []string        // "who: text", typed at once
	batched     []string        // "who: text", for the digest
	toldAbout   []string        // "to reason T<n>/agent: text", through TellAbout
	bgStale     bool
	bgOwes      bool
	silent      int64
	haveSilent  bool
	since       int64
	haveSince   bool
	jobs        []BgJob
	stopped     []string // "cause T<n> agent: why", a chase given up
	contact     string   // the workspace contact NoticeTarget falls back to; "" for none
}

func (p *tbPorts) NoticeTarget(_ db.Q, to, agent string) string {
	if to != "" && to != agent && !actor.IsPerson(to) {
		return to
	}
	if p.contact != agent {
		return p.contact
	}
	return ""
}

func (p *tbPorts) TaskDoing(_ db.Q, t *db.Task) bool    { return p.doing[t.ID] }
func (p *tbPorts) OwnerWaits(_ db.Q, agent string) bool { return p.ownerWait[agent] }
func (p *tbPorts) StoppedOnTask(db.Q, string, int64, int64) (bool, error) {
	return p.stoppedTask, nil
}
func (p *tbPorts) BgStale(db.Q, string, int64) bool            { return p.bgStale }
func (p *tbPorts) BgOwesNothing(db.Q, string) bool             { return p.bgOwes }
func (p *tbPorts) BgSilentS(db.Q, string, int64) (int64, bool) { return p.silent, p.haveSilent }
func (p *tbPorts) BgSince(db.Q, string) (int64, bool)          { return p.since, p.haveSince }
func (p *tbPorts) BgJobs(db.Q, string, int, int64) []BgJob     { return p.jobs }
func (p *tbPorts) JobsCPU(_ db.Q, _ string, jobs []BgJob) []BgJob {
	for i, j := range jobs {
		jobs[i].CPU, jobs[i].CPUKnown = p.cpu[j.Name]
	}
	return jobs
}
func (p *tbPorts) TellAbout(_ db.Q, to, agent string, tid int64, text string, permit db.Permit, _ int64) error {
	reason := permit.Cause()
	about := agent
	if tid != 0 {
		about = fmt.Sprintf("T%d", tid)
	}
	p.toldAbout = append(p.toldAbout, to+" "+reason+" "+about+": "+text)
	return nil
}
func (p *tbPorts) Try(q db.Q, c db.Chase, why string, now int64) (db.Permit, bool, error) {
	said, permit, err := db.CountTry(q, c, why, now)
	if said == db.TryStop {
		p.stopped = append(p.stopped, fmt.Sprintf("%s T%d %s: %s", c.Cause, c.Task, c.Agent, why))
	}
	return permit, said == db.TryNow, err
}
func (p *tbPorts) Listens(_ db.Q, agent string) bool { return !p.closed[agent] }
func (p *tbPorts) SendBatch(_ db.Q, who, text string, _ db.Permit) error {
	p.batched = append(p.batched, who+": "+text)
	return nil
}
func (p *tbPorts) SendNotice(_ db.Q, who, text string, _ db.Permit) bool {
	p.sent = append(p.sent, who+": "+text)
	return p.sendOK
}

func timebox(t *testing.T) (*Tick, *world, *Timebox, *tbPorts) {
	tk, w := newWorld(t)
	p := &tbPorts{doing: map[int64]bool{}, sendOK: true}
	return tk, w, &Timebox{Ports: p}, p
}

func newTask(t *testing.T, tk *Tick, owner, opener string, timeoutS int64) int64 {
	t.Helper()
	tid, err := db.NewTask(tk.Q, "the work  on the thing", owner, opener, 0, db.DefaultPriority, "report", timeoutS, "")
	if err != nil {
		t.Fatal(err)
	}
	must(tk.Q.Exec("UPDATE tasks SET created_at = 100 WHERE id = ?", tid)) // the tests' clock starts near 0
	return tid
}

func TestATaskThatIsDoingTellsOnlyItsHolderPastTheDeadline(t *testing.T) {
	tk, w, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	task, _ := db.GetTask(tk.Q, tid)
	if !task.TimeoutAt.Valid || task.TimeoutAt.Int64 != 1100 || len(p.batched) != 0 {
		t.Fatalf("the clock starts where it becomes doing: %+v %v", task, p.batched)
	}
	b.SweepTaskTimeouts(tk, 1099)
	if len(p.batched) != 0 {
		t.Fatalf("told before the deadline: %v", p.batched)
	}
	b.SweepTaskTimeouts(tk, 1200)
	if len(p.batched) != 1 || !strings.HasPrefix(p.batched[0], "a: T") || !strings.Contains(p.batched[0], "the work on the thing") ||
		!strings.Contains(p.batched[0], "held by a") || !strings.Contains(p.batched[0], "mark what blocks it") || strings.Contains(p.batched[0], "--timeout") {
		t.Fatalf("%v", p.batched)
	}
	if !strings.Contains(p.batched[0], `hl task release T1 "<reason>"`) {
		t.Fatalf("any doing task can be released, with a reason: %v", p.batched)
	}
	if len(p.sent) != 0 {
		t.Fatalf("the notices wait in the digest: %v", p.sent)
	}
	task, _ = db.GetTask(tk.Q, tid)
	if task.TimeoutAt.Int64 != 1100 {
		t.Fatalf("an overrun clock runs on from its end: %+v", task)
	}
	b.SweepTaskTimeouts(tk, 1299)
	if len(p.batched) != 1 {
		t.Fatalf("told again before a further length: %v", p.batched)
	}
	b.SweepTaskTimeouts(tk, 1300)
	if len(p.batched) != 2 {
		t.Fatalf("not told again a length after the last notice: %v", p.batched)
	}
	if n := countEvents(t, tk, "a", "task_timeout_exceeded"); n != 2 || !w.logged("past its") {
		t.Fatalf("the event is on the holder: events %d, log %v", n, w.logs)
	}
	if n := countEvents(t, tk, "boss", "task_timeout_exceeded"); n != 0 {
		t.Fatalf("an opener that does not hold the task has %d timeout events", n)
	}
	var told string
	if err := tk.Q.QueryRow("SELECT json_extract(payload, '$.notified') FROM events WHERE kind = 'task_timeout_exceeded' LIMIT 1").Scan(&told); err != nil || told != `["a"]` {
		t.Fatalf("told %q %v", told, err)
	}
	if len(p.toldAbout) != 0 {
		t.Fatalf("the opener was told: %v", p.toldAbout)
	}
	own := newTask(t, tk, "a", "a", 100)
	p.doing[own], p.contact = true, "lead"
	b.SweepTaskTimeouts(tk, 2000)
	b.SweepTaskTimeouts(tk, 2100)
	if len(p.toldAbout) != 0 {
		t.Fatalf("the contact was told: %v", p.toldAbout)
	}
}

func TestEveryOwnersTaskIsClocked(t *testing.T) {
	tk, _, b, p := timebox(t)
	mine := newTask(t, tk, "a", "boss", 100)
	terminal := newTask(t, tk, "term", "boss", 100)
	p.doing[mine], p.doing[terminal] = true, true
	b.SweepTaskTimeouts(tk, 1000)
	b.SweepTaskTimeouts(tk, 1200)
	if task, _ := db.GetTask(tk.Q, terminal); !task.TimeoutAt.Valid || task.TimeoutAt.Int64 != 1100 || countEvents(t, tk, "term", "task_timeout_exceeded") != 1 {
		t.Fatalf("a terminal agent's task is clocked too: %+v", task)
	}
}

func TestStoppedTaskTimeoutKeepsEventWithoutNotice(t *testing.T) {
	tk, _, box, ports := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	ports.doing[tid], ports.stoppedTask = true, true
	box.SweepTaskTimeouts(tk, 1000)
	box.SweepTaskTimeouts(tk, 1100)
	if len(ports.batched) != 0 || len(ports.toldAbout) != 0 || countEvents(t, tk, "a", "task_timeout_exceeded") != 1 {
		t.Fatalf("stopped timeout: batched %v, about %v", ports.batched, ports.toldAbout)
	}
}

func countEvents(t *testing.T, tk *Tick, agent, kind string) int {
	t.Helper()
	var n int
	if err := tk.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND kind = ?", agent, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestATaskThatStopsBeingDoneHasItsClockPausedAndItsOverrunNoticeWaitsForTheDigest(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	p.doing[tid] = false
	b.SweepTaskTimeouts(tk, 1010)
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Valid {
		t.Fatalf("a task that is not doing keeps a deadline: %+v", task)
	}
	// Past the deadline with the holder's session busy: the notice waits in its digest, so nothing is retried.
	p.doing[tid], p.sendOK = true, false
	b.SweepTaskTimeouts(tk, 2000)
	b.SweepTaskTimeouts(tk, 2200)
	b.SweepTaskTimeouts(tk, 2200+NoticeRetryS+1)
	if len(p.batched) != 1 || len(p.sent) != 0 || countEvents(t, tk, "a", "task_timeout_exceeded") != 1 {
		t.Fatalf("%v %v", p.batched, p.sent)
	}
}

func TestAWaitingTaskStopsItsClockAndGoesOnFromWhatItHadLeftWhenTheWaitEnds(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	blocker := newTask(t, tk, "c", "boss", 0)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	if err := db.AddBlock(tk.Q, tid, blocker); err != nil {
		t.Fatal(err)
	}
	b.SweepTaskTimeouts(tk, 1040)
	b.SweepTaskTimeouts(tk, 1500) // past the first deadline, 1100
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Valid || len(p.batched) != 0 {
		t.Fatalf("a blocked task's clock ran: %+v %v", task, p.batched)
	}
	if _, err := db.RemoveBlock(tk.Q, tid, blocker); err != nil {
		t.Fatal(err)
	}
	b.SweepTaskTimeouts(tk, 1500)
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Int64 != 1560 {
		t.Fatalf("the clock did not go on from the 60s it had left: %+v", task)
	}
	b.SweepTaskTimeouts(tk, 1559)
	b.SweepTaskTimeouts(tk, 1560)
	if len(p.batched) != 1 || !strings.HasPrefix(p.batched[0], "a: T") {
		t.Fatalf("the holder is told when what was left has run: %v", p.batched)
	}

	// over, then an open child of its own: the clock stands still, over by as much, while the child is open
	child, err := db.NewTask(tk.Q, "part", "c", "a", tid, db.DefaultPriority, "report", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	b.SweepTaskTimeouts(tk, 1570)
	b.SweepTaskTimeouts(tk, 9000)
	if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'x' WHERE id = ?", child); err != nil {
		t.Fatal(err)
	}
	b.SweepTaskTimeouts(tk, 9000)
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Int64 != 8990 || len(p.batched) != 1 {
		t.Fatalf("a task waiting on its child goes on over by the 10s it was: %+v %v", task, p.batched)
	}
}

func TestAWaitAcrossADaemonRestartNeitherLosesNorRepeatsAReminder(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	blocker := newTask(t, tk, "c", "boss", 0)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	if err := db.AddBlock(tk.Q, tid, blocker); err != nil {
		t.Fatal(err)
	}
	b.SweepTaskTimeouts(tk, 1050)
	// a new daemon: nothing carried but the db
	b2 := &Timebox{Ports: p}
	b2.SweepTaskTimeouts(tk, 5000)
	if len(p.batched) != 0 {
		t.Fatalf("reminded while waiting: %v", p.batched)
	}
	if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'x' WHERE id = ?", blocker); err != nil {
		t.Fatal(err)
	}
	b2.SweepTaskTimeouts(tk, 5000)
	b3 := &Timebox{Ports: p}
	b3.SweepTaskTimeouts(tk, 5049)
	if len(p.batched) != 0 {
		t.Fatalf("told before the 50s it had left ran: %v", p.batched)
	}
	b3.SweepTaskTimeouts(tk, 5050)
	b3.SweepTaskTimeouts(tk, 5050+NoticeRetryS)
	if len(p.batched) != 1 {
		t.Fatalf("told once, when what it had left ran: %v", p.batched)
	}
}

func TestATaskOffDoingResumesWithWhatItHadLeft(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	p.doing[tid] = false
	b.SweepTaskTimeouts(tk, 1040)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 2000)
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Int64 != 2060 {
		t.Fatalf("the clock goes on from what it had left: %+v", task)
	}
}

func TestATaskOpenedByTheFounderTellsOnlyItsHolderAndLogsAnEvent(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", actor.OwnerKey, 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	b.SweepTaskTimeouts(tk, 1200)
	if len(p.batched) != 1 || countEvents(t, tk, "a", "task_timeout_exceeded") != 1 || countEvents(t, tk, actor.OwnerKey, "task_timeout_exceeded") != 0 {
		t.Fatalf("only the holder is told, and the event is on it: %v", p.batched)
	}
}

// Work an agent that owes nothing forgot is told once its idle window is over: to the agent, with what runs and when it ends.
func TestForgottenBackgroundWorkIsToldOnceItsIdleWindowIsOver(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	p.bgOwes, p.haveSilent, p.silent = true, true, 599
	p.since, p.haveSince, p.jobs = 100, true, []BgJob{{Name: "npm run dev", Started: 100}}
	b.SweepBackground(tk, 1000)
	if len(p.sent) != 0 {
		t.Fatalf("%v", p.sent)
	}
	p.silent = 700
	if !toldOnce(b, tk, p, 1100, 1, "a: You have shown nothing", "1. npm run dev: 16m") || !strings.Contains(p.sent[0], "in 5m") || countEvents(t, tk, "a", "background_prompted") != 1 {
		t.Fatalf("told once, with the work and its end: %v", p.sent)
	}
	if told, _ := db.Cursor(tk.Q, db.BgToldKey("a")); told != 1100 {
		t.Fatalf("the one mark: %d", told)
	}
	// Its reply to the notice does not start a second one: the mark lasts the stretch, and the work ends a grace after the reply.
	p.silent = 50
	b.SweepBackground(tk, 1300)
	p.silent = 700
	b.SweepBackground(tk, 1400+NoticeRetryS)
	if told, _ := db.Cursor(tk.Q, db.BgToldKey("a")); told != 1100 || len(p.sent) != 1 {
		t.Fatalf("one notice a stretch: %d %v", told, p.sent)
	}
	// Owed work is not forgotten work until it is stale.
	tk, w, b, p = timebox(t)
	w.bgWork, p.bgOwes, p.haveSilent, p.silent = true, false, true, 9999
	b.SweepBackground(tk, 1000)
	if len(p.sent) != 0 {
		t.Fatalf("%v", p.sent)
	}
}

// Stale work an agent owes something with is told once, to its supervisor, never the founder; the mark clears when the work is no
// longer stale, so a later stretch is told again.
func TestStaleBackgroundWorkIsToldOnceToItsSupervisor(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	p.bgStale, p.haveSilent, p.silent, p.since, p.haveSince, p.contact = true, true, 700, 100, true, "lead"
	if !toldOnce(b, tk, p, 1000, 1, "lead: a has had background work", "In 5m its session may be closed") ||
		countEvents(t, tk, "a", "stale_background") != 1 {
		t.Fatalf("its contact is told once: %v", p.sent)
	}
	p.bgStale = false
	b.SweepBackground(tk, 1200)
	p.bgStale = true
	if b.SweepBackground(tk, 1300+NoticeRetryS); len(p.sent) != 2 {
		t.Fatalf("a later stretch is told again: %v", p.sent)
	}
	// With no one to tell, the event is kept once and no mark is set, so the work is never stopped unwarned.
	tk, w, b, p = timebox(t)
	w.bgWork, p.bgStale, p.haveSilent, p.silent = true, true, true, 700
	if b.SweepBackground(tk, 1000); len(p.toldAbout) != 1 || len(p.sent) != 0 {
		t.Fatalf("%v %v", p.toldAbout, p.sent)
	}
	if b.SweepBackground(tk, 1100); len(p.toldAbout) != 1 {
		t.Fatalf("kept once: %v", p.toldAbout)
	}
	if told, _ := db.Cursor(tk.Q, "stale_bg_told:a"); told != 0 {
		t.Fatalf("no mark untold: %d", told)
	}
}

// Each notice is its own side's: an agent whose supervisor was told and that then owes nothing is told itself before its work ends, and
// one told itself that then owes something waits for its supervisor to be told.
func TestABackgroundMarkClearsWhenTheAgentChangesSides(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	p.bgStale, p.haveSilent, p.silent, p.contact = true, true, 700, "lead"
	b.SweepBackground(tk, 1000)
	p.bgOwes = true
	if b.SweepBackground(tk, 1000+NoticeRetryS); len(p.sent) != 2 || !strings.HasPrefix(p.sent[1], "a: You have shown nothing") {
		t.Fatalf("told itself once it owes nothing: %v", p.sent)
	}
	if stale, _ := db.Cursor(tk.Q, "stale_bg_told:a"); stale != 0 {
		t.Fatalf("the supervisor's mark stayed: %d", stale)
	}
	p.bgOwes = false
	b.SweepBackground(tk, 1000+2*NoticeRetryS)
	if told, _ := db.Cursor(tk.Q, db.BgToldKey("a")); told != 0 || len(p.sent) != 3 || !strings.HasPrefix(p.sent[2], "lead: ") {
		t.Fatalf("the agent's own mark stayed, or its supervisor was not told: %d %v", told, p.sent)
	}
}

// toldOnce sweeps at at and once more after it, and is whether n notices went in all, the first starting with prefix and holding want.
func toldOnce(b *Timebox, tk *Tick, p *tbPorts, at int64, n int, prefix, want string) bool {
	b.SweepBackground(tk, at)
	b.SweepBackground(tk, at+100)
	return len(p.sent) == n && strings.HasPrefix(p.sent[0], prefix) && strings.Contains(p.sent[0], want)
}

// The one notice lists each job with how long it has run and its CPU time.
func TestTheBackgroundNoticeSaysEachJobsRunAndCPUTime(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	line := `W=/x; xcodebuild test -project $W/a.xcodeproj > $L 2>&1`
	p.bgOwes, p.haveSilent, p.silent, p.since, p.haveSince = true, true, 700, 100, true
	p.jobs = []BgJob{{Name: "shell: " + line, Words: "xcodebuild test", Started: 100}, {Name: "shell: vite dev", Started: 200}}
	p.cpu = map[string]float64{"shell: " + line: 4.2}
	b.SweepBackground(tk, 100+45*60)
	if len(p.sent) != 1 || !strings.Contains(p.sent[0], "1. xcodebuild test: 45m, 4s of CPU; 2. shell: vite dev: 43m.") {
		t.Fatalf("%v", p.sent)
	}
}

func TestOneNoticesFailureStopsTheRestAsAnExceptionDid(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	setState(t, tk, "a", states.Idle, 0)
	// BgStale panics through the guard: Sweep returns that as its error and the later notice does not run.
	b.Ports = &panicking{p}
	if err := b.Sweep(tk, 1000); err == nil {
		t.Fatal("a failed notice was swallowed")
	}
}

type panicking struct{ *tbPorts }

func (p *panicking) BgStale(db.Q, string, int64) bool { panic("boom") }

func TestATaskGivenNoTimeoutRunsFourHoursBeforeItsOpenerIsTold(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 0)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Int64 != 1000+4*3600 {
		t.Fatalf("the default is 4h: %+v", task)
	}
	b.SweepTaskTimeouts(tk, 1000+4*3600-60)
	if len(p.batched) != 0 {
		t.Fatalf("told at 3h59m: %v", p.batched)
	}
	b.SweepTaskTimeouts(tk, 1000+4*3600+60)
	if len(p.batched) != 1 {
		t.Fatalf("not told at 4h01m: %v", p.batched)
	}
}

func TestATaskTheFounderHoldsRemindsNoAgentAndItsClockStartsFreshWhenItLeavesThem(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, actor.OwnerKey, "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	(&Timebox{Ports: p}).SweepTaskTimeouts(tk, 9000) // a restart in between
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Valid || len(p.batched) != 0 || countEvents(t, tk, actor.OwnerKey, "task_timeout_exceeded")+countEvents(t, tk, "boss", "task_timeout_exceeded") != 0 {
		t.Fatalf("the founder's task reminded its opener: %+v %v", task, p.batched)
	}
	if _, err := tk.Q.Exec("UPDATE tasks SET owner = 'a' WHERE id = ?", tid); err != nil {
		t.Fatal(err)
	}
	b.SweepTaskTimeouts(tk, 9000)
	b.SweepTaskTimeouts(tk, 9100)
	if len(p.batched) != 1 || !strings.HasPrefix(p.batched[0], "a: T") {
		t.Fatalf("back with an agent, a full stretch then one notice: %v", p.batched)
	}
}

func TestATaskWaitingOnTheFounderThroughAChainOrACycleIsNotReminded(t *testing.T) {
	tk, _, b, p := timebox(t)
	top := newTask(t, tk, "a", "boss", 100)
	mid := newTask(t, tk, "c", "boss", 100)
	founders, err := db.NewTask(tk.Q, "decide", actor.OwnerKey, "c", mid, db.DefaultPriority, "report", 100, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddBlock(tk.Q, top, mid); err != nil {
		t.Fatal(err)
	}
	p.doing[top], p.doing[mid], p.doing[founders] = true, true, true
	b.SweepTaskTimeouts(tk, 1000)
	b.SweepTaskTimeouts(tk, 9000)
	if len(p.batched) != 0 {
		t.Fatalf("a chain ending at the founder reminded: %v", p.batched)
	}
	// blockers that wait on each other: each sweep still ends, and nothing is sent
	if err := db.AddBlock(tk.Q, mid, top); err != nil {
		t.Fatal(err)
	}
	b.SweepTaskTimeouts(tk, 20000)
	if len(p.batched) != 0 {
		t.Fatalf("a cycle reminded: %v", p.batched)
	}
}

// The stall this guards against: an agent whose session closed, by any path, while it held a doing task nothing waited on, and no delivery ever woke it.
func TestTheHolderIsToldWhatWaitsBehindItsTask(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	check(db.SetCurrentTask(tk.Q, "a", tid, true))
	b.SweepTaskTimeouts(tk, 1000)
	b.SweepTaskTimeouts(tk, 1200)
	if len(p.batched) != 1 || strings.Contains(p.batched[0], "Behind it") {
		t.Fatalf("nothing behind, no line: %v", p.batched)
	}
	onIt := newTask(t, tk, "b", "boss", 0)
	check(db.AddBlock(tk.Q, onIt, tid))
	plain := newTask(t, tk, "a", "boss", 0)
	waited := newTask(t, tk, "a", "boss", 0)
	for _, q := range []int64{plain, waited} {
		if _, err := db.SetTaskQueued(tk.Q, q, "boss"); err != nil {
			t.Fatal(err)
		}
	}
	w1, w2 := newTask(t, tk, "c", "boss", 0), newTask(t, tk, "d", "boss", 0)
	check(db.AddBlock(tk.Q, w1, waited))
	check(db.AddBlock(tk.Q, w2, waited))
	newTask(t, tk, "a", "boss", 0) // a draft is not behind it
	want := fmt.Sprintf(" Behind it: T%d waits on it; T%d (queued), which T%d and T%d wait on; T%d (queued). Do it", onIt, waited, w1, w2, plain)
	if got := behindLine(tk, "a", tid); got+" Do it" != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
	extra := newTask(t, tk, "a", "boss", 0)
	if _, err := db.SetTaskQueued(tk.Q, extra, "boss"); err != nil {
		t.Fatal(err)
	}
	if got := behindLine(tk, "a", tid); !strings.HasSuffix(got, fmt.Sprintf("T%d (queued); +1 more.", plain)) {
		t.Fatalf("three named: %q", got)
	}
	check(db.AddBlock(tk.Q, extra, tid))
	if got := behindLine(tk, "a", tid); strings.Count(got, fmt.Sprintf("T%d ", extra)) != 1 || strings.Contains(got, "more") {
		t.Fatalf("a queued task that waits on it is named once: %q", got)
	}
	tk.Q.Exec("DELETE FROM task_blocks WHERE task_id = ?", extra)
	b.SweepTaskTimeouts(tk, 1400)
	if len(p.batched) != 2 || !strings.Contains(p.batched[1], "timeout. Behind it: T") {
		t.Fatalf("%v", p.batched)
	}
}

func TestManyWaitersAreNamedThreeThenCounted(t *testing.T) {
	tk, _, _, _ := timebox(t)
	tid := newTask(t, tk, "a", "boss", 0)
	var ids []int64
	for range 5 {
		w := newTask(t, tk, "b", "boss", 0)
		check(db.AddBlock(tk.Q, w, tid))
		ids = append(ids, w)
	}
	want := fmt.Sprintf(" Behind it: T%d, T%d, T%d and 2 more wait on it.", ids[0], ids[1], ids[2])
	if got := behindLine(tk, "a", tid); got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// A task the founder's turn is on top of is the founder's to act on: its time box tells no agent and stands still until the turn ends.
func TestATaskUnderTheFoundersTurnRemindsNoAgent(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	check(db.PushTurn(tk.Q, tid, db.Turn{Agent: actor.OwnerKey, By: "a", Since: 1010}))
	b.SweepTaskTimeouts(tk, 1010)
	b.SweepTaskTimeouts(tk, 1200)
	if len(p.batched) != 0 {
		t.Fatalf("%v", p.batched)
	}
	var at, left sql.NullInt64
	check(tk.Q.QueryRow("SELECT timeout_at, timeout_left FROM tasks WHERE id = ?", tid).Scan(&at, &left))
	if at.Valid || left.Int64 != 90 {
		t.Fatalf("its clock keeps the 90s it had left for when the turn ends: %v %v", at, left)
	}
}

// toldHolder checks that the digest got one notice, for holder and about it.
func toldHolder(t *testing.T, p *tbPorts, holder string) {
	t.Helper()
	if len(p.batched) != 1 || !strings.HasPrefix(p.batched[0], holder+": ") || !strings.Contains(p.batched[0], "held by "+holder) {
		t.Fatalf("%v", p.batched)
	}
}

// A task owned by o with a on top is a's to act on: past its time box a is told, not o.
func TestATaskUnderAnAgentsTurnTellsThatAgent(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "o", "boss", 100)
	check(db.PushTurn(tk.Q, tid, db.Turn{Agent: "a", By: "o", Since: 900}))
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	b.SweepTaskTimeouts(tk, 1200)
	toldHolder(t, p, "a")
}

// An agent closed while it holds a doing task it acts on by a turn over another owner is asked to act on it.
func TestAnAgentAtItsLimitStopsItsTasksClock(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	setState(t, tk, "a", states.Parked, 9_000)
	b.SweepTaskTimeouts(tk, 1030)
	b.SweepTaskTimeouts(tk, 5000)
	setState(t, tk, "a", states.Running, 0)
	b.SweepTaskTimeouts(tk, 5000)
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Int64 != 5070 || len(p.batched) != 0 {
		t.Fatalf("the limit ran the clock: %+v %v", task, p.batched)
	}
}

// A clock over its length that stops keeps how far over it was, and a new length (an edit of the timeout) is a new box, with no notice yet.
func TestAnOverClockKeepsItsOverrunAcrossAWaitAndANewLengthStartsANewBox(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	b.SweepTaskTimeouts(tk, 1120)
	p.doing[tid] = false
	b.SweepTaskTimeouts(tk, 1130)
	var left sql.NullInt64
	check(tk.Q.QueryRow("SELECT timeout_left FROM tasks WHERE id = ?", tid).Scan(&left))
	if left.Int64 != -30 || len(p.batched) != 1 {
		t.Fatalf("paused over by 30s: %v %v", left, p.batched)
	}
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 2000)
	if task, _ := db.GetTask(tk.Q, tid); task.TimeoutAt.Int64 != 1970 || must(db.Overdue(tk.Q, task, 2000)) != true {
		t.Fatalf("resumed over by 30s, told: %+v", task)
	}
	secs := int64(600)
	check(db.EditTask(tk.Q, tid, "a", db.TaskEdit{TimeoutS: &secs, IsDoing: true}))
	must(db.AddEvent(tk.Q, "a", "edit_task", db.KV{K: "task_id", V: tid}, db.KV{K: "timeout", V: map[string]any{"old": "100s", "new": "10m"}}))
	task, _ := db.GetTask(tk.Q, tid)
	if n, err := db.TimeoutNotices(tk.Q, tid); err != nil || n.N != 0 || must(db.Overdue(tk.Q, task, 2000)) {
		t.Fatalf("a new length keeps the old box's notices: %d %v", n, err)
	}
}

// An open ask of the founder holds the clock still, as the founder's turn does.
func TestAnOpenAskOfTheFounderStopsTheClock(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	b.SweepTaskTimeouts(tk, 1000)
	must(tk.Q.Exec("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(900, 1020, 'a', 'p1', 'which?', 'queued', 'ask')"))
	must(tk.Q.Exec("INSERT INTO task_requests(task_id, request_id) VALUES(?, 900)", tid))
	b.SweepTaskTimeouts(tk, 1020)
	b.SweepTaskTimeouts(tk, 5000)
	var left sql.NullInt64
	check(tk.Q.QueryRow("SELECT timeout_left FROM tasks WHERE id = ?", tid).Scan(&left))
	if left.Int64 != 80 || len(p.batched) != 0 {
		t.Fatalf("the ask ran the clock: %v %v", left, p.batched)
	}
}

func TestAnOverrunIsToldThreeTimesThenGivenUp(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	var at []int64
	sweep := func(from, to int64) {
		for now := from; now <= to; now += 50 {
			before := len(p.batched)
			b.SweepTaskTimeouts(tk, now)
			if len(p.batched) > before {
				at = append(at, now)
			}
		}
	}
	sweep(1000, 3000)
	if fmt.Sprint(at) != "[1100 1200 1400]" || len(p.stopped) != 0 {
		t.Fatalf("told at %v, stopped %v", at, p.stopped)
	}
	if _, err := db.AddComment(tk.Q, tid, "a", "still at it"); err != nil {
		t.Fatal(err)
	}
	at = nil
	b = &Timebox{Ports: p} // a restart keeps the count
	sweep(3050, 5000)
	if len(at) != 3 || len(p.stopped) != 0 {
		t.Fatalf("after a comment: told at %v, stopped %v", at, p.stopped)
	}
}

func TestANoticeThatCannotBeTypedIsTriedThreeTimes(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.sendOK, p.bgOwes, p.haveSilent, p.silent, p.haveSince, p.since = false, true, true, 1000, true, 10
	check(db.SetCursor(tk.Q, "bgwork:a", 1))
	p.closed = map[string]bool{"a": true}
	for now := int64(1000); now < 5000; now += NoticeRetryS {
		b.tellIdle(tk, "a", 1000, now)
	}
	if len(p.sent) != 0 || len(p.stopped) != 0 {
		t.Fatalf("a closed session is waited for: %v %v", p.sent, p.stopped)
	}
	p.closed = nil
	for now := int64(5000); now < 100000; now += NoticeRetryS {
		b.tellIdle(tk, "a", 1000, now)
	}
	if len(p.sent) != 3 || len(p.stopped) != 1 {
		t.Fatalf("sent %d, stopped %v", len(p.sent), p.stopped)
	}
}
