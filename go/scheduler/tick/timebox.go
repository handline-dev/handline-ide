package tick

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/timefmt"
)

// Four notices about work that has run long, all read from the db every tick: a task past its time box (SweepTaskTimeouts), background
// work about to outlive the agent's prompt cache (the agent's task opener or contact is told it may be stopped after a veto window), and an agent IDLE with
// its wait never recorded or nudged about a forgotten head as often as the schedule allows (the task's opener is told once, else the
// workspace's contact). A notice to an agent is a line sent to its open session, so one that cannot be sent now is tried again; one with
// nobody to tell is kept only as an event (TellAbout).
const (
	TitleShown = 60
	// NoticeRetryS: a notice that could not be sent (mid-turn, awaiting a permission, no session) is not tried again for this long, per agent.
	NoticeRetryS = 60
	// HandOffRetryS: a handoff the daemon was refused is not tried again for this long, per task.
	HandOffRetryS = 600
)

// Forgotten is what an agent holds when it looks like a resolve nobody wrote, with the questions timebox asks about its head: an idle agent whose current head request nobody
// resolved. Task is the head's task when it is one.
type Forgotten struct {
	HeadID    int64
	Task      *db.Task
	IdleS     int64
	Behind    int
	Blocked   bool // the head's task waits on another
	Exhausted bool // the nudge schedule is used up
}

// TimeboxPorts are the foreign calls the notices make: the board's actions, delivery's background bookkeeping, and the idle-close settings.
type TimeboxPorts interface {
	// TaskDoing is whether the task's state is doing.
	TaskDoing(q db.Q, t *db.Task) bool
	// SendNotice types one line into the agent's open session: true when the line was sent.
	SendNotice(q db.Q, agent, text string) bool
	// TellAbout is supervisor.Env.TellAbout: NoticeTarget of to hears text about agent and its task tid.
	TellAbout(q db.Q, to, agent string, tid int64, text, reason string, now int64) error
	// NoticeTarget is supervisor.Env.NoticeTarget: who hears a notice about agent addressed to to; "" for no one.
	NoticeTarget(q db.Q, to, agent string) string
	// SendBatch writes text as a notice for the agent's next digest (delivery.ClassBatch).
	SendBatch(q db.Q, agent, text string) error
	// SayNow is a say to the agent that wakes its closed session, as a request delivered at once; it answers the request.
	SayNow(q db.Q, agent, text string) (int64, error)
	// HandOffHeld hands task tid to `to` as the daemon, with the note.
	HandOffHeld(q db.Q, tid int64, to, note string) error
	BgStale(q db.Q, agent string, now int64) bool
	BgOwesNothing(q db.Q, agent string) bool
	BgSilentS(q db.Q, agent string, now int64) (int64, bool)
	BgSince(q db.Q, agent string) (int64, bool)
	BgPromptedAt(q db.Q, agent string) int64
	StaleBgVetoS() int64
	ForgottenResolve(q db.Q, agent string, row *db.AgentState, now int64) *Forgotten
	NudgeScheduleLen() int
	// NeverCloses is whether the agent's idle session is set never to close.
	NeverCloses(agent string) bool
	BgNoticeS(agent string) int64
	BgGraceS(agent string) int64
	BgCheckS(agent string) int64
	// BlockerAlarm is the blocker_alarm setting and its holder and opener thresholds.
	BlockerAlarm() (on bool, holderS, openerS int64)
	// BgJobs is what still runs, one per job, the last count of them when count is set.
	BgJobs(q db.Q, agent string, count int, now int64) []BgJob
	// JobsCPU is jobs with the CPU time each has used so far, where it can be read.
	JobsCPU(q db.Q, agent string, jobs []BgJob) []BgJob
}

// Timebox is the four notices.
type Timebox struct {
	Ports TimeboxPorts
}

// tell types text at who, at most once per NoticeRetryS; with who "" (no one to tell) TellAbout keeps it as an event.
func (b *Timebox) tell(t *Tick, who, agent string, tid int64, reason, text string, now int64) bool {
	if who == "" {
		check(b.Ports.TellAbout(t.Q, who, agent, tid, text, reason, now))
		return true
	}
	key := "notice_try:" + who
	if now-must(db.Cursor(t.Q, key)) < NoticeRetryS {
		return false
	}
	check(db.SetCursor(t.Q, key, now))
	return b.Ports.SendNotice(t.Q, who, text)
}

// parked is whether agent is parked (at its account's limit, or until its next session), which no clock of its runs through.
func (b *Timebox) parked(t *Tick, agent string) bool {
	row := must(db.GetAgentState(t.Q, agent))
	return row != nil && row.State == states.Parked
}

// answerer is who hears about an agent stuck on task tid ("" for no one), and the task the notice is about: NoticeTarget of db.NoticeTo
// of the task, or with none of db.AgentNoticeTo.
func (b *Timebox) answerer(t *Tick, agent string, tid int64) (string, int64) {
	if tid == 0 {
		who, about, err := db.AgentNoticeTo(t.Q, agent)
		check(err)
		return b.Ports.NoticeTarget(t.Q, who, agent), about
	}
	return b.Ports.NoticeTarget(t.Q, db.NoticeTo(must(db.GetTask(t.Q, tid)), agent), agent), tid
}

// SweepTaskTimeouts runs each task's `hl task new -t/--timeout` clock: it counts only while the task is doing and nothing holds it (a
// blocker, a child, the founder's turn or ask, its agent's park), and goes on from what it had left when the hold ends. Past its length it
// runs on, over; its holder and db.NoticeTo are told then and each further length, until it is done, extended (`hl task edit --timeout`) or
// released. A task with no timeout_s takes the default where it becomes doing.
func (b *Timebox) SweepTaskTimeouts(t *Tick, now int64) {
	for _, row := range must(db.TasksToClock(t.Q)) {
		tid, holder := row.ID, db.HolderOf(row.Acting)
		if holder == verdict.GateHolds {
			continue // the gate sweep closes it at its deadline
		}
		waits := holder == verdict.AgentHolds && must(db.TaskWaits(t.Q, tid))
		if holder == verdict.FounderHolds || waits || must(db.FounderAsked(t.Q, tid)) || b.parked(t, row.Acting) || !b.Ports.TaskDoing(t.Q, row) {
			check(db.PauseTaskTimeout(t.Q, tid, now))
			continue
		}
		if !row.TimeoutAt.Valid {
			check(db.AdvanceTaskTimeout(t.Q, tid, now, db.DefaultTaskTimeoutS))
			continue
		}
		if !verdict.Overdue("doing", holder, waits, row.TimeoutAt.Int64, now) {
			continue
		}
		// told at its end, then each further length it runs
		box, over := row.TimeoutS.Int64, now-row.TimeoutAt.Int64
		if box <= 0 {
			box = db.DefaultTaskTimeoutS
		}
		if told := must(db.TimeoutNotices(t.Q, tid)); told.N > 0 && over < told.LastOver+box {
			continue
		}
		title := shortTitle(row.Title)
		text := fmt.Sprintf("T%d (%s), held by %s, has been doing past its %s timeout.%s Do it, hand it on (`hl task handoff T%d <agent> \"<note>\"`), "+
			"mark what blocks it (`hl task edit T%d --blocked-by T<n>`), or put the founder on it if only they can decide (`hl task comment T%d add \"<the decision, and what you recommend>\" --turn human`). "+
			"`hl task release T%d \"<reason>\"` takes it back.",
			tid, title, addr.Ref(row.Acting), timefmt.Ago(box), behindLine(t, row.Acting, tid), tid, tid, tid, tid)
		var notified []string
		if !actor.IsPerson(row.Acting) {
			opener := b.Ports.NoticeTarget(t.Q, db.NoticeTo(row, row.Acting), row.Acting)
			check(b.Ports.SendBatch(t.Q, row.Acting, text))
			check(b.Ports.TellAbout(t.Q, opener, row.Acting, tid, text, "task_timeout", now))
			notified = append(notified, row.Acting)
			if opener != "" {
				notified = append(notified, opener)
			}
		}
		// on the holder, whom it is about. deadline is the box's end, over_s how far past it the clock has run.
		must(db.AddEvent(t.Q, row.Acting, "task_timeout_exceeded", db.KV{K: "task_id", V: tid}, db.KV{K: "timeout_s", V: box}, db.KV{K: "notified", V: notified},
			db.KV{K: "text", V: text}, db.KV{K: "deadline", V: row.TimeoutAt.Int64}, db.KV{K: "over_s", V: over}))
		t.logf("  T%d: doing, past its %s timeout - %s told", tid, timefmt.Ago(box), strings.Join(notified, ", "))
	}
}

// SweepQueuedBlockers: a queued task that other open tasks wait on (a block or a parent) has no clock running, so nothing tells anyone it
// holds them up. With blocker_alarm on, once the first of them has waited blocker_alarm_s its holder is told, and at blocker_alarm_opener_s
// db.NoticeTo of the task; each once per wait, which ends when no task waits on it or the task is closed. A reopened task's wait counts from the
// reopen. A task that itself waits is left to the head of its chain.
func (b *Timebox) SweepQueuedBlockers(t *Tick, now int64) {
	on, holderS, openerS := b.Ports.BlockerAlarm()
	if !on {
		return
	}
	for _, prefix := range []string{"blocker_alarm:", "blocker_alarm_lead:"} {
		check(db.ClearCursorsOfEndedTasks(t.Q, prefix))
	}
	for _, row := range must(db.TasksToClock(t.Q)) {
		tid := row.ID
		held, opened := fmt.Sprintf("blocker_alarm:%d", tid), fmt.Sprintf("blocker_alarm_lead:%d", tid) // a kept cursor: its old name stays
		waiters := must(db.WaitersOn(t.Q, tid))
		if len(waiters) == 0 {
			check(db.ClearCursor(t.Q, held))
			check(db.ClearCursor(t.Q, opened))
			continue
		}
		if db.HolderOf(row.Acting) != verdict.AgentHolds || must(db.TaskState(t.Q, row)) != "queued" || must(db.TaskWaits(t.Q, tid)) {
			continue
		}
		since := waiters[0].Since
		for _, w := range waiters {
			since = min(since, w.Since)
		}
		reopened := must(db.ReopenedAt(t.Q, tid))
		since = max(since, reopened)
		text := fmt.Sprintf("T%d (%s), held by %s, is queued, and %s %s waited on it for %s. Start it, close it if its work is done "+
			"(`hl task done T%d \"<evidence>\"`), or hand it on (`hl task handoff T%d <agent> \"<note>\"`).",
			tid, shortTitle(row.Title), addr.Ref(row.Acting), waitNames(waiters), waitVerb(waiters, "has", "have"), timefmt.Ago(now-since), tid, tid)
		for _, level := range []struct {
			key, who string
			afterS   int64
		}{{held, row.Acting, holderS}, {opened, "", openerS}} {
			if told := must(db.Cursor(t.Q, level.key)); now-since < level.afterS || told != 0 && told >= reopened {
				continue
			}
			if level.key == opened {
				level.who = b.Ports.NoticeTarget(t.Q, db.NoticeTo(row, row.Acting), row.Acting)
			}
			if level.key == held {
				check(b.Ports.SendBatch(t.Q, level.who, text))
			} else {
				check(b.Ports.TellAbout(t.Q, level.who, row.Acting, tid, text, "queued_blocker", now))
			}
			check(db.SetCursor(t.Q, level.key, now))
			must(db.AddEvent(t.Q, row.Acting, "queued_blocker_alarm", db.KV{K: "task_id", V: tid}, db.KV{K: "told", V: level.who},
				db.KV{K: "since", V: since}, db.KV{K: "text", V: text}))
			t.logf("  T%d: queued, waited on by %s for %s - %s told", tid, waitNames(waiters), timefmt.Ago(now-since), cmp.Or(level.who, "no one"))
		}
	}
}

// BehindShown is how many tasks a Behind it sentence names before "+N more".
const BehindShown = 3

// behindLine is " Behind it: ..." for task tid that holder holds, or "": the open tasks that wait on it, then holder's queued tasks that
// cannot start while it holds tid, each with the open tasks that wait on it; those that others wait on first.
func behindLine(t *Tick, holder string, tid int64) string {
	var waited, rest []string
	onIt := map[int64]bool{}
	if ws := must(db.WaitersOn(t.Q, tid)); len(ws) > 0 {
		waited = append(waited, waitNames(ws)+" "+waitVerb(ws, "waits", "wait")+" on it")
		for _, w := range ws {
			onIt[w.ID] = true
		}
	}
	for _, o := range must(db.OpenTasksOf(t.Q, holder)) {
		if o.ID == tid || onIt[o.ID] || must(db.TaskState(t.Q, o)) != "queued" {
			continue
		}
		if ws := must(db.WaitersOn(t.Q, o.ID)); len(ws) > 0 {
			waited = append(waited, fmt.Sprintf("T%d (queued), which %s %s on", o.ID, waitNames(ws), waitVerb(ws, "waits", "wait")))
		} else {
			rest = append(rest, fmt.Sprintf("T%d (queued)", o.ID))
		}
	}
	all := append(waited, rest...)
	if len(all) == 0 {
		return ""
	}
	if len(all) > BehindShown {
		all = append(all[:BehindShown], fmt.Sprintf("+%d more", len(all)-BehindShown))
	}
	return " Behind it: " + strings.Join(all, "; ") + "."
}

// waitNames is the waiters' numbers, BehindShown of them and then how many more.
func waitNames(ws []db.Waiter) string {
	var names []string
	for _, w := range ws[:min(len(ws), BehindShown)] {
		names = append(names, fmt.Sprintf("T%d", w.ID))
	}
	if len(ws) > BehindShown {
		names = append(names, fmt.Sprintf("%d more", len(ws)-BehindShown))
	}
	return joinAnd(names)
}

func waitVerb(ws []db.Waiter, one, many string) string {
	if len(ws) > 1 {
		return many
	}
	return one
}

// joinAnd is "a", "a and b", "a, b and c".
func joinAnd(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// shortTitle is a task's title on one line, cut to TitleShown.
func shortTitle(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	if r := []rune(title); len(r) > TitleShown {
		title = strings.TrimRight(string(r[:TitleShown]), " \t\n") + "…"
	}
	return title
}

// SweepStaleBackground tells once (answerer) that an agent's background work is stale, and that its session may be closed - which
// stops the work - after the veto window. The mark is cleared when the work is no longer stale, so a later stretch is told again. With
// no one to tell, the mark that starts the veto window is not set, so the work is never stopped unwarned; the event is kept once.
func (b *Timebox) SweepStaleBackground(t *Tick, now int64) {
	for _, agent := range t.Host.Agents() {
		key, untold := db.StaleBgToldKey(agent), "stale_bg_untold:"+agent
		if !b.Ports.BgStale(t.Q, agent, now) || b.Ports.BgOwesNothing(t.Q, agent) || b.Ports.NeverCloses(agent) {
			check(db.ClearCursor(t.Q, key))
			check(db.ClearCursor(t.Q, untold))
			continue
		}
		if must(db.Cursor(t.Q, key)) != 0 || must(db.Cursor(t.Q, untold)) != 0 {
			continue
		}
		silent, _ := b.Ports.BgSilentS(t.Q, agent, now)
		since, have := b.Ports.BgSince(t.Q, agent)
		if !have {
			since = now
		}
		text := fmt.Sprintf("%s has had background work for %s and shown nothing for %s. In %s its session may be closed, which stops that work, "+
			"unless it shows activity or the founder sets its idle timeout to never in the app's settings.",
			addr.Ref(agent), timefmt.Ago(now-since), timefmt.Ago(silent), timefmt.Ago(b.Ports.StaleBgVetoS()))
		who, about := b.answerer(t, agent, 0)
		if who == "" {
			b.tell(t, who, agent, about, "stale_background", text, now)
			check(db.SetCursor(t.Q, untold, now))
			continue
		}
		if b.tell(t, who, agent, about, "stale_background", text, now) {
			check(db.SetCursor(t.Q, key, now))
			must(db.AddEvent(t.Q, agent, "stale_background", db.KV{K: "told", V: who}, db.KV{K: "silent_s", V: silent}))
			t.logf("  %s: background work stale (%s silent) - %s told", agent, timefmt.Ago(silent), who)
		}
	}
}

// SweepForgottenBackground: background work nobody waits on settles itself, with nobody asked. When the agent's idle window is over it is
// told once to finish or stop the work; bg_grace_s later, with nothing shown, the idle close ends the session and its work. An agent set
// to never close is left alone. Both marks clear with the stretch: when the work ends, or a request, an ask or a task makes it owed.
func (b *Timebox) SweepForgottenBackground(t *Tick, now int64) {
	for _, agent := range t.Host.Agents() {
		key, noted := "bg_prompt:"+agent, "bg_stop_noted:"+agent
		if !t.Delivery.HasBackgroundWork(t.Q, agent) || !b.Ports.BgOwesNothing(t.Q, agent) || b.Ports.NeverCloses(agent) {
			check(db.ClearCursor(t.Q, key))
			check(db.ClearCursor(t.Q, noted))
			continue
		}
		silent, haveSilent := b.Ports.BgSilentS(t.Q, agent, now)
		if b.Ports.BgPromptedAt(t.Q, agent) == 0 {
			if !haveSilent || silent < b.Ports.BgNoticeS(agent) {
				continue
			}
			text := fmt.Sprintf("You have shown nothing for %s, with no request open, and background work is still running. Finish it or stop it now, "+
				"and say in one line what it was. If nothing more is shown in %s, it is stopped and this session closed.",
				timefmt.Ago(silent), timefmt.Ago(b.Ports.BgGraceS(agent)))
			if b.tell(t, agent, agent, 0, "background_prompted", text, now) {
				check(db.SetCursor(t.Q, key, now))
				must(db.AddEvent(t.Q, agent, "background_prompted", db.KV{K: "silent_s", V: silent}))
				t.logf("  %s: background work with nothing owed, silent %s - told to finish or stop it", agent, timefmt.Ago(silent))
			}
		}
	}
}

// BgJob is a background job: its name, one line, as a person reads it (Words, "" for the name), its id and type, when it started (0 when
// that is not recorded), and the CPU time it has used, in seconds (CPUKnown false when it was not read).
type BgJob struct {
	Name, Words, ID, Type string
	Started               int64
	CPU                   float64
	CPUKnown              bool
}

// SweepBackgroundCheck: at a turn's end, an agent is told which of its background jobs have run bg_check_s or longer, each with how long
// it has run and the CPU time it used in that run, so a job that hung reads as one (no rule calls little CPU stuck: a server idles), and asked to stop
// what it no longer needs - a shell nobody stops holds off the context rollover. Not the idle close: busy or idle, owing or not, a "never
// close" agent too. It waits out a notice already in flight. A job is asked about once a stretch, once it has itself run bg_check_s; a job
// whose start is not recorded, and work Handline cannot name, count from the stretch's start.
func (b *Timebox) SweepBackgroundCheck(t *Tick, now int64) {
	for _, agent := range t.Host.Agents() {
		row := must(db.GetAgentState(t.Q, agent))
		if row == nil || !t.Delivery.HasBackgroundWork(t.Q, agent) || row.State != states.Idle || b.Ports.BgPromptedAt(t.Q, agent) != 0 {
			continue
		}
		since, have := b.Ports.BgSince(t.Q, agent)
		if !have {
			since = now
		}
		count := int(must(db.Cursor(t.Q, "bgcount:"+agent)))
		jobs, unnamed, oldest := newBackgroundWork(t.Q, agent, since, now-b.Ports.BgCheckS(agent), b.Ports.BgJobs(t.Q, agent, count, now), count)
		if len(jobs) == 0 && unnamed == 0 {
			continue
		}
		listing := backgroundListing(b.Ports.JobsCPU(t.Q, agent, jobs), unnamed, since, now)
		text := fmt.Sprintf("Background work has been running for %s: %s. Stop what you no longer need, and for each one you keep say in a line why. "+
			"If it watches for another task, stop it and set `--blocked-by T<n>` on your task instead. Only work this session started counts: "+
			"a process you detached (nohup, &, PPID 1) is not asked about. Each is asked about once: you are asked again only about work started later.",
			timefmt.Ago(now-oldest), listing)
		// The event goes in before the send: its id is what separates the turn that ended before the check from the one that answers it.
		// It is stamped with the tick's time, which a test can set, as it sets since.
		var names []string
		for _, j := range jobs {
			names = append(names, j.Name)
		}
		checked := must(db.AddEventAt(t.Q, now, agent, "background_checked", db.KV{K: "jobs", V: len(jobs)}, db.KV{K: "unnamed", V: unnamed},
			db.KV{K: "names", V: names}))
		told := false
		func() {
			defer func() {
				if !told { // nothing sent, or the send raised: no check was asked
					_, _ = t.Q.Exec("DELETE FROM events WHERE id = ?", checked)
				}
			}()
			told = b.tell(t, agent, agent, 0, "background_checked", text, now)
		}()
		if told {
			t.logf("  %s: background work for %s - asked which to stop", agent, timefmt.Ago(now-oldest))
		}
	}
}

// newBackgroundWork is the running work no check asked about since the work began and that started by due: the jobs not asked about
// before, the unnamed count when it is more than was asked about (else 0), and when the oldest named one started (the
// stretch's start when only unnamed work is new). count is how
// many jobs the last Stop counted.
func newBackgroundWork(q db.Q, agent string, since, due int64, jobs []BgJob, count int) ([]BgJob, int, int64) {
	unnamed := max(max(count, len(jobs))-len(jobs), 0)
	if len(jobs) == 0 && unnamed == 0 {
		unnamed = unnamedOnly
	}
	asked, askedUnnamed := askedThisStretch(q, agent, since)
	var fresh []BgJob
	oldest := int64(0)
	for _, j := range jobs {
		started := j.Started
		if started == 0 {
			started = since
		}
		if asked[j.Name] || started > due {
			continue
		}
		fresh = append(fresh, j)
		if oldest == 0 || started < oldest {
			oldest = started
		}
	}
	if unnamed <= askedUnnamed || since > due {
		unnamed = 0
	}
	if unnamed > 0 && oldest == 0 {
		oldest = since
	}
	return fresh, unnamed, oldest
}

// unnamedOnly is the unnamed count of work Handline can neither name nor count.
const unnamedOnly = 1

// backgroundListing numbers the jobs, each with how long it has run (from since when its start is not recorded) and its CPU time when
// known: "1. xcodebuild test: 45m, 4s of CPU". The unnamed ones come last.
func backgroundListing(jobs []BgJob, unnamed int, since, now int64) string {
	var lines []string
	for i, j := range jobs {
		started := j.Started
		if started == 0 {
			started = since
		}
		line := fmt.Sprintf("%d. %s: %s", i+1, cmp.Or(j.Words, j.Name), timefmt.Ago(now-started))
		if j.CPUKnown {
			line += fmt.Sprintf(", %s of CPU", timefmt.Ago(int64(j.CPU)))
		}
		lines = append(lines, line)
	}
	switch {
	case len(jobs) == 0 && unnamed == unnamedOnly:
		return "something Handline cannot name"
	case unnamed > 0:
		lines = append(lines, fmt.Sprintf("%d that Handline cannot name", unnamed))
	}
	return strings.Join(lines, "; ")
}

// askedThisStretch is what the background checks since the work began asked about: the jobs they named, and the most unnamed work.
func askedThisStretch(q db.Q, agent string, since int64) (map[string]bool, int) {
	asked := map[string]bool{}
	rs, err := q.Query("SELECT COALESCE(j.value, ''), COALESCE(json_extract(e.payload, '$.unnamed'), 0) FROM events e "+
		"LEFT JOIN json_each(e.payload, '$.names') j WHERE e.agent = ? AND e.kind = 'background_checked' AND e.ts >= ?", agent, since)
	check(err)
	defer rs.Close()
	unnamed := 0
	for rs.Next() {
		var name string
		var n int
		check(rs.Scan(&name, &n))
		if name != "" {
			asked[name] = true
		}
		unnamed = max(unnamed, n)
	}
	check(rs.Err())
	return asked, unnamed
}

// SweepForgottenResolveCapped: the nudge about a forgotten head stops once its schedule is used up rather than
// nudging the agent forever - an agent that turns out to be genuinely stuck, not forgetful, still needs someone to look, so the head's
// task opener (else the workspace's contact) is told once instead. Cleared as soon as it no longer applies, so a later head that is also forgotten and also runs out the
// schedule is told again.
func (b *Timebox) SweepForgottenResolveCapped(t *Tick, now int64) {
	for _, agent := range t.Host.Agents() {
		toldKey := "forgotten_capped_told:" + agent
		found := b.Ports.ForgottenResolve(t.Q, agent, must(db.GetAgentState(t.Q, agent)), now)
		if found == nil || found.Blocked || !found.Exhausted {
			check(db.ClearCursor(t.Q, toldKey))
			continue
		}
		if must(db.Cursor(t.Q, toldKey)) == found.HeadID {
			continue
		}
		var tid int64
		if found.Task != nil {
			tid = found.Task.ID
		}
		who, about := b.answerer(t, agent, tid)
		name := db.MsgName(t.Q, found.HeadID)
		read, on := fmt.Sprintf("`hl read %s`; ", name), name
		if found.Task != nil {
			on = fmt.Sprintf("T%d (%s)", found.Task.ID, name)
		}
		after := fmt.Sprintf("after %d reminders", b.Ports.NudgeScheduleLen())
		more := ""
		if found.Behind > 0 {
			more = fmt.Sprintf(" with %d more waiting behind it", found.Behind)
		}
		var look string
		typed := addr.Address(t.Q, who, agent) // the word who can type for it
		if found.Task != nil {
			look = fmt.Sprintf("Look at it: %stake it back with `hl task release T%d \"<reason>\"`, or ask %s by message (`hl say %s \"...\"`).",
				read, found.Task.ID, addr.Ref(agent), typed)
		} else {
			look = fmt.Sprintf("Look at it: %smessage %s (`hl say %s \"...\"`).", read, addr.Ref(agent), typed)
		}
		text := fmt.Sprintf("%s has been idle %s on %s %s%s. %s", addr.Ref(agent), timefmt.Ago(found.IdleS), on, after, more, look)
		if b.tell(t, who, agent, about, "forgotten_resolve", text, now) {
			check(db.SetCursor(t.Q, toldKey, found.HeadID))
			must(db.AddEvent(t.Q, agent, "forgotten_resolve_capped", db.KV{K: "request_id", V: found.HeadID}, db.KV{K: "idle_s", V: found.IdleS}, db.KV{K: "told", V: who}))
			t.logf("  %s: idle %s on request %d, nudge cap reached - %s told", agent, timefmt.Ago(found.IdleS), found.HeadID, who)
		}
	}
}

// heldAskPrefix + <task id> is the cursor holding the request of that task's held ask (SweepHeldTaskAfterClose) until the ask lands.
const heldAskPrefix = "held_ask_rid:"

// settleHeldAsks follows each held ask until it leaves the queue; held_asked then moves to its landing, or to when it left unlanded
// (withdrawn, closed). Queued and not yet typed, it waits while the task is the agent's doing task and is taken back once it is not, the
// task then counting as never asked (notices folded into it stay queued).
func (b *Timebox) settleHeldAsks(t *Tick) {
	for name, rid := range must(db.CursorsWithPrefix(t.Q, heldAskPrefix)) {
		tid, err := strconv.ParseInt(strings.TrimPrefix(name, heldAskPrefix), 10, 64)
		asked := fmt.Sprintf("held_asked:%d", tid)
		req := must(db.GetRequest(t.Q, rid))
		switch {
		case err != nil: // not a task id: dropped
		case req == nil:
			check(db.ClearCursor(t.Q, asked))
		case req.LandedAt.Valid:
			check(db.SetCursor(t.Q, asked, max(must(db.Cursor(t.Q, asked)), req.LandedAt.Int64)))
		case req.State != "queued":
			check(db.SetCursor(t.Q, asked, max(must(db.Cursor(t.Q, asked)), req.StateAt.Int64)))
		case req.DeliveredAt.Valid:
			continue // being typed: it lands or is owed again
		default:
			if task := must(db.GetTask(t.Q, tid)); task != nil && task.Acting == req.Target && b.Ports.TaskDoing(t.Q, task) {
				continue
			}
			if !must(db.TakeBackSay(t.Q, rid)) {
				continue
			}
			check(db.ClearCursor(t.Q, asked))
			t.logf("  %s: T%d is no longer its doing task - its held ask %d taken back", req.Target, tid, rid)
		}
		check(db.ClearCursor(t.Q, name))
	}
}

// SweepHeldTaskAfterClose: an agent whose session closed while it held a doing task that waits on nothing has no new delivery to wake it, so
// nothing would ever tell it to act. It is woken once per task with a say that asks it to do the task, hand it on, mark what blocks it or put
// the founder on it, and carries the notices waiting for it. If the session given the ask closes with nothing done on the task (no comment, no
// turn or command of its own beyond the ask's), the task goes to whom it answers to, so the tasks queued behind it move; until the ask is
// given (settleHeldAsks) the task stays. An agent that did work is asked anew at a later close.
func (b *Timebox) SweepHeldTaskAfterClose(t *Tick, now int64) {
	b.settleHeldAsks(t)
	for _, agent := range t.Host.Agents() {
		row := must(db.GetAgentState(t.Q, agent))
		if row == nil || !row.ClosedAt.Valid || row.ClosedAt.Int64 == 0 {
			continue
		}
		tid, has := must2(db.CurrentTask(t.Q, agent))
		task := must(db.GetTask(t.Q, tid))
		if !has || task == nil || task.Acting != agent || !b.Ports.TaskDoing(t.Q, task) || must(db.TaskWaits(t.Q, tid)) {
			continue
		}
		key := fmt.Sprintf("held_asked:%d", tid)
		asked := must(db.Cursor(t.Q, key))
		if asked != 0 && must(db.Cursor(t.Q, heldAskPrefix+strconv.FormatInt(tid, 10))) != 0 {
			continue // the ask is not given yet
		}
		// closed again since the ask: if the session the ask woke did something on the task, the ask is answered, and a later close asks anew
		if asked != 0 && row.ClosedAt.Int64 > asked && b.workedSince(t, agent, tid, asked) {
			check(db.ClearCursor(t.Q, key))
			asked = 0
		}
		if asked == 0 {
			text := fmt.Sprintf("You hold T%d (%s) and your session was closed.%s Do it, hand it on (`hl task handoff T%d <agent> \"<note>\"`), "+
				"mark what blocks it (`hl task edit T%d --blocked-by T<n>`), or put the founder on it if only they can decide (`hl task comment T%d add \"<the decision, and what you recommend>\" --turn human`).",
				tid, shortTitle(task.Title), behindLine(t, agent, tid), tid, tid, tid)
			rid := must(b.Ports.SayNow(t.Q, agent, text))
			check(db.SetCursor(t.Q, key, now))
			check(db.SetCursor(t.Q, heldAskPrefix+strconv.FormatInt(tid, 10), rid))
			t.logf("  %s: closed holding doing T%d - asked to act on it", agent, tid)
			continue
		}
		if row.ClosedAt.Int64 <= asked {
			continue
		}
		to := task.AnswersTo()
		if to == "" || to == agent || actor.IsPerson(to) {
			continue // a task is not handed to the founder
		}
		note := "held after being asked"
		var behind []string
		for _, o := range must(db.OpenTasksOf(t.Q, agent)) {
			if o.ID != tid {
				behind = append(behind, fmt.Sprintf("T%d", o.ID))
			}
		}
		if len(behind) > 0 {
			note += "; queue behind it: " + strings.Join(behind, ", ")
		}
		retry := fmt.Sprintf("held_handoff_try:%d", tid)
		if now-must(db.Cursor(t.Q, retry)) < HandOffRetryS {
			continue
		}
		check(db.SetCursor(t.Q, retry, now))
		if err := b.Ports.HandOffHeld(t.Q, tid, to, note); err != nil {
			t.logf("  %s: T%d held after being asked, handing it to %s failed: %v", agent, tid, to, err)
			continue
		}
		t.logf("  %s: still holding T%d after being asked - handed to %s", agent, tid, to)
	}
}

// workedSince: the agent did something on the task since the stamp - a comment, or beyond the ask's own turn (one prompt, one stop) any turn
// or command of its own.
func (b *Timebox) workedSince(t *Tick, agent string, tid, since int64) bool {
	if must(db.CommentCountBy(t.Q, tid, agent, float64(since))) > 0 {
		return true
	}
	return must(db.ActedSince(t.Q, agent, since))
}

// Sweep runs the notices in order. Each one's failure stops the rest and is returned.
func (b *Timebox) Sweep(t *Tick, now int64) error {
	return guard(func() {
		b.SweepTaskTimeouts(t, now)
		b.SweepQueuedBlockers(t, now)
		b.SweepHeldTaskAfterClose(t, now)
		b.SweepStaleBackground(t, now)
		b.SweepForgottenBackground(t, now)
		b.SweepBackgroundCheck(t, now)
		b.SweepForgottenResolveCapped(t, now)
	})
}
