package daemon

import (
	"encoding/json"
	"maps"
	"sync"

	"github.com/handline/handline/go/protocol/rpc"
)

// isPhone is whether a device of this kind is a phone.
func isPhone(kind string) bool { return kind == "ios" || kind == "android" }

// phoneDoors is the connected phones, each with the doors notice it was last sent. A phone sends no heartbeat whose answer would carry
// this machine's doors, so it is sent them: soon after its hello, and again whenever they change.
type phoneDoors struct {
	mu   sync.Mutex
	told map[*rpc.Conn]string
}

// notePhone wraps the network door's hello: a phone's connection is told the doors until it ends.
func (n *netDoors) notePhone(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		res, err := next(c, p)
		id, _ := c.Caller.Info["device"].(string)
		if err != nil || id == "" || !n.d.phoneDevice(id) {
			return res, err
		}
		root := c.Root()
		n.phones.mu.Lock()
		defer n.phones.mu.Unlock()
		if _, ok := n.phones.told[root]; !ok {
			if n.phones.told == nil {
				n.phones.told = map[*rpc.Conn]string{}
			}
			n.phones.told[root] = ""
			root.OnClose(func() {
				n.phones.mu.Lock()
				defer n.phones.mu.Unlock()
				delete(n.phones.told, root)
			})
		}
		return res, err
	}
}

// tellPhones sends master_door to each connected phone that was not told the doors served now.
func (n *netDoors) tellPhones() {
	n.phones.mu.Lock()
	told := maps.Clone(n.phones.told)
	n.phones.mu.Unlock()
	if len(told) == 0 {
		return
	}
	addrs, fp := n.d.doorList()
	if len(addrs) == 0 {
		return
	}
	notice, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "master_door", "params": map[string]any{"addrs": addrs, "fp": fp}})
	if err != nil {
		return
	}
	for c, last := range told {
		if last == string(notice) {
			continue
		}
		n.phones.mu.Lock()
		if _, ok := n.phones.told[c]; ok {
			n.phones.told[c] = string(notice)
		}
		n.phones.mu.Unlock()
		go c.SendRaw(notice) // a phone that stopped reading holds up neither the others nor the doors
	}
}
