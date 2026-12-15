package devices

import "github.com/handline/handline/go/protocol/rpc"

// registerNotices adds device.notices: a phone's own call that turns its two notice switches.
func registerNotices(s *rpc.Server, m *Manager, emit Emit) {
	s.Register("device.notices", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, _ := c.Caller.Info["device"].(string)
		if id == "" {
			return nil, rpc.Refused("device.notices is a paired device's own call: this connection is no device", "device", "")
		}
		given := map[string]*bool{}
		for _, k := range []string{"waiting", "replies"} {
			v, has := p[k]
			if !has {
				continue
			}
			on, ok := v.(bool)
			if !ok {
				return nil, rpc.BadRequestError(k+" is true or false", k, rpc.InvalidParams)
			}
			given[k] = &on
		}
		if len(given) == 0 {
			return nil, rpc.BadRequestError("give waiting, replies or both", "waiting", rpc.InvalidParams)
		}
		if m == nil {
			return nil, rpc.Refused("the network listener is off", "network", "")
		}
		if err := m.SetNotices(id, given["waiting"], given["replies"], c.Caller.ActorInfo(), emit); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	}})
}
