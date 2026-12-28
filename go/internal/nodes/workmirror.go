package nodes

import (
	"path/filepath"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/protocol/rpc"
)

// workMirror is node.work.mirror: a shared machine's runner reads the commits this main computer keeps for open tasks, to hold them too
// (workbundle.Mirror). Without a ref it lists them; with one it answers a piece of that ref's bundle. The same machines as the board's copy
// may ask, and over the same links: not the relay, not phone data.
func (r *Registry) workMirror(c *rpc.Conn, p map[string]any) (any, error) {
	node := r.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.work.mirror is a runner's own call, on its link", "node", "")
	}
	holds, err := r.holdsBoard(node)
	if err != nil {
		return nil, err
	}
	if !holds {
		return nil, rpc.Refused("only a shared machine mirrors the commits of tasks", "owner", "")
	}
	if on, err := r.keepsCopy(node); err != nil {
		return nil, err
	} else if !on {
		return nil, rpc.Refused("the owner turned off the copies kept here", "off", "")
	}
	if c.Door == rpc.RelayDoor {
		return nil, rpc.Refused("the commits of tasks are not sent over the relay", "relay", "")
	}
	if b, _, _ := r.Heard(node); b.Metered {
		return nil, rpc.Refused("the commits of tasks are not sent over phone data", "cellular", "")
	}
	held, err := workrefs.Held(r.DB)
	if err != nil {
		return nil, err
	}
	ref, _ := p["ref"].(string)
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
		var have []string
		if list, ok := p["have"].([]any); ok {
			for _, v := range list {
				if h, _ := v.(string); h != "" {
					have = append(have, h)
				}
			}
		}
		offset, _ := rpc.AsInt(p["offset"])
		return workbundle.Serve(filepath.Join(r.Home, "work-copy"), node, w.Folder, w.Ref, have, offset)
	}
	return nil, rpc.Refused("the main computer keeps no such ref", "ref", "")
}
