package supervisor

import (
	"context"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// clearObsoleteReminder withdraws an undelivered reminder when the task is no longer the agent's current work.
func (e *Env) clearObsoleteReminder(q db.Q, agent string) {
	ridKey, headKey, taskKey, countedKey := "stopped_reminder:"+agent, "stopped_reminder_head:"+agent, "stopped_reminder_task:"+agent, "stopped_reminder_counted:"+agent
	eventKey, noteKey := "stopped_reminder_event:"+agent, "stopped_reminder_note:"+agent
	rid := must(db.Cursor(q, ridKey))
	if rid == 0 {
		return
	}
	tid := must(db.Cursor(q, taskKey))
	task := must(db.GetTask(q, tid))
	current, held := ok2(db.CurrentTask(q, agent))
	waits := task != nil && must(db.TaskWaits(q, tid))
	if task != nil && !waits {
		waits = taskAsksPending(q, agent, tid, must(db.Cursor(q, headKey)))
	}
	if task != nil && held && tid == current && task.Acting == agent && !task.Ended() && !waits {
		return
	}
	if request := must(db.GetRequest(q, rid)); request != nil && !request.DeliveredAt.Valid {
		must(db.TakeBackSay(q, rid))
	}
	for _, key := range []string{ridKey, headKey, taskKey, countedKey, eventKey, noteKey} {
		check(db.ClearCursor(q, key))
	}
}

// settleStoppedReminder follows the last reminder until it lands, then keeps it
// until its turn ends so a usage-limit refusal can take its count back.
func (e *Env) settleStoppedReminder(q db.Q, agent string, task *StoppedTask) bool {
	ridKey, headKey, taskKey, countedKey := "stopped_reminder:"+agent, "stopped_reminder_head:"+agent, "stopped_reminder_task:"+agent, "stopped_reminder_counted:"+agent
	eventKey, noteKey := "stopped_reminder_event:"+agent, "stopped_reminder_note:"+agent
	rid := must(db.Cursor(q, ridKey))
	if rid == 0 {
		return false
	}
	head := must(db.Cursor(q, headKey))
	request := must(db.GetRequest(q, rid))
	counted := must(db.Cursor(q, countedKey)) != 0
	chase := db.NudgeChase(agent, task.Task.ID, head)
	if head != stoppedDeliveryID(task) || request == nil || request.State != "queued" && !request.LandedAt.Valid {
		if request != nil && !request.DeliveredAt.Valid {
			must(db.TakeBackSay(q, rid))
		}
		for _, key := range []string{ridKey, headKey, taskKey, countedKey, eventKey, noteKey} {
			check(db.ClearCursor(q, key))
		}
		return false
	}
	if !request.LandedAt.Valid {
		return true
	}
	landed := request.LandedAt.Int64
	if request.TypedAt.Valid {
		landed = min(landed, request.TypedAt.Int64)
	}
	if must(db.LimitStopSince(q, agent, landed)) {
		if counted {
			check(db.UncountTry(q, chase))
		}
		for _, key := range []string{ridKey, headKey, taskKey, countedKey, eventKey, noteKey} {
			check(db.ClearCursor(q, key))
		}
		return false
	}
	if !counted {
		mark := must(db.TaskMark(q, task.Task.ID))
		if mark.Event == must(db.Cursor(q, eventKey)) && mark.Note == must(db.Cursor(q, noteKey)) {
			_, _, err := db.CountTry(q, chase, "it has been idle on it", landed)
			check(err)
			check(db.SetCursor(q, countedKey, 1))
		}
	}
	if task.Since <= landed {
		return true
	}
	for _, key := range []string{ridKey, headKey, taskKey, countedKey, eventKey, noteKey} {
		check(db.ClearCursor(q, key))
	}
	return false
}

func stoppedDeliveryID(task *StoppedTask) int64 {
	if task.Delivery == nil {
		return 0
	}
	return task.Delivery.ID
}

// NudgeStoppedTask reminds a stopped holder once per idle spell, including a closed session.
func (e *Env) NudgeStoppedTask(q db.Q, agent string, now int64) (sent bool, err error) {
	defer Catch(&err)
	task, err := e.StoppedOnTask(q, agent, now)
	check(err)
	pending := must(db.Cursor(q, "stopped_reminder:"+agent))
	if pending == 0 && (task == nil || now-task.Since < NudgeAfterS) {
		return false, nil
	}
	tx, err := e.DB.BeginTx(context.Background(), nil)
	check(err)
	defer func() { _ = tx.Rollback() }()
	check(db.LockCursor(tx, "stopped_reminder:"+agent))
	e.clearObsoleteReminder(tx, agent)
	task, err = e.StoppedOnTask(tx, agent, now)
	check(err)
	if task == nil || e.settleStoppedReminder(tx, agent, task) || now-task.Since < NudgeAfterS {
		check(tx.Commit())
		return false, nil
	}
	head := stoppedDeliveryID(task)
	chase := db.NudgeChase(agent, task.Task.ID, head)
	if tries := must(db.TriesOf(tx, chase)); tries.N >= 3 || tries.At >= task.Since {
		check(tx.Commit())
		return false, nil
	}
	name := task.Task.Title
	if task.Delivery != nil {
		name = task.Delivery.Name(tx)
	}
	text := fmt.Sprintf("T%d (%s) is still yours. Do it, hand it on (`hl task handoff T%d ...`) or finish it (`hl task done T%d`). If it waits, record what blocks it.",
		task.Task.ID, name, task.Task.ID, task.Task.ID)
	mark := must(db.TaskMark(tx, task.Task.ID))
	target := must(paths.Reaches(tx, agent))
	rid := e.queueSay(tx, target, text)
	check(db.SetCursor(tx, "stopped_reminder:"+agent, rid))
	check(db.SetCursor(tx, "stopped_reminder_head:"+agent, head))
	check(db.SetCursor(tx, "stopped_reminder_task:"+agent, task.Task.ID))
	check(db.SetCursor(tx, "stopped_reminder_event:"+agent, mark.Event))
	check(db.SetCursor(tx, "stopped_reminder_note:"+agent, mark.Note))
	check(tx.Commit())
	e.Push(e.DB, target, rid)
	return true, nil
}
