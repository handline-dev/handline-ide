package screenpipe

import (
	"errors"
	"slices"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// Shutter shuts down an agent's source on this machine; one that does not run is no error.
type Shutter func(agent, source string) error

// ShutByKind is one Shutter per source kind; a kind with none has nothing to shut down.
func ShutByKind(shut map[string]Shutter) Shutter {
	return func(agent, source string) error {
		if s := shut[source]; s != nil {
			return s(agent, source)
		}
		return nil
	}
}

const (
	namedAgent = false // keyOf: the call names the agent, not the caller's own
	sourceGone = true  // ended: the source went away
	notTab     = false // release: the source is no web tab
	asTab      = true  // release: the source is the web tab
)

// namedKey is the agent and source an owner's call names: a window too, which is no source of its own.
func namedKey(c *rpc.Conn, params map[string]any) (key, error) {
	if params["source"] != Window {
		return keyOf(c, params, namedAgent)
	}
	agent, _ := params["agent"].(string)
	if agent == "" {
		return key{}, rpc.BadParam("agent is a name", "agent")
	}
	return key{agent, Window}, nil
}

// closeCall is a person closing an agent's source (screen.close): it shuts down where the agent runs, its watchers are told, a hold of
// it ends, and it leaves the agent's view.
func (h *Hub) closeCall(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := namedKey(c, params)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.init()
	held := h.heldLocked(k)
	h.mu.Unlock()
	if i := slices.IndexFunc(held, func(hd *hold) bool { return hd.name != HolderName(c) }); i >= 0 {
		return nil, rpc.Refused(held[i].name+" has the "+pageWord(k.source), "input_holder", "")
	}
	h.endNeedOf(k, "closed") // before the hold's end, which would read as the person being done
	if k.source != Window {
		if err := h.shut(k); err != nil {
			return nil, rpc.Refused(addr.Ref(k.agent)+"'s "+k.source+" could not be closed: "+err.Error(), "state", "")
		}
	}
	h.mu.Lock()
	ch := h.chans[k]
	h.mu.Unlock()
	if ch != nil {
		h.ended(k, ch, sourceGone)
	}
	holds := []key{k}
	if k.source == "browser" {
		holds = append(holds, webTab(k.agent))
	}
	for _, hk := range holds {
		_ = h.giveBackWith(hk, nil) // the page is gone: nothing typed is left to empty
	}
	h.closed(k)
	return map[string]any{"accepted": true, "said": "closed " + addr.Ref(k.agent) + "'s " + k.source}, nil
}

// shut shuts k down on the machine its agent runs on; the app's web tab it drives is let go of here.
func (h *Hub) shut(k key) error {
	if h.Node != nil && h.tabOf(k) == "" {
		if node := h.Node(k.agent); node != "" {
			if h.Call == nil {
				return errors.New("its machine is not linked")
			}
			_, err := h.Call(node, "runner.screen.close", map[string]any{"agent": k.agent, "source": k.source})
			return err
		}
	}
	if h.Shut == nil {
		return nil
	}
	return h.Shut(k.agent, k.source)
}

// Close shuts down the agent's source on this runner (runner.screen.close).
func (s *Streams) Close(agent, source string) error {
	if s.Shut == nil {
		return nil
	}
	return s.Shut(agent, source)
}
