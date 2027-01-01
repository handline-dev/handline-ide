package chatrelay

// What is bound to one holder instance (package holder, instance.go), asked over the runner's link.

import (
	"encoding/json"
	"errors"
	"net"
	"slices"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/protocol/rpc"
)

func answer(c net.Conn, rep holder.Reply) {
	defer c.Close()
	b, _ := json.Marshal(rep)
	_, _ = c.Write(append(b, '\n'))
}

// Serves says whether node still has a holder that is instance. False with no error is its runner's own word that the holder ended or
// was replaced; an error (the runner is away, too old to say, or could not tell) says nothing about it. It needs no relay, so it
// answers right after a restart and after the agent's session left the node.
func Serves(runners Runners, node, instance, name string) (bool, error) {
	got, err := runners.Quick(node, "runner.chat.serves", map[string]any{"instance": instance})
	if err != nil {
		var rpcErr *rpc.Error
		if errors.As(err, &rpcErr) && rpcErr.RPCCode == rpc.NoSuchMethod && name != "" {
			list, listErr := runners.Quick(node, "runner.chat.list", nil)
			if listErr != nil {
				return false, listErr
			}
			holders, ok := list["holders"].([]any)
			if !ok {
				return false, errors.New("the runner did not list its holders")
			}
			for _, value := range holders {
				holderName, ok := value.(string)
				if !ok {
					return false, errors.New("the runner listed an invalid holder")
				}
				if holderName == name {
					return false, errors.New("an older runner cannot identify its listed holder")
				}
			}
			return false, nil
		}
		return false, err
	}
	serves, ok := got["serves"].(bool)
	if !ok {
		return false, errors.New("the runner did not say whether the holder serves")
	}
	return serves, nil
}

// tell calls a method that hands the holder something. With no link nothing is sent; past that, a call that failed may still have
// reached the holder.
func (r *relay) tell(method string, params map[string]any) holder.Reply {
	if !slices.Contains(r.m.Runners.Linked(), r.node) {
		return holder.Reply{Err: r.node + " is not linked to this main computer"}
	}
	if _, err := r.m.Runners.Call(r.node, method, params); err != nil {
		return holder.Reply{Err: err.Error(), Unsettled: true}
	}
	return holder.Reply{}
}

func (r *relay) identify() holder.Reply {
	got, err := r.m.Runners.Quick(r.node, "runner.chat.identify", map[string]any{"holder": r.name})
	if err != nil {
		return holder.Reply{Err: err.Error()}
	}
	instance, _ := got["instance"].(string)
	return holder.Reply{ID: instance}
}

func (r *relay) writeBound(w holder.BoundWrite) holder.Reply {
	if !slices.Contains(r.m.Runners.Linked(), r.node) {
		return holder.Reply{Err: r.node + " is not linked to this main computer"}
	}
	got, err := r.m.Runners.Call(r.node, "runner.chat.write_bound", map[string]any{"holder": r.name, "instance": w.Instance, "line": w.Line})
	if err != nil {
		e := (*rpc.Error)(nil)
		old := errors.As(err, &e) && e.RPCCode == rpc.NoSuchMethod // a runner from before bound writes took nothing
		return holder.Reply{Err: err.Error(), Unsettled: !old}
	}
	if ok, _ := got["accepted"].(bool); ok {
		return holder.Reply{ID: w.Instance}
	}
	rep := holder.Reply{}
	rep.Err, _ = got["error"].(string)
	rep.Replaced, _ = got["replaced"].(bool)
	rep.Unsettled, _ = got["unsettled"].(bool)
	if rep.Err == "" { // no word of what became of the line
		rep = holder.Reply{Err: "the runner did not say the line was written", Unsettled: true}
	}
	return rep
}
