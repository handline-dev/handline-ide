package reads

import "github.com/handline/handline/go/kit/sqltext"

// TaskMoveActionsSQL is the latest visible task move per task, for the task change detector.
const TaskMoveActionsSQL sqltext.SQL = "SELECT CAST(substr(a.subject, 2) AS INTEGER), a.id, a.state, a.stage, a.said, a.ended_at FROM actions a " +
	"WHERE a.kind = 'task_move' AND a.dismissed_at IS NULL AND a.id = (SELECT MAX(b.id) FROM actions b " +
	"WHERE b.kind = a.kind AND b.subject = a.subject AND b.dismissed_at IS NULL)"
