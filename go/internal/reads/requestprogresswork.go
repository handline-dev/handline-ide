package reads

import (
	"encoding/json"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

type requestProgressInputs struct {
	env    *Env
	board  *board
	facts  *taskFacts
	states map[string]*db.AgentState
	stored map[string]json.RawMessage
	pause  *db.Pause
	open   map[int64]row
	stops  map[string]requestStop
	paused map[string]map[int64]bool
}

func (in requestProgressInputs) stop(task row) (requestStop, error) {
	owner := requestAgent(task)
	stop, found := in.stops[owner]
	if !found {
		reason, since := in.env.requestStop(owner, in.states[owner], in.stored[owner])
		stop = requestStop{reason: reason, since: since}
		in.stops[owner] = stop
	}
	if stop.reason == "" && (in.env.Delivery == nil || !in.env.Delivery.MidTurn(owner)) {
		_, since, gaveUp, err := db.StoppedOn(in.env.DB, task.i("id"), owner)
		if err != nil {
			return requestStop{}, err
		}
		if gaveUp {
			return requestStop{reason: "stopped", since: since}, nil
		}
	}
	if stop.reason != "" || in.pause == nil {
		return stop, nil
	}
	held, found := in.paused[owner]
	if !found {
		ids, err := db.PauseHeldTasks(in.env.DB, owner, time.Now())
		if err != nil {
			return requestStop{}, err
		}
		held = map[int64]bool{}
		for _, id := range ids {
			held[id] = true
		}
		in.paused[owner] = held
	}
	if held[task.i("id")] {
		return requestStop{reason: "paused", since: in.pause.Since}, nil
	}
	return stop, nil
}

func (in requestProgressInputs) add(progress *requestProgress, task row) error {
	state := in.board.state(task)
	progress.work++
	waiting, since := waitingOf(task, state, in.facts.waits[task.i("id")], in.facts.holds[task.i("id")], in.facts)
	item := map[string]any{"task": task.i("id"), "title": oneline(task.str("title")), "agent": requestAgent(task)}
	stop, err := in.stop(task)
	if err != nil {
		return err
	}
	if stop.reason != "" {
		progress.stopped = append(progress.stopped, map[string]any{"task": task.i("id"), "title": item["title"], "agent": item["agent"], "reason": stop.reason})
		progress.times[task.i("id")] = stop.since
	}
	switch {
	case in.facts.asked[task.i("id")] != 0:
		progress.set("your_turn", in.facts.asked[task.i("id")])
	case stop.reason != "":
		progress.set("stopped", stop.since)
	case waiting == nil && actingOf(task) == requestAgent(task) && in.board.current[requestAgent(task)] == task.i("id") && sessionOpen(in.states[requestAgent(task)]):
		progress.running = append(progress.running, item)
		progress.times[task.i("id")] = task.i("delivered_at")
		progress.set("running", task.i("delivered_at"))
	case progress.next == nil || progress.nextBlocked && !in.blockedByOwnWork(task):
		in.next(progress, task, since)
	}
	return nil
}

func sessionOpen(state *db.AgentState) bool {
	return state != nil && state.Terminal.String != "" && (!state.ClosedAt.Valid || state.ClosedAt.Int64 == 0)
}

func (in requestProgressInputs) next(progress *requestProgress, task row, since int64) {
	progress.nextBlocked = in.blockedByOwnWork(task)
	progress.next = map[string]any{"task": task.i("id"), "title": oneline(task.str("title")), "agent": nil, "behind": nil}
	for _, wait := range in.facts.waits[task.i("id")] {
		blocked := in.open[wait.i("task")]
		if wait.i("open") == 1 && blocked != nil && blocked.i("request") != task.i("request") && actor.KindOf(actingOf(blocked)) == actor.Agent {
			progress.next["agent"], progress.next["behind"] = actingOf(blocked), "other_request"
			break
		}
	}
	if progress.next["agent"] == nil && in.board.busy(task) != "" {
		progress.next["agent"], progress.next["behind"] = requestAgent(task), "other_work"
	}
	if progress.state == "up_next" {
		progress.since = task.i("queued_at")
		if since != 0 {
			progress.since = since
		}
	}
}

func (in requestProgressInputs) blockedByOwnWork(task row) bool {
	for _, wait := range in.facts.waits[task.i("id")] {
		blocked := in.open[wait.i("task")]
		if wait.i("open") == 1 && blocked != nil && blocked.i("request") == task.i("request") {
			return true
		}
	}
	return false
}
