package nodes

import (
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/protocol/rpc"
)

// workMirror is node.work.mirror: a shared machine's runner reads the commits this main computer keeps for open tasks, to hold them too
// (workbundle.Mirror). Without a ref it lists them; with one it answers a piece of that ref's bundle. The same machines as the board's copy
// may ask, and over the same links: not the relay, not held on cellular data.
func (r *Registry) workMirror(c *rpc.Conn, p map[string]any) (any, error) {
	node := r.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.work.mirror is a runner's own call, on its link", "node", "")
	}
	if tasks, ok := p["handoff_tasks"]; ok {
		return r.handoffClosed(node, tasks)
	}
	ref, _ := p["ref"].(string)
	if _, handoff := p["handoff_task"]; handoff {
		if c.Door == rpc.RelayDoor {
			return nil, rpc.Refused("the commits of tasks are not sent over the relay", "relay", "")
		}
		if b, held := r.Held(node); held {
			return nil, rpc.Refused("the commits of tasks are not sent "+b.Where(), "cellular", "")
		}
		return r.workBranch(node, p)
	}
	// the list, and any ref for a machine that mirrors the board's copy; a machine that does not may read the one ref of a task whose claim
	// is placed on it, to start at the commit that task moved with
	refused, err := r.mirrorRefused(node)
	if err != nil {
		return nil, err
	}
	if refused != nil && ref == "" {
		return nil, refused
	}
	if c.Door == rpc.RelayDoor {
		return nil, rpc.Refused("the commits of tasks are not sent over the relay", "relay", "")
	}
	if b, held := r.Held(node); held {
		return nil, rpc.Refused("the commits of tasks are not sent "+b.Where(), "cellular", "")
	}
	if strings.HasPrefix(ref, workrefs.EditsPrefix) {
		return r.workEdits(node, ref, p)
	}
	held, err := workrefs.Held(r.DB)
	if err != nil {
		return nil, err
	}
	if ref == "" {
		refs := map[string]string{}
		for _, w := range held {
			refs[w.Ref] = w.SHA
		}
		return map[string]any{"refs": refs}, nil
	}
	for _, w := range held {
		if w.Ref != ref {
			continue
		}
		if refused != nil {
			if placed, err := r.placedOn(w.Task, node); err != nil {
				return nil, err
			} else if !placed {
				return nil, refused
			}
			pin, owed, err := workrefs.PinOwed(r.DB, w.Task)
			if err != nil {
				return nil, err
			}
			if !owed || pin.Ref != ref {
				return nil, refused
			}
		}
		var have []string
		if list, ok := p["have"].([]any); ok {
			for _, v := range list {
				if h, _ := v.(string); h != "" {
					have = append(have, h)
				}
			}
		}
		offset, _ := rpc.AsInt(p["offset"])
		who := node
		if fetch, _ := p["fetch"].(bool); fetch { // the machine's mirror pass may be reading this ref at the same time
			who += " fetch"
		}
		return workbundle.Serve(filepath.Join(r.Home, "work-copy"), who, w.Folder, w.Ref, have, offset)
	}
	return nil, rpc.Refused("the main computer keeps no such ref", "ref", "")
}

// workEdits serves only the snapshot owed to this task's selected destination; it is never listed for mirrors.
func (r *Registry) workEdits(node, ref string, p map[string]any) (any, error) {
	task, _, ok := workrefs.ParseEditsRef(ref)
	if !ok {
		return nil, rpc.Refused("the main computer keeps no such ref", "ref", "")
	}
	placed, err := r.placedOn(task, node)
	if err != nil {
		return nil, err
	}
	if !placed {
		return nil, rpc.Refused("the task is not placed on "+r.NodeName(node), "ref", "")
	}
	pin, owed, err := workrefs.PinOwed(r.DB, task)
	if err != nil {
		return nil, err
	}
	if !owed || pin.Edits == "" || pin.EditsRef != ref {
		return nil, rpc.Refused("the task does not owe these edits", "ref", "")
	}
	var have []string
	if list, ok := p["have"].([]any); ok {
		for _, value := range list {
			if sha, ok := value.(string); ok && sha != "" {
				have = append(have, sha)
			}
		}
	}
	offset, _ := rpc.AsInt(p["offset"])
	answer, err := workbundle.Serve(filepath.Join(r.Home, "work-copy"), node, pin.Folder, ref, have, offset)
	if err != nil {
		return nil, err
	}
	if answer.SHA != pin.Edits {
		return nil, rpc.Refused("the task's edits changed", "ref", "")
	}
	return answer, nil
}

// mirrorRefused is the refusal a machine meets as a mirror of the main computer's commits, nil for one that may mirror them.
func (r *Registry) mirrorRefused(node string) (*rpc.Error, error) {
	holds, err := r.Holds(node)
	if err != nil {
		return nil, err
	}
	if !holds {
		return rpc.Refused("only a shared machine mirrors the commits of tasks", "owner", ""), nil
	}
	return nil, nil
}

// placedOn is whether the open task's claim is placed on node: its session runs there, or is to start there.
func (r *Registry) placedOn(task int64, node string) (bool, error) {
	row, err := db.GetTask(r.DB, task)
	if err != nil {
		return false, err
	}
	if row == nil || row.Ended() {
		return false, nil
	}
	device, err := db.EffectiveTaskDevice(r.DB, task, r.Self)
	if err != nil || device == "" {
		return false, err
	}
	if device == node {
		return true, nil
	}
	of, err := team.NodeOfDevice(r.DB, device)
	return of == node, err
}
