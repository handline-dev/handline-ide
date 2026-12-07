package agentview

import (
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/scheduler/pause"
)

// Wall is what holds back a wake that is due: the account it would wake on is at a usage limit, or paused, or its workspace is full (Slot).
type Wall struct {
	Text string
	// Reset is when the walled window rolls over, unix seconds; 0 for a slot or when it is not known.
	Reset int64
	Slot  bool
}

// status is the view's x-status, from the wire word and its detail and the facts they were made from.
func (e *Env) status(agent string, row *db.AgentState, state, detail string, handoff any, now int64) status.Status {
	var since int64
	if row != nil {
		since = row.Updated
	}
	at := func(st, reason, text string) status.Status {
		return status.Status{State: st, Reason: reason, Text: text, Since: since}
	}
	loadHeld := func() string {
		if e.LoadHeld == nil {
			return ""
		}
		return e.LoadHeld(agent)
	}
	// held is the status of work the load holds, or the founder's pause or no machine On that can take it (reason paused, until when it
	// ends by itself): a machine switched On lets the latter go at once.
	held := func(why string) status.Status {
		if pause.HoldsAll(why) {
			return at(status.Waiting, status.Paused, why)
		}
		if !pause.IsPaused(why) {
			return at(status.Waiting, status.Load, why)
		}
		s := at(status.Waiting, status.Paused, why)
		if p, _ := pause.Get(e.Q, time.Unix(now, 0)); p != nil {
			s.Until = p.Until
		}
		s.Tasks = must(db.PauseHeldTasks(e.Q, agent, time.Unix(now, 0)))
		return s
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
	if row != nil && e.Walled != nil {
		if w := e.Walled(agent, row); w != nil {
			if why := loadHeld(); why != "" { // the wake asks the load before an account
				return held(why)
			}
			if w.Slot {
				return at(status.Stopped, status.Full, w.Text)
			}
			s := at(status.Stopped, status.Wall, w.Text)
			s.Until = w.Reset
			return s
		}
	}
	switch state {
	case "parked":
		if detail == states.MovingMark {
			return at(status.Waiting, status.Move, "moving to another account")
		}
		s := at(status.Waiting, status.Clock, "wakes at "+timefmt.Stamp(row.WakeAt.Int64, timefmt.Clock))
		if row.WakeAt.Int64 <= now {
			if why := loadHeld(); why != "" {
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
		if why := loadHeld(); why != "" {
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
	if why := pause.Why(e.Q, time.Unix(now, 0)); why != "" && len(must(db.PauseHeldTasks(e.Q, agent, time.Unix(now, 0)))) > 0 {
		return held(why)
	}
	if tasks := e.waitsOn(agent); len(tasks) > 0 {
		s := at(status.Waiting, status.Task, detail)
		s.Tasks = tasks
		return s
	}
	return at(status.Idle, status.None, "idle")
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

// waitsOn is the open tasks the agent's current task waits on: its child, else its blockers.
func (e *Env) waitsOn(agent string) []int64 {
	tid, ok := must2(db.CurrentTask(e.Q, agent))
	if !ok {
		return nil
	}
	if child := must(db.ChildBlockerOf(e.Q, tid)); child != nil {
		return []int64{child.ID}
	}
	var out []int64
	for _, b := range must(db.TaskBlockers(e.Q, tid)) {
		out = append(out, b.ID)
	}
	return out
}

// with is a line and what it is about, when something is.
func with(line, about string) string {
	if about == "" {
		return line
	}
	return line + ": " + about
}
