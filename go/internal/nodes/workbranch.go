package nodes

import (
	"path/filepath"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// workBranch is node.work.mirror for the branch a handoff recorded for a task: exactly its recorded tip, to the machine its acting agent
// is placed on, while the task is open. A machine that may not mirror reads nothing else; it is never listed.
func (r *Registry) workBranch(node string, p map[string]any) (any, error) {
	task, ok := rpc.AsInt(p["handoff_task"])
	tip, _ := p["tip"].(string)
	if !ok || task <= 0 || !workbundle.ObjectName(tip) {
		return nil, rpc.BadRequestError("handoff_task and tip name the branch to bring", "tip", rpc.InvalidParams)
	}
	row, err := db.GetTask(r.DB, task)
	if err != nil {
		return nil, err
	}
	if row == nil || row.Ended() {
		return nil, rpc.Refused("the task is closed", "ref", "")
	}
	// Placed means the acting agent's session is, or is to start, on this machine: not the task's device, which a handoff keeps.
	if r.DeviceOf(row.Acting) != node {
		return nil, rpc.Refused("the task's agent is not placed on "+r.NodeName(node), "ref", "")
	}
	b, found, err := db.LiveTaskBranch(r.DB, task)
	if err != nil {
		return nil, err
	}
	if !found || b.Tip != tip {
		return nil, rpc.Refused("the tip is not the one the handoff recorded", "ref", "")
	}
	if gitrun.Run(b.Repo, "cat-file", "-e", tip+"^{commit}").RC != 0 {
		return nil, rpc.Refused("the main computer does not hold the tip", "ref", "")
	}
	ref := workbundle.HandoffRef(task)
	r.handoffExport.Lock()
	defer r.handoffExport.Unlock()
	if out := gitrun.Run(b.Repo, "update-ref", ref, tip); out.RC != 0 {
		return nil, rpc.Refused("the tip could not be exported", "ref", "")
	}
	defer gitrun.Run(b.Repo, "update-ref", "-d", ref, tip)
	var have []string
	if list, ok := p["have"].([]any); ok {
		for _, v := range list {
			if h, _ := v.(string); h != "" {
				have = append(have, h)
			}
		}
	}
	offset, _ := rpc.AsInt(p["offset"])
	return workbundle.Serve(filepath.Join(r.Home, "work-copy"), node, b.Repo, ref, have, offset)
}
