package tick

import (
	"database/sql"
	"fmt"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/taskboard/msgtest"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// tbPorts scripts the timebox's foreign calls and keeps the notices it sent.
type tbPorts struct {
	TimeboxPorts
	cpu        map[string]float64 // each job's CPU time by its name; absent is not read
	doing      map[int64]bool
	sendOK     bool
	sent       []string // "who: text", typed at once
	batched    []string // "who: text", for the digest
	toldAbout  []string // "to reason T<n>/agent: text", through TellAbout
	said       []string // "who: text", a say that wakes a closed session
	handed     []string // "T<n> to who: note"
	handErr    error    // what HandOffHeld answers
	handTries  int
	bgStale    bool
	bgOwes     bool
	never      bool
	silent     int64
	haveSilent bool
	since      int64
	haveSince  bool
	prompted   int64
	noticeS    int64
	graceS     int64
	checkS     int64
	jobs       []BgJob
	forgotten  *Forgotten
	alarmOn    bool   // blocker_alarm, with 100 s for the holder and 400 s for the founder
	contact    string // the workspace contact NoticeTarget falls back to; "" for none
}

func (p *tbPorts) NoticeTarget(_ db.Q, to, agent string) string {
	if to != agent && !actor.IsPerson(to) {
		return to
	}
	if p.contact != agent {
		return p.contact
	}
	return ""
}

func (p *tbPorts) HandOffHeld(_ db.Q, tid int64, to, note string) error {
	p.handTries++
	if p.handErr != nil {
		return p.handErr
	}
	p.handed = append(p.handed, fmt.Sprintf("T%d to %s: %s", tid, to, note))
	return nil
}
func (p *tbPorts) TaskDoing(_ db.Q, t *db.Task) bool           { return p.doing[t.ID] }
func (p *tbPorts) BgStale(db.Q, string, int64) bool            { return p.bgStale }
func (p *tbPorts) BgOwesNothing(db.Q, string) bool             { return p.bgOwes }
func (p *tbPorts) NeverCloses(string) bool                     { return p.never }
func (p *tbPorts) BgSilentS(db.Q, string, int64) (int64, bool) { return p.silent, p.haveSilent }
func (p *tbPorts) BgSince(db.Q, string) (int64, bool)          { return p.since, p.haveSince }
func (p *tbPorts) BgPromptedAt(db.Q, string) int64             { return p.prompted }
func (p *tbPorts) StaleBgVetoS() int64                         { return 600 }
func (p *tbPorts) BgNoticeS(string) int64                      { return p.noticeS }
func (p *tbPorts) BgGraceS(string) int64                       { return p.graceS }
func (p *tbPorts) BgCheckS(string) int64                       { return p.checkS }
func (p *tbPorts) BgJobs(db.Q, string, int, int64) []BgJob     { return p.jobs }
func (p *tbPorts) JobsCPU(_ db.Q, _ string, jobs []BgJob) []BgJob {
	for i, j := range jobs {
		jobs[i].CPU, jobs[i].CPUKnown = p.cpu[j.Name]
	}
	return jobs
}
func (p *tbPorts) NudgeScheduleLen() int              { return 3 }
func (p *tbPorts) BlockerAlarm() (bool, int64, int64) { return p.alarmOn, 100, 400 }
func (p *tbPorts) ForgottenResolve(db.Q, string, *db.AgentState, int64) *Forgotten {
	return p.forgotten
}
func (p *tbPorts) TellAbout(_ db.Q, to, agent string, tid int64, text, reason string, _ int64) error {
	about := agent
	if tid != 0 {
		about = fmt.Sprintf("T%d", tid)
	}
	p.toldAbout = append(p.toldAbout, to+" "+reason+" "+about+": "+text)
	return nil
}
func (p *tbPorts) SendBatch(_ db.Q, who, text string) error {
	p.batched = append(p.batched, who+": "+text)
	return nil
}
func (p *tbPorts) SayNow(q db.Q, who, text string) (int64, error) {
	p.said = append(p.said, who+": "+text)
	return db.AddRequest(q, db.NewRequest{Requester: db.NoticeRequester, Target: who, Body: text, Kind: "say"})
}
func (p *tbPorts) SendNotice(_ db.Q, who, text string) bool {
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
	return tid
}

func TestATaskThatIsDoingStartsItsClockThenTellsItsHolderAndItsOpenerPastTheDeadlineAndEachLengthOn(t *testing.T) {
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
	if err := tk.Q.QueryRow("SELECT json_extract(payload, '$.notified') FROM events WHERE kind = 'task_timeout_exceeded' LIMIT 1").Scan(&told); err != nil || told != `["a","boss"]` {
		t.Fatalf("told %q %v", told, err)
	}
	if len(p.toldAbout) != 2 || !strings.HasPrefix(p.toldAbout[0], fmt.Sprintf("boss task_timeout T%d: T", tid)) {
		t.Fatalf("the opener hears of each overrun, watched: %v", p.toldAbout)
	}
	own := newTask(t, tk, "a", "a", 100) // opened by its holder: its contact hears
	p.doing[own], p.contact = true, "lead"
	b.SweepTaskTimeouts(tk, 2000)
	b.SweepTaskTimeouts(tk, 2100)
	if last := p.toldAbout[len(p.toldAbout)-1]; !strings.HasPrefix(last, fmt.Sprintf("lead task_timeout T%d: ", own)) {
		t.Fatalf("a task its holder opened goes to the contact: %v", p.toldAbout)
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

func TestStaleBackgroundWorkIsToldOnceAndClearsWhenItIsNoLongerStale(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.bgStale, p.silent, p.since, p.haveSince, p.contact = true, 700, 100, true, "lead"
	b.SweepStaleBackground(tk, 1000)
	b.SweepStaleBackground(tk, 1100)
	if len(p.sent) != 1 || !strings.HasPrefix(p.sent[0], "lead: a has had background work") || countEvents(t, tk, "a", "stale_background") != 1 {
		t.Fatalf("the contact is told once, never the founder: %v", p.sent)
	}
	p.bgStale = false
	b.SweepStaleBackground(tk, 1200)
	p.bgStale = true
	b.SweepStaleBackground(tk, 1300+NoticeRetryS)
	if n := countEvents(t, tk, "a", "stale_background"); n != 2 {
		t.Fatalf("a later stretch is told again: %d", n)
	}
	// With no one to tell, the veto window never starts: no mark that lets the session close, and the event is kept once.
	tk, _, b, p = timebox(t)
	p.bgStale, p.silent, p.since, p.haveSince = true, 700, 100, true
	b.SweepStaleBackground(tk, 1000)
	b.SweepStaleBackground(tk, 1100)
	if told, _ := db.Cursor(tk.Q, db.StaleBgToldKey("a")); told != 0 || len(p.toldAbout) != 1 || !strings.HasPrefix(p.toldAbout[0], " stale_background a: ") {
		t.Fatalf("untold stale work: mark %d, %v", told, p.toldAbout)
	}
	// An agent set to never close is not told.
	tk, _, b, p = timebox(t)
	p.bgStale, p.never = true, true
	b.SweepStaleBackground(tk, 1000)
	if len(p.sent) != 0 {
		t.Fatalf("%v", p.sent)
	}
}

func TestForgottenBackgroundWorkIsToldToFinishOnceItsIdleWindowIsOver(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	p.bgOwes, p.noticeS, p.graceS, p.haveSilent, p.silent = true, 600, 300, true, 599
	b.SweepForgottenBackground(tk, 1000)
	if len(p.sent) != 0 {
		t.Fatalf("%v", p.sent)
	}
	p.silent = 700
	b.SweepForgottenBackground(tk, 1100)
	if len(p.sent) != 1 || !strings.HasPrefix(p.sent[0], "a: You have shown nothing") || countEvents(t, tk, "a", "background_prompted") != 1 {
		t.Fatalf("%v", p.sent)
	}
	// Work that is owed (a request open) is not forgotten work.
	tk, w, b, p = timebox(t)
	w.bgWork, p.bgOwes, p.haveSilent, p.silent, p.noticeS = true, false, true, 9999, 600
	b.SweepForgottenBackground(tk, 1000)
	if len(p.sent) != 0 {
		t.Fatalf("%v", p.sent)
	}
}

func TestTheBackgroundCheckAsksAnIdleAgentWhichJobsToStopOnceTheyHaveRunTheCheckInterval(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	setState(t, tk, "a", states.Idle, 0)
	p.since, p.haveSince, p.checkS, p.jobs = 100, true, 600, []BgJob{{Name: "npm test"}} // no start recorded: counts from the stretch's start
	b.SweepBackgroundCheck(tk, 500)
	if len(p.sent) != 0 {
		t.Fatalf("asked before the interval: %v", p.sent)
	}
	b.SweepBackgroundCheck(tk, 800)
	if len(p.sent) != 1 || !strings.Contains(p.sent[0], "1. npm test") || !strings.Contains(p.sent[0], "a process you detached (nohup, &, PPID 1) is not asked about") || countEvents(t, tk, "a", "background_checked") != 1 {
		t.Fatalf("%v", p.sent)
	}
	b.SweepBackgroundCheck(tk, 900)
	if len(p.sent) != 1 {
		t.Fatalf("asked again inside the interval: %v", p.sent)
	}
	// A notice that could not be sent leaves no check behind.
	tk, w, b, p = timebox(t)
	w.bgWork, p.sendOK = true, false
	setState(t, tk, "a", states.Idle, 0)
	p.since, p.haveSince, p.checkS = 100, true, 600
	b.SweepBackgroundCheck(tk, 800)
	if countEvents(t, tk, "a", "background_checked") != 0 {
		t.Fatal("an ask that was not sent is recorded as asked")
	}
}

func TestTheBackgroundCheckAsksAboutEachJobOnceAStretchAndAgainOnlyAboutNewWork(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	setState(t, tk, "a", states.Idle, 0)
	p.since, p.haveSince, p.checkS, p.jobs = 100, true, 600, []BgJob{{Name: "npm run dev", Started: 100}}
	b.SweepBackgroundCheck(tk, 800)
	if len(p.sent) != 1 || !strings.Contains(p.sent[0], "1. npm run dev") || !strings.Contains(p.sent[0], "asked again only about work started later") {
		t.Fatalf("%v", p.sent)
	}
	// The kept job is not asked about at the next due check: no message, no event.
	b.SweepBackgroundCheck(tk, 1500)
	if len(p.sent) != 1 || countEvents(t, tk, "a", "background_checked") != 1 {
		t.Fatalf("a kept job was asked about again: %v", p.sent)
	}
	// A job that starts beside it is asked about, alone, once it has itself run the interval.
	p.jobs = []BgJob{{Name: "npm run dev", Started: 100}, {Name: "go test ./...", Started: 1550}}
	b.SweepBackgroundCheck(tk, 2100)
	if len(p.sent) != 1 {
		t.Fatalf("asked about a job younger than the interval: %v", p.sent)
	}
	b.SweepBackgroundCheck(tk, 2200)
	if len(p.sent) != 2 || !strings.Contains(p.sent[1], "1. go test ./...") || strings.Contains(p.sent[1], "npm run dev") {
		t.Fatalf("%v", p.sent)
	}
	b.SweepBackgroundCheck(tk, 2900)
	if len(p.sent) != 2 {
		t.Fatalf("%v", p.sent)
	}
	// A new stretch (the work ended and began again) asks about the same job again.
	p.since, p.jobs = 3000, []BgJob{{Name: "npm run dev", Started: 3000}, {Name: "go test ./...", Started: 3000}}
	b.SweepBackgroundCheck(tk, 3700)
	if len(p.sent) != 3 || !strings.Contains(p.sent[2], "1. npm run dev") || !strings.Contains(p.sent[2], "2. go test ./...") {
		t.Fatalf("%v", p.sent)
	}
}

func TestTheBackgroundCheckAsksAboutUnnamedWorkOnceAndAgainOnlyWhenThereIsMore(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	setState(t, tk, "a", states.Idle, 0)
	p.since, p.haveSince, p.checkS = 100, true, 600
	b.SweepBackgroundCheck(tk, 800)
	if len(p.sent) != 1 || !strings.Contains(p.sent[0], "something Handline cannot name") {
		t.Fatalf("%v", p.sent)
	}
	b.SweepBackgroundCheck(tk, 1500)
	if len(p.sent) != 1 {
		t.Fatalf("nameless work was asked about again: %v", p.sent)
	}
	// Two jobs counted, none named: more than was asked about, so it is asked again.
	if err := db.SetCursor(tk.Q, "bgcount:a", 2); err != nil {
		t.Fatal(err)
	}
	b.SweepBackgroundCheck(tk, 2200)
	if len(p.sent) != 2 || !strings.Contains(p.sent[1], "2 that Handline cannot name") {
		t.Fatalf("%v", p.sent)
	}
	// A named job beside them is asked about alone, and the unnamed two are still not asked about after it.
	p.jobs = []BgJob{{Name: "npm run dev", Started: 2250}}
	if err := db.SetCursor(tk.Q, "bgcount:a", 3); err != nil {
		t.Fatal(err)
	}
	b.SweepBackgroundCheck(tk, 2900)
	if len(p.sent) != 3 || !strings.Contains(p.sent[2], "1. npm run dev") || strings.Contains(p.sent[2], "cannot name") {
		t.Fatalf("%v", p.sent)
	}
	b.SweepBackgroundCheck(tk, 3600)
	if len(p.sent) != 3 {
		t.Fatalf("%v", p.sent)
	}
}

// T9309: a stretch days old, one short job after another. A job is asked about only once it has itself run the interval, and "running for"
// is that job's age, not the stretch's.
func TestTheBackgroundCheckWaitsForAJobToRunTheIntervalInADaysOldStretch(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	setState(t, tk, "a", states.Idle, 0)
	now := int64(200_000)
	p.since, p.haveSince, p.checkS, p.jobs = now-2*86400, true, 600, []BgJob{{Name: "tools/check.sh", Started: now - 420}}
	b.SweepBackgroundCheck(tk, now)
	if len(p.sent) != 0 || countEvents(t, tk, "a", "background_checked") != 0 {
		t.Fatalf("a 7-min job was asked about: %v", p.sent)
	}
	b.SweepBackgroundCheck(tk, now+180)
	if len(p.sent) != 1 || !strings.Contains(p.sent[0], "running for 10m: 1. tools/check.sh") {
		t.Fatalf("the job at 10 min: %v", p.sent)
	}
}

// Each job is named as a person reads it, with how long it has run and, where it was read, the CPU time it used: a hung job reads as one.
func TestTheBackgroundCheckSaysEachJobsRunAndCPUTime(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.bgWork = true
	setState(t, tk, "a", states.Idle, 0)
	line := `W=/x; xcodebuild test -project $W/a.xcodeproj > $L 2>&1`
	p.since, p.haveSince, p.checkS = 100, true, 600
	p.jobs = []BgJob{{Name: "shell: " + line, Words: "xcodebuild test", Started: 100}, {Name: "shell: vite dev", Started: 200}}
	p.cpu = map[string]float64{"shell: " + line: 4.2}
	b.SweepBackgroundCheck(tk, 100+45*60)
	if len(p.sent) != 1 || !strings.Contains(p.sent[0], "1. xcodebuild test: 45m, 4s of CPU; 2. shell: vite dev: 43m.") {
		t.Fatalf("%v", p.sent)
	}
	var names string
	tk.Q.QueryRow("SELECT json_extract(payload, '$.names') FROM events WHERE kind = 'background_checked'").Scan(&names)
	if !strings.Contains(names, "xcodebuild test -project") {
		t.Fatalf("the check keeps each job by its whole line: %s", names)
	}
}

func TestAHeadNobodyResolvedTellsItsTasksOpenerOnceItsNudgeScheduleIsUsedUp(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "asker", 0)
	if _, err := tk.Q.Exec("INSERT INTO requests(id, ts, requester, target, body, state, edge_ok) VALUES(7, 1, 'asker', 'a', 'x', 'landed', 1), " +
		"(8, 1, 'lead', 'a', 'y', 'landed', 1)"); err != nil {
		t.Fatal(err)
	}
	p.forgotten = &Forgotten{HeadID: 7, IdleS: 3600, Behind: 2, Exhausted: true, Task: &db.Task{ID: tid}}
	b.SweepForgottenResolveCapped(tk, 1000)
	b.SweepForgottenResolveCapped(tk, 1100)
	if len(p.sent) != 1 || !strings.HasPrefix(p.sent[0], "asker: ") || !strings.Contains(msgtest.IDs(tk.Q, p.sent[0]), fmt.Sprintf("T%d (#7)", tid)) || !strings.Contains(p.sent[0], "after 3 reminders") || !strings.Contains(p.sent[0], "2 more waiting") {
		t.Fatalf("%v", p.sent)
	}
	// Blocked on record, or not yet exhausted: nothing, and the mark clears so a later head is told.
	p.forgotten = &Forgotten{HeadID: 7, Exhausted: false}
	b.SweepForgottenResolveCapped(tk, 1200)
	// A head that is no task goes to the opener of the oldest task waiting for the agent (db.AgentNoticeTo).
	p.forgotten = &Forgotten{HeadID: 8, IdleS: 100, Exhausted: true}
	b.SweepForgottenResolveCapped(tk, 1300+NoticeRetryS)
	if len(p.sent) != 2 || !strings.HasPrefix(p.sent[1], "asker: a has been idle 100s on ") {
		t.Fatalf("%v", p.sent)
	}
	// With only a task the founder opened waiting for it and no contact, no one is told: TellAbout keeps it as an event.
	if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'x'"); err != nil {
		t.Fatal(err)
	}
	newTask(t, tk, "a", actor.OwnerKey, 0)
	p.forgotten = &Forgotten{HeadID: 8, Exhausted: false}
	b.SweepForgottenResolveCapped(tk, 1400) // the mark clears
	p.forgotten = &Forgotten{HeadID: 8, IdleS: 180, Exhausted: true}
	b.SweepForgottenResolveCapped(tk, 1500+2*NoticeRetryS)
	if len(p.sent) != 2 || len(p.toldAbout) != 1 || !strings.HasPrefix(p.toldAbout[0], " forgotten_resolve T") {
		t.Fatalf("%v %v", p.sent, p.toldAbout)
	}
}

func TestOneNoticesFailureStopsTheRestAsAnExceptionDid(t *testing.T) {
	tk, _, b, p := timebox(t)
	setState(t, tk, "a", states.Idle, 0)
	p.forgotten = &Forgotten{HeadID: 1}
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
func TestAClosedAgentHoldingADoingTaskIsAskedOnceToActOnIt(t *testing.T) {
	// held sets up agent a holding a doing task, closed with no idle_close event, and answers what a sweep (through Sweep, as the daemon runs it) says
	// once the case has changed it.
	held := func(t *testing.T, change func(tk *Tick, b *Timebox, p *tbPorts, tid int64)) []string {
		tk, _, b, p := timebox(t)
		tid := newTask(t, tk, "a", "boss", 100)
		p.doing[tid] = true
		check(db.SetCurrentTask(tk.Q, "a", tid, true))
		check(db.SetAgentState(tk.Q, "a", states.Idle, 0, ""))
		if _, err := tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", db.Now()-10); err != nil {
			t.Fatal(err)
		}
		if change != nil {
			change(tk, b, p, tid)
		}
		check(b.Sweep(tk, 1000))
		check(b.Sweep(tk, 1100))
		return p.said
	}
	if said := held(t, nil); len(said) != 1 || !strings.HasPrefix(said[0], "a: You hold T1") || !strings.Contains(said[0], "hand it on") || !strings.Contains(said[0], "--blocked-by") {
		t.Fatalf("asked once, with the ways out: %v", said)
	}
	for name, change := range map[string]func(tk *Tick, b *Timebox, p *tbPorts, tid int64){
		"its session is open": func(tk *Tick, _ *Timebox, _ *tbPorts, _ int64) {
			tk.Q.Exec("UPDATE agent_state SET closed_at = NULL WHERE agent = 'a'")
		},
		"the task is not doing": func(_ *Tick, _ *Timebox, p *tbPorts, tid int64) { p.doing[tid] = false },
		"the task waits on another": func(tk *Tick, _ *Timebox, _ *tbPorts, tid int64) {
			check(db.AddBlock(tk.Q, tid, newTask(t, tk, "c", "boss", 100)))
		},
		"the task waits on an open child": func(tk *Tick, _ *Timebox, _ *tbPorts, tid int64) {
			if _, err := db.NewTask(tk.Q, "kid", "c", "a", tid, db.DefaultPriority, "report", 100, ""); err != nil {
				t.Fatal(err)
			}
		},
		"the current task is another agent's": func(tk *Tick, _ *Timebox, p *tbPorts, tid int64) {
			other := newTask(t, tk, "c", "boss", 100)
			p.doing[other] = true
			check(db.SetCurrentTask(tk.Q, "a", other, true))
		},
	} {
		if said := held(t, change); len(said) != 0 {
			t.Errorf("asked although %s: %v", name, said)
		}
	}
}

// A holder that, closed again after the ask, left the task as it was passes it to whom it answers to, with the queue behind it named.
func TestATaskStillHeldAfterTheAskIsHandedOn(t *testing.T) {
	run := func(t *testing.T, change func(tk *Tick, tid int64)) *tbPorts {
		tk, _, b, p := timebox(t)
		tid := newTask(t, tk, "a", "boss", 100)
		newTask(t, tk, "a", "boss", 100)
		p.doing[tid] = true
		check(db.SetCurrentTask(tk.Q, "a", tid, true))
		check(db.SetAgentState(tk.Q, "a", states.Idle, 0, ""))
		tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(500))
		check(b.Sweep(tk, 1000)) // asked
		if len(p.said) != 1 {
			t.Fatalf("asked once: %v", p.said)
		}
		landHeldAsk(tk, tid, 1000)
		tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(1500)) // closed again
		if change != nil {
			change(tk, tid)
		}
		check(b.Sweep(tk, 2000))
		return p
	}
	if p := run(t, nil); len(p.handed) != 1 || !strings.HasPrefix(p.handed[0], "T1 to boss: held after being asked; queue behind it: T2") {
		t.Fatalf("handed to who it answers to, naming the queue: %v", p.handed)
	}
	if p := run(t, func(tk *Tick, _ int64) {
		tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(900))
	}); len(p.handed) != 0 {
		t.Fatalf("handed although it did not close again after the ask: %v", p.handed)
	}
	if p := run(t, func(tk *Tick, tid int64) { must(db.AddComment(tk.Q, tid, "a", "working on it")) }); len(p.handed) != 0 {
		t.Fatalf("handed although it wrote a comment since the ask: %v", p.handed)
	}
}

// landHeldAsk has tid's held ask land in its agent's transcript at at.
func landHeldAsk(tk *Tick, tid, at int64) {
	rid := must(db.Cursor(tk.Q, heldAskPrefix+strconv.FormatInt(tid, 10)))
	tk.Q.Exec("UPDATE requests SET state = 'landed', landed_at = ? WHERE id = ?", at, rid)
}

// heldAfterAsk sets up agent a closed holding a doing task T1 (opened by opener) that was asked at 1000, given the ask then, and closed
// again at 1500.
func heldAfterAsk(t *testing.T, opener string) (*Tick, *Timebox, *tbPorts, int64) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", opener, 100)
	p.doing[tid] = true
	check(db.SetCurrentTask(tk.Q, "a", tid, true))
	check(db.SetAgentState(tk.Q, "a", states.Idle, 0, ""))
	tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(500))
	check(b.Sweep(tk, 1000))
	landHeldAsk(tk, tid, 1000)
	tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(1500))
	return tk, b, p, tid
}

// An agent that could not be woken (parked for usage, or held by the pause) closes again without being given the ask: the task stays
// with it and the ask stays queued, across ticks, until the ask lands; a close after that, with nothing done, hands it on.
func TestAHeldTaskStaysWithAnAgentNotGivenTheAsk(t *testing.T) {
	for name, typing := range map[string]bool{"never sent": false, "typed but not landed": true} {
		tk, _, b, p := timebox(t)
		tid := newTask(t, tk, "a", "boss", 100)
		p.doing[tid] = true
		check(db.SetCurrentTask(tk.Q, "a", tid, true))
		check(db.SetAgentState(tk.Q, "a", states.Idle, 0, ""))
		tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(500))
		check(b.Sweep(tk, 1000))
		rid := must(db.Cursor(tk.Q, heldAskPrefix+strconv.FormatInt(tid, 10)))
		if typing {
			must(db.MarkDelivered(tk.Q, rid))
		}
		for i, at := range []int64{1500, 2500, 3500} { // each wake that failed closes it again
			tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", at)
			check(b.Sweep(tk, at+500))
			if req := must(db.GetRequest(tk.Q, rid)); len(p.handed) != 0 || len(p.said) != 1 || req.State != "queued" {
				t.Fatalf("%s, tick %d: the task stays and the ask waits: handed %v said %v state %s", name, i, p.handed, p.said, req.State)
			}
		}
		tk.Q.Exec("UPDATE requests SET state = 'landed', landed_at = ? WHERE id = ?", int64(4100), rid)
		check(b.Sweep(tk, 4200))
		tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(4500))
		check(b.Sweep(tk, 5000))
		if len(p.handed) != 1 || len(p.said) != 1 {
			t.Fatalf("%s: given the ask and closed with nothing done, handed on: handed %v said %v", name, p.handed, p.said)
		}
	}
}

// An ask that leaves the queue unlanded while its task is still held (withdrawn by someone, closed) is not sent again each tick: it
// counts from when it left.
func TestAHeldAskLeavingTheQueueUnlandedIsNotAskedAgain(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "a", "boss", 100)
	p.doing[tid] = true
	check(db.SetCurrentTask(tk.Q, "a", tid, true))
	check(db.SetAgentState(tk.Q, "a", states.Idle, 0, ""))
	tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(500))
	check(b.Sweep(tk, 1000))
	rid := must(db.Cursor(tk.Q, heldAskPrefix+strconv.FormatInt(tid, 10)))
	tk.Q.Exec("UPDATE requests SET state = 'withdrawn', state_at = 1200 WHERE id = ?", rid)
	check(b.Sweep(tk, 1300))
	check(b.Sweep(tk, 1400))
	if len(p.said) != 1 || must(db.Cursor(tk.Q, fmt.Sprintf("held_asked:%d", tid))) != 1200 {
		t.Fatalf("asked once, counted from its leaving: %v", p.said)
	}
}

func TestAHolderThatWorkedAfterTheAskIsNotHandedOnAndIsAskedAnewAtItsNextClose(t *testing.T) {
	// the ask's own turn is one prompt and one stop: it does not count as work
	tk, b, p, tid := heldAfterAsk(t, "boss")
	db.AddEventAt(tk.Q, 1010, "a", "UserPromptSubmit")
	db.AddEventAt(tk.Q, 1020, "a", "Stop")
	check(b.Sweep(tk, 2000))
	if len(p.handed) != 1 {
		t.Fatalf("the ask's own turn is not work: %v", p.handed)
	}
	for name, add := range map[string]func(tk *Tick){
		"a commit":      func(tk *Tick) { db.AddEventAt(tk.Q, 1100, "a", "commit") },
		"a second stop": func(tk *Tick) { db.AddEventAt(tk.Q, 1030, "a", "Stop"); db.AddEventAt(tk.Q, 1040, "a", "Stop") },
		"a comment at the second of the ask": func(tk *Tick) {
			must(db.AddComment(tk.Q, tid, "a", "x"))
			tk.Q.Exec("UPDATE task_comments SET created_at = 1000")
		},
	} {
		tk, b, p, _ := heldAfterAsk(t, "boss")
		add(tk)
		check(b.Sweep(tk, 2000))
		if len(p.handed) != 0 || len(p.said) != 2 {
			t.Errorf("%s: worked, so asked anew and not handed on: handed %v said %v", name, p.handed, p.said)
		}
		landHeldAsk(tk, tid, 2000)
		tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(2500))
		check(b.Sweep(tk, 3000))
		if len(p.handed) != 1 {
			t.Errorf("%s: closed again without working after the new ask, handed on: %v", name, p.handed)
		}
	}
}

func TestAHeldTaskAnsweringToTheHolderOrTheFounderIsNeverHandedToTheFounder(t *testing.T) {
	for _, opener := range []string{actor.OwnerKey, "a"} {
		tk, b, p, _ := heldAfterAsk(t, opener)
		check(b.Sweep(tk, 2000))
		if len(p.handed) != 0 || p.handTries != 0 {
			t.Errorf("opened by %s: not handed to the founder: %v", opener, p.handed)
		}
	}
}

func TestARefusedHandoffIsNotTriedAgainEveryTick(t *testing.T) {
	tk, b, p, _ := heldAfterAsk(t, "boss")
	p.handErr = fmt.Errorf("refused")
	check(b.Sweep(tk, 2000))
	check(b.Sweep(tk, 2030))
	if p.handTries != 1 {
		t.Fatalf("one try inside the backoff: %d", p.handTries)
	}
	p.handErr = nil
	check(b.Sweep(tk, 2000+HandOffRetryS))
	if len(p.handed) != 1 {
		t.Fatalf("tried again after the backoff: %v", p.handed)
	}
}

// queuedBlocker is a queued task of a's, opened by boss, with task waiter blocked on it since 1000.
func queuedBlocker(t *testing.T, tk *Tick) (blocker, waiter int64) {
	t.Helper()
	blocker, waiter = newTask(t, tk, "a", "boss", 0), newTask(t, tk, "b", "boss", 0)
	if _, err := db.SetTaskQueued(tk.Q, blocker, "boss"); err != nil {
		t.Fatal(err)
	}
	if err := db.AddBlock(tk.Q, waiter, blocker); err != nil {
		t.Fatal(err)
	}
	if _, err := tk.Q.Exec("UPDATE task_blocks SET created_at = 1000"); err != nil {
		t.Fatal(err)
	}
	return blocker, waiter
}

func TestAQueuedTaskOthersWaitOnTellsItsHolderOnce(t *testing.T) {
	tk, _, b, p := timebox(t)
	blocker, waiter := queuedBlocker(t, tk)
	b.SweepQueuedBlockers(tk, 2000)
	if len(p.batched) != 0 {
		t.Fatalf("told with blocker_alarm off: %v", p.batched)
	}
	p.alarmOn = true
	b.SweepQueuedBlockers(tk, 1099)
	if len(p.batched) != 0 {
		t.Fatalf("told before blocker_alarm_s: %v", p.batched)
	}
	b.SweepQueuedBlockers(tk, 1100)
	want := fmt.Sprintf("a: T%d (the work on the thing), held by a, is queued, and T%d has waited on it for", blocker, waiter)
	if len(p.batched) != 1 || !strings.HasPrefix(p.batched[0], want) || !strings.Contains(p.batched[0], fmt.Sprintf("hl task done T%d", blocker)) {
		t.Fatalf("%v", p.batched)
	}
	b.SweepQueuedBlockers(tk, 1399)
	if len(p.batched) != 1 {
		t.Fatalf("the holder is told once: %v", p.batched)
	}
	b.SweepQueuedBlockers(tk, 1399)
	if len(p.toldAbout) != 0 {
		t.Fatalf("the opener is told before blocker_alarm_opener_s: %v", p.toldAbout)
	}
	b.SweepQueuedBlockers(tk, 1400)
	b.SweepQueuedBlockers(tk, 9000)
	if len(p.batched) != 1 {
		t.Fatalf("no agent above the holder is told: %v", p.batched)
	}
	if len(p.toldAbout) != 1 || !strings.HasPrefix(p.toldAbout[0], fmt.Sprintf("boss queued_blocker T%d: ", blocker)) {
		t.Fatalf("the opener is told once, watched: %v", p.toldAbout)
	}
	if n := countEvents(t, tk, "a", "queued_blocker_alarm"); n != 2 || len(p.sent) != 0 {
		t.Fatalf("events %d, typed at once %v", n, p.sent)
	}
	// the wait ends and a new one starts: told again
	if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'x' WHERE id = ?", waiter); err != nil {
		t.Fatal(err)
	}
	b.SweepQueuedBlockers(tk, 9001)
	other := newTask(t, tk, "c", "boss", 0)
	if err := db.AddBlock(tk.Q, other, blocker); err != nil {
		t.Fatal(err)
	}
	tk.Q.Exec("UPDATE task_blocks SET created_at = 9000 WHERE task_id = ?", other)
	b.SweepQueuedBlockers(tk, 9100)
	if len(p.batched) != 2 || !strings.Contains(p.batched[1], fmt.Sprintf("T%d has waited", other)) {
		t.Fatalf("a new wait is told anew: %v", p.batched)
	}
	rows, _ := tk.Q.Query("SELECT json_extract(payload, '$.told') FROM events WHERE kind = 'queued_blocker_alarm' ORDER BY id")
	var told []string
	for rows.Next() {
		var who string
		rows.Scan(&who)
		told = append(told, who)
	}
	rows.Close()
	if strings.Join(told, ",") != "a,boss,a" {
		t.Fatalf("each event names whom it told: %v", told)
	}
}

func TestAReopenedTaskOthersStillWaitOnIsToldAgainCountingFromTheReopen(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.alarmOn = true
	blocker, _ := queuedBlocker(t, tk)
	b.SweepQueuedBlockers(tk, 1100)
	b.SweepQueuedBlockers(tk, 1400)
	// closed and reopened between two sweeps, twice: the cursors are still set, and the last reopen starts a new wait
	for _, at := range []int{1500, 2000} {
		if _, err := tk.Q.Exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'boss', 'reopen_task', ?)`, at, fmt.Sprintf(`{"task_id":%d}`, blocker)); err != nil {
			t.Fatal(err)
		}
	}
	b.SweepQueuedBlockers(tk, 2099)
	if len(p.batched) != 1 {
		t.Fatalf("the reopened wait counts from the reopen: %v", p.batched)
	}
	b.SweepQueuedBlockers(tk, 2100)
	b.SweepQueuedBlockers(tk, 2400)
	if len(p.batched) != 2 || !strings.Contains(p.batched[1], "waited on it for 100s") {
		t.Fatalf("%v", p.batched)
	}
	if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'x', done_at = 2450 WHERE id = ?", blocker); err != nil {
		t.Fatal(err)
	}
	b.SweepQueuedBlockers(tk, 2500)
	var n int
	tk.Q.QueryRow("SELECT COUNT(*) FROM cursors WHERE name LIKE 'blocker_alarm%'").Scan(&n)
	if n != 0 {
		t.Fatalf("a closed task keeps %d alarm cursors", n)
	}
}

func TestTheEarliestWaiterCountsWhateverItsNumberAndTheSweepRunsTheAlarm(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.alarmOn = true
	blocker, _ := queuedBlocker(t, tk)
	later := newTask(t, tk, "c", "boss", 0)
	db.AddBlock(tk.Q, later, blocker)
	tk.Q.Exec("UPDATE task_blocks SET created_at = 950 WHERE task_id = ?", later)
	check(b.Sweep(tk, 1050))
	if len(p.batched) != 1 || !strings.Contains(p.batched[0], "waited on it for 100s") {
		t.Fatalf("%v", p.batched)
	}
}

func TestOnlyAQueuedAgentTaskThatSomethingWaitsOnAlarms(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(tk *Tick, p *tbPorts, blocker, waiter int64)
	}{
		{"doing", func(tk *Tick, _ *tbPorts, blocker, _ int64) { holdSent(t, tk, "a", blocker) }},
		{"itself waiting", func(tk *Tick, _ *tbPorts, blocker, _ int64) {
			db.AddBlock(tk.Q, blocker, newTask(t, tk, "d", "boss", 0)) // its own blocker, a draft, is the head of the chain
		}},
		{"blocked on itself", func(tk *Tick, _ *tbPorts, blocker, waiter int64) {
			tk.Q.Exec("DELETE FROM task_blocks")
			tk.Q.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1000)", blocker, blocker)
		}},
		{"a draft", func(tk *Tick, _ *tbPorts, blocker, _ int64) { db.SetTaskQueued(tk.Q, blocker, "") }},
		{"the founder's", func(tk *Tick, _ *tbPorts, blocker, _ int64) {
			tk.Q.Exec("UPDATE tasks SET owner = ? WHERE id = ?", actor.OwnerKey, blocker)
		}},
		{"the gate's", func(tk *Tick, _ *tbPorts, blocker, _ int64) {
			tk.Q.Exec("UPDATE tasks SET owner = ? WHERE id = ?", db.Gate, blocker)
		}},
		{"its waiter discarded", func(tk *Tick, _ *tbPorts, _, waiter int64) {
			tk.Q.Exec("UPDATE tasks SET discarded_by = 'x' WHERE id = ?", waiter)
		}},
	} {
		tk, _, b, p := timebox(t)
		p.alarmOn = true
		blocker, waiter := queuedBlocker(t, tk)
		c.set(tk, p, blocker, waiter)
		b.SweepQueuedBlockers(tk, 9000)
		if len(p.batched) != 0 {
			t.Errorf("%s: %v", c.name, p.batched)
		}
	}
}

func TestAQueuedChildItsParentWaitsOnAlarmsAndNamesEveryWaiter(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.alarmOn = true
	parent := newTask(t, tk, "b", "boss", 0)
	child, err := db.NewTask(tk.Q, "child", "a", "boss", parent, db.DefaultPriority, "report", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	db.SetTaskQueued(tk.Q, child, "boss")
	waiter := newTask(t, tk, "c", "boss", 0)
	db.AddBlock(tk.Q, waiter, child)
	db.AddBlock(tk.Q, parent, child) // the parent waits twice: as parent from 1000 and by a block from 1080
	tk.Q.Exec("UPDATE tasks SET created_at = 1000 WHERE id = ?", child)
	tk.Q.Exec("UPDATE task_blocks SET created_at = 1050")
	tk.Q.Exec("UPDATE task_blocks SET created_at = 1080 WHERE task_id = ?", parent)
	b.SweepQueuedBlockers(tk, 1099)
	if len(p.batched) != 0 {
		t.Fatalf("the earliest wait (the child's creation) counts: %v", p.batched)
	}
	b.SweepQueuedBlockers(tk, 1100)
	if len(p.batched) != 1 || !strings.Contains(p.batched[0], "waited on it for 100s") {
		t.Fatalf("the parent waits from the child's creation: %v", p.batched)
	}
	b.SweepQueuedBlockers(tk, 9000)
	if len(p.batched) != 1 || !strings.Contains(p.batched[0], fmt.Sprintf("T%d and T%d have waited", parent, waiter)) {
		t.Fatalf("%v", p.batched)
	}
}

// holdSent makes tid sent to agent and the task it holds.
func holdSent(t *testing.T, tk *Tick, agent string, tid int64) {
	t.Helper()
	if _, err := tk.Q.Exec("UPDATE tasks SET sent_at = 1 WHERE id = ?", tid); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(tk.Q, agent, tid, true); err != nil {
		t.Fatal(err)
	}
}

func TestOneWaitIsToldOnceThoughItsFirstWaiterEndsOrTheTaskIsBegunAndPutBack(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.alarmOn = true
	blocker, first := queuedBlocker(t, tk)
	second := newTask(t, tk, "c", "boss", 0)
	db.AddBlock(tk.Q, second, blocker)
	tk.Q.Exec("UPDATE task_blocks SET created_at = 1050 WHERE task_id = ?", second)
	b.SweepQueuedBlockers(tk, 1100)
	tk.Q.Exec("UPDATE tasks SET done_evidence = 'x' WHERE id = ?", first)
	b.SweepQueuedBlockers(tk, 1200)
	holdSent(t, tk, "a", blocker)
	b.SweepQueuedBlockers(tk, 1250)
	db.SetCurrentTask(tk.Q, "a", 0, false)
	b.SweepQueuedBlockers(tk, 1300)
	if len(p.batched) != 1 {
		t.Fatalf("one wait, one notice: %v", p.batched)
	}
}

// The overdue notice and the session-closed ask name what waits behind the held task: the tasks that wait on it, then the holder's queued
// tasks, those others wait on first, three at most.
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
	check(db.SetAgentState(tk.Q, "a", states.Idle, 0, ""))
	tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", db.Now()-10)
	if _, err := tk.Q.Exec("DELETE FROM task_blocks WHERE task_id = ?", onIt); err != nil { // what waited on it stops waiting
		t.Fatal(err)
	}
	b.SweepHeldTaskAfterClose(tk, 1500)
	if len(p.said) != 1 || !strings.Contains(p.said[0], fmt.Sprintf("was closed. Behind it: T%d (queued), which", waited)) ||
		!strings.Contains(p.said[0], fmt.Sprintf("T%d (queued). Do it", extra)) {
		t.Fatalf("%v", p.said)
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

func TestADiscardedTaskDropsItsAlarmCursors(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.alarmOn = true
	blocker, _ := queuedBlocker(t, tk)
	b.SweepQueuedBlockers(tk, 1400)
	if _, err := tk.Q.Exec("UPDATE tasks SET discarded_by = 'boss' WHERE id = ?", blocker); err != nil {
		t.Fatal(err)
	}
	b.SweepQueuedBlockers(tk, 1500)
	var n int
	tk.Q.QueryRow("SELECT COUNT(*) FROM cursors WHERE name LIKE 'blocker_alarm%'").Scan(&n)
	if len(p.batched) != 1 || n != 0 {
		t.Fatalf("told %v, %d cursors left", p.batched, n)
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

// The blocker alarm is about whoever acts on the queued task: an agent on top is told, whoever owns it.
func TestTheBlockerAlarmTellsTheAgentOnTop(t *testing.T) {
	tk, _, b, p := timebox(t)
	p.alarmOn = true
	blocker, _ := queuedBlocker(t, tk)
	check(db.PushTurn(tk.Q, blocker, db.Turn{Agent: "c", By: "a", Since: 900}))
	b.SweepQueuedBlockers(tk, 1100)
	b.SweepQueuedBlockers(tk, 1400)
	toldHolder(t, p, "c")
	// a task the founder owns with an agent on top alarms that agent
	tk2, _, b2, p2 := timebox(t)
	p2.alarmOn = true
	blocker2, _ := queuedBlocker(t, tk2)
	_, err := tk2.Q.Exec("UPDATE tasks SET owner = ? WHERE id = ?", actor.OwnerKey, blocker2)
	check(err)
	check(db.PushTurn(tk2.Q, blocker2, db.Turn{Agent: "c", By: actor.OwnerKey, Since: 900}))
	b2.SweepQueuedBlockers(tk2, 1100)
	if len(p2.batched) != 1 || !strings.HasPrefix(p2.batched[0], "c: ") {
		t.Fatalf("%v", p2.batched)
	}
}

// An agent closed while it holds a doing task it acts on by a turn over another owner is asked to act on it.
func TestAClosedAgentHoldingATaskByATurnIsAsked(t *testing.T) {
	tk, _, b, p := timebox(t)
	tid := newTask(t, tk, "o", "boss", 100)
	check(db.PushTurn(tk.Q, tid, db.Turn{Agent: "a", By: "o", Since: 900}))
	p.doing[tid] = true
	check(db.SetCurrentTask(tk.Q, "a", tid, true))
	check(db.SetAgentState(tk.Q, "a", states.Idle, 0, ""))
	tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = 'a'", int64(500))
	b.SweepHeldTaskAfterClose(tk, 1000)
	if len(p.said) != 1 || !strings.HasPrefix(p.said[0], fmt.Sprintf("a: You hold T%d", tid)) {
		t.Fatalf("%v", p.said)
	}
}

// An agent parked at its account's limit runs no clock of its tasks: it goes on from what it had left when the agent wakes.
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
	must(tk.Q.Exec("INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(900, 1020, 'a', 'p1', 'which?', 'queued', 'ask')"))
	must(tk.Q.Exec("INSERT INTO task_requests(task_id, request_id) VALUES(?, 900)", tid))
	b.SweepTaskTimeouts(tk, 1020)
	b.SweepTaskTimeouts(tk, 5000)
	var left sql.NullInt64
	check(tk.Q.QueryRow("SELECT timeout_left FROM tasks WHERE id = ?", tid).Scan(&left))
	if left.Int64 != 80 || len(p.batched) != 0 {
		t.Fatalf("the ask ran the clock: %v %v", left, p.batched)
	}
}

// An ask about a held task that the closed agent has not been given yet is taken back once the task ends or moves on, and the task
// counts as never asked; notices folded into one stay.
func TestAHeldAskStillQueuedWhenItsTaskEndsIsTakenBack(t *testing.T) {
	tk, w, b, p := timebox(t)
	w.agents = []string{"a", "b", "c", "d"}
	ask := func(agent string) (int64, int64) {
		tid := newTask(t, tk, agent, "boss", 100)
		p.doing[tid] = true
		check(db.SetCurrentTask(tk.Q, agent, tid, true))
		check(db.SetAgentState(tk.Q, agent, states.Idle, 0, ""))
		tk.Q.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = ?", int64(500), agent)
		b.SweepHeldTaskAfterClose(tk, 1000)
		return tid, must(db.Cursor(tk.Q, heldAskPrefix+strconv.FormatInt(tid, 10)))
	}
	ended, plain := ask("a")
	kept, folded := ask("b")
	held, still := ask("c")
	moved, handed := ask("d")
	if plain == 0 || folded == 0 || still == 0 || handed == 0 || len(p.said) != 4 {
		t.Fatalf("%d %d %d %d %v", plain, folded, still, handed, p.said)
	}
	tk.Q.Exec("UPDATE requests SET body = body || ? WHERE id = ?", "\n\n"+db.DigestHead+"1 result", folded)
	p.doing[ended], p.doing[kept] = false, false
	check(db.PushTurn(tk.Q, moved, db.Turn{Agent: "e", By: "d", Since: 1050}))
	b.SweepHeldTaskAfterClose(tk, 1100)
	state := func(rid int64) string { r := must(db.GetRequest(tk.Q, rid)); return r.State + " " + r.Body }
	for _, rid := range []int64{plain, handed} {
		if got := state(rid); !strings.HasPrefix(got, "withdrawn ") {
			t.Fatalf("an ask alone is withdrawn: %q", got)
		}
	}
	if got := state(folded); got != "queued "+db.DigestHead+"1 result" {
		t.Fatalf("the notices stay queued without the ask: %q", got)
	}
	if got := state(still); !strings.HasPrefix(got, "queued You hold T") {
		t.Fatalf("an ask of a task still doing stays: %q", got)
	}
	cursor := func(prefix string, tid int64) int64 { return must(db.Cursor(tk.Q, prefix+strconv.FormatInt(tid, 10))) }
	if cursor(heldAskPrefix, ended) != 0 || cursor("held_asked:", ended) != 0 || cursor("held_asked:", moved) != 0 {
		t.Fatal("a task whose ask was taken back counts as never asked")
	}
	if cursor(heldAskPrefix, held) == 0 || cursor("held_asked:", held) == 0 {
		t.Fatal("an ask still standing keeps its cursors")
	}
}
