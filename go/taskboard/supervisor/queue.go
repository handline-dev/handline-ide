package supervisor

import (
	"fmt"
	"sort"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
)

// A queued task nobody has been sent is delivered as soon as its owner is free.
//
// Delivering the next task is done at the edges (AdvanceCurrentTask after a done, a close, an unblock, a queue); an edge that finds the owner
// busy, or that never fires, leaves the task waiting for good. This reads the same picker as a level every tick, so a waiting task reaches its
// owner whatever happened to the edge.

// QueueRetryS: a delivery that landed nothing (every candidate refused) is tried again after this long. One that landed is not throttled.
const QueueRetryS = 60

// SweepTaskQueue is the per-tick pass that gets each free owner its waiting queued task.
func (e *Env) SweepTaskQueue(now int64) (err error) {
	defer Catch(&err)
	q := db.Q(e.DB)
	if _, err := e.ReleaseEndedBlockers(); err != nil {
		return err
	}
	set := map[string]bool{}
	for _, t := range must(db.OpenTasks(q)) {
		if t.QueuedBy.Valid && t.QueuedBy.String != "" && t.DoneEvidence.String == "" && !actor.IsPerson(t.Acting) {
			set[t.Acting] = true
		}
	}
	owners := make([]string, 0, len(set))
	for o := range set {
		owners = append(owners, o)
	}
	sort.Strings(owners)
	for _, agent := range owners {
		if must(db.CurrentTaskStillAsking(q, agent)) {
			e.hireTemps(q, agent, now)
			e.moveOffWaiting(q, agent, now)
			continue
		}
		if len(must(db.WaitingTasks(q, agent))) == 0 {
			continue
		}
		if e.seatsBusyWaiting(q, agent) {
			e.hireTemps(q, agent, now)
		}
		key := "taskqueue:" + agent
		if now-must(db.Cursor(q, key)) < QueueRetryS {
			continue
		}
		changed, _, aerr := e.AdvanceCurrentTask(q, agent)
		if aerr != nil {
			return aerr
		}
		if changed {
			e.Push(q, agent, 0)
			e.log("  %s: a queued task was waiting and it is free - delivered", agent)
		} else {
			check(db.SetCursor(q, key, now))
		}
	}
	return nil
}

// moveOffWaiting gives an idle agent with an overdue, unanswered current task its next one that has not run over too (two that had were
// swapped every tick), or pings the holder once per overrun notice.
func (e *Env) moveOffWaiting(q db.Q, agent string, now int64) {
	tid, ok := ok2(db.CurrentTask(q, agent))
	cur := must(db.GetTask(q, tid))
	if !ok || cur == nil || cur.Ended() {
		return
	}
	if personChoseCurrent(q, agent) {
		return
	}
	if row := stateOf(q, agent); row == nil || (row.State != states.Idle && row.State != states.Queued) {
		return
	}
	if e.SubagentWait(agent, now) != "" { // it is still at its current task
		return
	}
	if !must(db.Overdue(q, cur, now)) {
		return
	}
	why := "past its timeout, unanswered"
	for _, w := range must(db.WaitingTasks(q, agent)) {
		if w.Task.ID != cur.ID && !must(db.RanOver(q, w.Task, now)) && e.makeCurrent(q, agent, w, nil) {
			e.typeSay(q, agent, fmt.Sprintf("T%d is %s, so T%d (%s) is yours now: start it.", cur.ID, why, w.Task.ID, textsafe.Oneline(w.Task.Title)), db.News("next task while current waits"))
			e.Push(q, agent, 0)
			e.log("  %s: T%d is %s - delivered T%d", agent, cur.ID, why, w.Task.ID)
			return
		}
	}
	if key, told := fmt.Sprintf("overdue_ping:%d", cur.ID), must(db.TimeoutNotices(q, cur.ID)).LastID; must(db.Cursor(q, key)) != told {
		check(db.SetCursor(q, key, told))
		permit, ok, err := e.Try(q, db.Chase{Task: cur.ID, Agent: agent, Cause: "overdue_idle"}, "it is past its timeout and nothing was done on it", now)
		check(err)
		if !ok {
			return
		}
		e.typeSay(q, agent, fmt.Sprintf("T%d (%s) is %s. Do it, hand it on (`hl task handoff T%d <agent> \"<note>\"`), mark what blocks it (`hl task edit T%d --blocked-by T<n>`), "+
			"or put the owner on it if only they can decide (`hl task comment T%d add \"<the decision, and what you recommend>\" --turn human`).", cur.ID, textsafe.Oneline(cur.Title), why, cur.ID, cur.ID, cur.ID), permit)
	}
}

// HireRetryS is how long after a hire that did not happen the next is tried for the same agent.
const HireRetryS = 60

// hireTemps gives the first task waiting for agent while it is at work on another, or while a seat of it still holds a task, to a seat
// of it (Ports.Temps), so neither waits for the other and agent's turn is told nothing; the next waits until that seat's session is up, so
// each hire meets the limits on its own. A task that stays agent's (ownTask) is not hired for, nor any of its workspace's land_by agent:
// landing is serial, and a second lander only races the first onto the same branch.
func (e *Env) hireTemps(q db.Q, agent string, now int64) {
	if e.Temps == nil {
		return
	}
	if !e.AtWork(agent) && !e.seatsBusyWaiting(q, agent) && !personChoseCurrent(q, agent) {
		return
	}
	key := "temps:hire:" + agent
	if now-must(db.Cursor(q, key)) < HireRetryS || e.Temps.Waiting(agent) || landsFor(q, agent) {
		return
	}
	cur, _ := ok2(db.CurrentTask(q, agent))
	for _, w := range must(db.WaitingTasks(q, agent)) {
		t := w.Task
		if t.ID == cur || ownTask(q, t, agent) {
			continue
		}
		note := team.TempInstructions(agent)
		if brief := briefOf(q, t); brief != t.Title {
			note += "\n\n" + brief
		}
		temp := e.Temps.Hire(agent, t.ID, note)
		if temp == "" {
			check(db.SetCursor(q, key, now))
			return
		}
		e.log("  %s: busy, so T%d went to its seat %s", agent, t.ID, temp)
		return
	}
}

// personChoseCurrent keeps an unblocked task on the machine its person chose.
func personChoseCurrent(q db.Q, agent string) bool {
	tid, held := ok2(db.CurrentTask(q, agent))
	if !held {
		return false
	}
	task := must(db.GetTask(q, tid))
	if task == nil || task.Ended() || must(db.TaskWaits(q, tid)) {
		return false
	}
	if task.DeviceBy.String != "" {
		return true
	}
	pick := must(team.AgentDevicePick(q, agent))
	return pick != "" && task.Device.String == pick && !must(db.TaskDeviceAuto(q, tid))
}

// landsFor is whether agent is one of the land_by agents of its workspace.
func landsFor(q db.Q, agent string) bool {
	rules, _, err := team.AgentRules(q, agent)
	check(err)
	for _, r := range rules {
		if r.Key == team.RuleLandBy {
			who, _ := r.Value.(string)
			return team.Lands(who, agent)
		}
	}
	return false
}

// ownTask is whether task t, waiting for agent, stays agent's even while a seat of it works: one it queued for itself, was already sent, or
// has a turn on (it acts on it but does not own it).
func ownTask(q db.Q, t *db.Task, agent string) bool {
	if t.Owner != agent || t.QueuedBy.String == agent || must(db.BegunBy(q, t.ID, agent)) || must(db.DeliveredTo(q, t.ID, agent)) {
		return true
	}
	for _, request := range must(db.TaskRequests(q, t.ID)) {
		if request.Target == agent && request.Kind.String == "task" && db.Asks(request) {
			origin := must(paths.HiredFrom(q, request.Requester))
			if origin == agent {
				return true
			}
		}
	}
	return false
}

// seatsBusy is whether a seat of agent holds an open task and another could start (Ports.Temps.Placement): then agent only coordinates, and
// takes no new task itself but its own (ownTask). Never for a land_by agent, which takes every task itself (hireTemps).
func (e *Env) seatsBusyFor(q db.Q, agent string, task int64) bool {
	if e.Temps == nil || landsFor(q, agent) {
		return false
	}
	p := e.Temps.PlacementFor(agent, task)
	return p.Auto && p.Seated && p.Room
}

func (e *Env) seatsBusyWaiting(q db.Q, agent string) bool {
	for _, waiting := range must(db.WaitingTasks(q, agent)) {
		if !ownTask(q, waiting.Task, agent) && e.seatsBusyFor(q, agent, waiting.Task.ID) {
			return true
		}
	}
	return false
}
