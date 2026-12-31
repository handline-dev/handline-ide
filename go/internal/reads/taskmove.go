package reads

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/kit/sqltext"
)

// TaskMoveActionsSQL is the latest visible task move per task, for the task change detector.
const TaskMoveActionsSQL sqltext.SQL = "SELECT CAST(substr(a.subject, 2) AS INTEGER), a.id, a.state, a.stage, a.said, a.ended_at FROM actions a " +
	"WHERE a.kind = 'task_move' AND a.dismissed_at IS NULL AND a.id = (SELECT MAX(b.id) FROM actions b " +
	"WHERE b.kind = a.kind AND b.subject = a.subject AND b.dismissed_at IS NULL)"

// withDeviceMove puts on an agent's row the newest move of its device, so a change of it sends the row and agent.places is read again.
func (e *Env) withDeviceMove(row map[string]any, agent string) error {
	task, _, err := db.CurrentTask(e.DB, agent)
	if err != nil {
		return err
	}
	last, found, err := taskmove.DeviceMove(e.DB, agent, task)
	if err != nil || !found {
		return err
	}
	row["device_move"] = last.Listed()
	return nil
}
