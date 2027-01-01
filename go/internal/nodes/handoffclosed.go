package nodes

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

// handoffClosed answers only task status and local copy folders; no repository data crosses the link.
func (r *Registry) handoffClosed(node string, value any) (any, error) {
	tasks, ok := value.([]any)
	if !ok {
		return nil, rpc.BadParam("handoff_tasks must be a list", "handoff_tasks")
	}
	folders, err := team.CopyPathsOn(r.DB, node)
	if err != nil {
		return nil, err
	}
	own, err := team.FoldersOn(r.DB, node)
	if err != nil {
		return nil, err
	}
	folders = append(folders, own...)
	closed := []int64{}
	for _, value := range tasks {
		task, ok := rpc.AsInt(value)
		if !ok || task <= 0 {
			return nil, rpc.BadParam("handoff_tasks must contain task ids", "handoff_tasks")
		}
		row, err := db.GetTask(r.DB, task)
		if err != nil {
			return nil, err
		}
		if row == nil || row.Ended() {
			closed = append(closed, task)
		}
	}
	if r.HandoffClosed != nil {
		for _, task := range closed {
			r.HandoffClosed(task)
		}
	}
	return map[string]any{"closed": closed, "folders": folders}, nil
}
