package agentview

import (
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/scheduler/pause"
)

// status is the view's x-status, from the wire word and its detail and the facts they were made from.
func (e *Env) status(holdsOf func(string, *db.AgentState) hold.List, wait *LimitWait, agent string, row *db.AgentState, state, detail string, handoff any, now int64) status.Status {
	var since int64
	if row != nil {
		since = row.Updated
	}
	at := func(st, reason, text string) status.Status {
		return status.Status{State: st, Reason: reason, Text: text, Since: since}
	}
	var all hold.List // every reason that holds agent, read once for this status
	read := false
	holds := func() hold.List {
		if !read && holdsOf != nil {
			all, read = holdsOf(agent, row), true
		}
		return all
	}
	// loadHeld is the reasons that hold a start; full the reason a wake that is due waits on a slot.
	loadHeld := func() hold.List { return holds().Without(hold.UsageWall, hold.SlotFull, hold.BlockedBy) }
	full := func() (hold.Reason, bool) {
		for _, r := range holds() {
			if r.Kind == hold.SlotFull {
				return r, true
			}
		}
		return hold.Reason{}, false
	}
	// held is the status of work the load holds, or the founder's pause or no machine On that can take it (reason paused, until when it
	// ends by itself): a machine back online lets the latter go at once.
	held := func(why hold.List) status.Status {
		first := why.First()
		withStandby := func(s status.Status) status.Status {
			s.Standby = first.Standby
			return s
		}
		switch {
		case first.Kind == hold.DevicesStandby, first.Kind == hold.DevicesClosed, first.Kind == hold.DevicesBusy:
			s := at(status.Waiting, string(first.Kind), first.Text())
			s.Tasks = e.loadHeldTasks(agent, includeInitialClaim)
			return withStandby(s)
		case first.HoldsAll():
			return withStandby(at(status.Waiting, status.Paused, first.Text()))
		case !first.IsPause():
			s := at(status.Waiting, status.Load, first.Text())
			s.Tasks = e.loadHeldTasks(agent, movedClaimsOnly)
			return withStandby(s)
		}
		s := at(status.Waiting, status.Paused, first.Text())
		s.Until = first.Until
		s.Tasks = must(db.PauseHeldTasks(e.Q, agent, time.Unix(now, 0)))
		return s
	}
	if st, ok := busyStatus(row, state, detail); ok {
		st.Since = since
		return st
	}
	w, slot := full()
	if row != nil && (wait != nil || slot) {
		if why := loadHeld(); len(why) > 0 { // the wake asks the load before an account
			return held(why)
		}
		if wait == nil {
			return at(status.Stopped, status.Full, w.Text())
		}
		s := at(status.Stopped, status.Wall, wait.Text)
		s.Until = wait.Until
		return s
	}
	switch state {
	case "parked":
		if detail == states.MovingMark {
			return at(status.Waiting, status.Move, "moving to another account")
		}
		s := at(status.Waiting, status.Clock, "wakes at "+timefmt.Stamp(row.WakeAt.Int64, timefmt.Clock))
		if row.WakeAt.Int64 <= now {
			if why := loadHeld(); len(why) > 0 {
				return held(why)
			}
			s.Text = "due to wake now"
		}
		s.Until = row.WakeAt.Int64
		return s
	case "queued":
		if note := must(e.RestartRetryNote(agent, row)); note != "" {
			return at(status.Preparing, status.Retry, note)
		}
		if h, ok := handoff.(map[string]any); ok && h["phase"] == "starting" {
			return at(status.Preparing, status.Restart, "Restarting in a moment")
		}
		if why := loadHeld(); len(why) > 0 {
			return held(why)
		}
		return at(status.Preparing, status.Work, "Starting in a moment")
	case "no_terminal":
		return at(status.Off, status.None, "no terminal")
	}
	if row != nil && must(e.HasBackgroundWork(e.Q, agent)) { // owes nothing (backgroundWord): it takes work
		return at(status.Idle, status.Background, detail)
	}
	// At its prompt with tasks the pause holds: the load gate asks only before a start, so nothing above saw them.
	if why := pause.Held(e.Q, time.Unix(now, 0)); !why.None() && len(must(db.PauseHeldTasks(e.Q, agent, time.Unix(now, 0)))) > 0 {
		return held(hold.List{why})
	}
	for _, r := range holds() {
		if r.Kind == hold.BlockedBy {
			s := at(status.Waiting, status.Task, detail)
			s.Tasks = r.Blockers
			return s
		}
	}
	return at(status.Idle, status.None, "idle")
}

const includeInitialClaim = true
const movedClaimsOnly = false

func (e *Env) loadHeldTasks(agent string, includeInitial bool) []int64 {
	tasks := must(db.LoadHeldTasks(e.Q, agent))
	id, ok, err := db.CurrentTask(e.Q, agent)
	if err != nil {
		panic(err)
	}
	if !ok {
		return tasks
	}
	task := must(db.GetTask(e.Q, id))
	if task == nil || task.Ended() || task.Owner != agent || task.Acting != agent || must(db.TaskWaits(e.Q, id)) {
		return tasks
	}
	needsStart := must(workrefs.NeedsStart(e.Q, id))
	if includeInitial && task.QueuedBy.String != "" {
		needsStart = must(workrefs.Unstarted(e.Q, id, task.Claim))
	}
	if !needsStart {
		return tasks
	}
	for _, existing := range tasks {
		if existing == id {
			return tasks
		}
	}
	stamp := must(db.TaskQueueTime(e.Q, id, agent))
	for index, existing := range tasks {
		if stamp <= must(db.TaskQueueTime(e.Q, existing, agent)) {
			return append(append(tasks[:index:index], id), tasks[index:]...)
		}
	}
	return append(tasks, id)
}

// busyStatus is the status of a state no hold changes, without its since; ok false for any other.
func busyStatus(row *db.AgentState, state, detail string) (status.Status, bool) {
	at := func(st, reason, text string) (status.Status, bool) {
		return status.Status{State: st, Reason: reason, Text: text}, true
	}
	switch state {
	case "running":
		if row != nil && row.State == states.Handoff {
			return at(status.Running, status.Handoff, "handing off to a new session")
		}
		if detail != "" { // backgroundWord: at its prompt with background work, owing something
			return at(status.Running, status.Background, "waiting for "+detail)
		}
		return at(status.Running, status.Turn, "working")
	case "starting":
		if detail == makingDetail {
			return at(status.Starting, status.Launch, "Making its worktree")
		}
		return at(status.Starting, status.Launch, "Starting")
	case "waiting":
		return at(status.Waiting, status.You, with("needs you", detail))
	case "stalled":
		return at(status.Stopped, status.Stalled, with("stalled until someone unstalls it", detail))
	}
	return status.Status{}, false
}

// away puts st on the agent's session machine while it is offline, and says whether it is: nothing it said before then is known now.
func (e *Env) away(agent string, st *status.Status) bool {
	if e.Away == nil {
		return false
	}
	machine, since := e.Away(agent)
	if machine == "" {
		return false
	}
	*st = status.Status{State: status.Waiting, Reason: status.Paused, Text: machine + " is offline since " + timefmt.Stamp(since, timefmt.Clock),
		Since: since}
	return true
}

// BlockedBy is the hold of the open tasks the agent's current task waits on: its child, else its blockers; none when it waits on none.
func BlockedBy(q db.Q, agent string) (hold.List, error) {
	tid, ok, err := db.CurrentTask(q, agent)
	if err != nil || !ok {
		return nil, err
	}
	child, err := db.ChildBlockerOf(q, tid)
	if err != nil {
		return nil, err
	}
	var blockers []int64
	if child != nil {
		blockers = []int64{child.ID}
	} else {
		rows, err := db.TaskBlockers(q, tid)
		if err != nil {
			return nil, err
		}
		for _, b := range rows {
			blockers = append(blockers, b.ID)
		}
	}
	if len(blockers) == 0 {
		return nil, nil
	}
	return hold.List{{Kind: hold.BlockedBy, Blockers: blockers}}, nil
}

// with is a line and what it is about, when something is.
func with(line, about string) string {
	if about == "" {
		return line
	}
	return line + ": " + about
}
