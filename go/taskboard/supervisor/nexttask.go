package supervisor

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/textsafe"
)

// ReserveNext chooses the next task in the finish transaction and defers its telling until commit.
func (e *Env) ReserveNext(tx *sql.Tx, agent string) (string, func(), error) {
	var later []func()
	_, _, selected, err := e.advanceCurrentTask(tx, agent, &later)
	if err != nil {
		return "", nil, err
	}
	line := alreadyDelivered(agent, selected)
	if line != "" {
		if err := db.SetCursor(tx, "notify:"+agent, selected.Req.ID); err != nil {
			return "", nil, err
		}
	}
	return line, func() {
		for _, tell := range later {
			tell()
		}
	}, nil
}

func alreadyDelivered(agent string, w *db.WaitingTask) string {
	if w == nil || w.Req == nil || w.Req.Target != agent || !w.Req.DeliveredAt.Valid || w.Req.DeliveredAt.Int64 == 0 {
		return ""
	}
	return nextTaskLine(w.Task)
}

func nextTaskLine(task *db.Task) string {
	return fmt.Sprintf("T%d (%s) is yours now and was already given to you: start it.", task.ID, textsafe.Oneline(task.Title))
}

// DeliveredCurrentLine names current work already given to a previous session, unless its new prompt carries that task itself.
func DeliveredCurrentLine(q db.Q, agent string, prompting int64) (string, error) {
	tid, held, err := db.CurrentTask(q, agent)
	if err != nil || !held {
		return "", err
	}
	task, err := db.GetTask(q, tid)
	if err != nil || task == nil || task.Ended() || task.Acting != agent {
		return "", err
	}
	waits, err := db.TaskWaits(q, tid)
	if err != nil || waits {
		return "", err
	}
	requests, err := db.TaskRequests(q, tid)
	if err != nil {
		return "", err
	}
	delivered := false
	for _, request := range requests {
		if request.ID == prompting {
			if request.Kind.String == "task" {
				return "", nil
			}
			reminder, err := db.TaskResumeNotice(q, tid, prompting)
			if err != nil || reminder {
				return "", err
			}
		}
		if request.Target == agent && request.Kind.String == "task" && db.Asks(request) && request.DeliveredAt.Valid && request.DeliveredAt.Int64 != 0 {
			delivered = true
		}
	}
	if delivered {
		return nextTaskLine(task), nil
	}
	return "", nil
}

func (e *Env) tellAlreadyDelivered(q db.Q, agent string, w *db.WaitingTask) {
	if line := alreadyDelivered(agent, w); line != "" {
		check(db.SetCursor(q, "notify:"+agent, w.Req.ID))
		rid := e.queueSay(q, agent, line)
		check(db.LinkRequest(q, w.Task.ID, rid))
		must(db.AddEvent(q, agent, "task_resume_notice", db.KV{K: "task_id", V: w.Task.ID}, db.KV{K: "request_id", V: rid}))
		e.Push(q, agent, rid)
	}
}

// advanceAfterFinish tells an agent when another caller finished its previous task.
func (e *Env) advanceAfterFinish(q db.Q, agent string) {
	changed, _, selected, err := e.advanceCurrentTask(q, agent, nil)
	if err != nil {
		e.log("  moving %s on after a finish failed: %v", agent, err)
		return
	}
	line := alreadyDelivered(agent, selected)
	if line != "" {
		check(db.SetCursor(q, "notify:"+agent, selected.Req.ID))
	}
	if changed {
		e.Push(q, agent, 0)
	}
	if line == "" {
		return
	}
	e.tellAlreadyDelivered(q, agent, selected)
}
