package supervisor

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/hold"
)

// StoppedTask describes the current task and when its holder last had work to do.
type StoppedTask struct {
	Task     *db.Task
	Delivery *db.Request
	Since    int64
}

// StoppedOnTask returns nil when the agent can still be working or is waiting.
func (e *Env) StoppedOnTask(q db.Q, agent string, now int64) (stopped *StoppedTask, err error) {
	defer Catch(&err)
	row := stateOf(q, agent)
	if row == nil || row.State == states.Stalled || row.State == states.Parked || row.State == states.Handoff || row.StopNeeded() || e.Waits.AtLimit(q, agent) || e.liveHold(agent).Kind == hold.DeviceOffline {
		return nil, nil
	}
	if end := must(sessionstate.CurrentEnd(q, agent)); end != nil && !end.OnlyNamesAccount() {
		return nil, nil
	}
	if why, _ := e.Stuck.DeliveryBlock(q, agent); why != "" || e.Waits.WaitingOnPrompt(q, row) {
		return nil, nil
	}
	if !row.Closed() && (row.State != states.Idle && row.State != states.Queued || e.midTurn(agent)) {
		return nil, nil
	}
	if e.SubagentsRunning(agent, now) > 0 || e.hasBackgroundWork(q, agent) && !e.bgStale(q, agent, now) {
		return nil, nil
	}
	tid, has := ok2(db.CurrentTask(q, agent))
	if !has {
		return nil, nil
	}
	task := must(db.GetTask(q, tid))
	if task == nil || task.Ended() || task.Acting != agent || must(db.TaskWaits(q, tid)) || !must(db.ReadsDoing(q, tid)) {
		return nil, nil
	}
	delivery := must(db.LiveDelivery(q, tid, agent))
	if delivery != nil {
		if !delivery.DeliveredAt.Valid || e.headTaskBlocked(q, agent, delivery) {
			return nil, nil
		}
	} else {
		if !must(db.Begun(q, tid)) {
			return nil, nil
		}
		if taskAsksPending(q, agent, tid, 0) {
			return nil, nil
		}
	}
	since, _ := e.idleSince(q, agent)
	if delivery != nil {
		since = max(since, delivery.DeliveredAt.Int64)
	}
	return &StoppedTask{Task: task, Delivery: delivery, Since: since}, nil
}

func taskAsksPending(q db.Q, agent string, tid, head int64) bool {
	for _, request := range must(db.TaskRequests(q, tid)) {
		if request.Requester == agent && request.ID != head && request.State == "queued" {
			return true
		}
	}
	return false
}
