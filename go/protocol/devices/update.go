package devices

import (
	"github.com/handline/handline/go/protocol/rpc"
)

// mayUpdate is whether c may update d: a person their own devices; the owner, and an agent, which works for the owner, the owner's.
func mayUpdate(c *rpc.Conn, d Device) bool {
	if p := PersonOf(c); p != "" && d.Person == p {
		return true
	}
	owners := d.Role == "owner" || d.Person == "" && d.Role == "" // a device paired before people had keys is the owner's
	return owners && (c.Caller.Kind == "agent" || c.Caller.Role == "owner")
}

// device is the paired device named by its id, or by its name when one device has it.
func (m *Manager) device(ref string) (Device, bool, error) {
	ds, err := m.store.List()
	if err != nil {
		return Device{}, false, err
	}
	var named []Device
	for _, d := range ds {
		if d.ID == ref {
			return d, true, nil
		}
		if d.Name == ref {
			named = append(named, d)
		}
	}
	if len(named) == 1 {
		return named[0], true, nil
	}
	return Device{}, false, nil
}

// registerUpdate adds device.update: it updates that machine alone, and answers once its update was handed over or refused.
func registerUpdate(s *rpc.Server, m *Manager) {
	s.Register("device.update", rpc.Method{Waits: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := p["device"].(string)
		if !ok {
			return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
		}
		if m == nil || m.Update == nil {
			return nil, rpc.Refused("this daemon hands no build to its machines", "build", "")
		}
		d, found, err := m.device(id)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, rpc.NotFoundError("no such device: " + id)
		}
		if !mayUpdate(c, d) {
			return nil, rpc.Refused("only the person whose device it is updates it", "person", "")
		}
		return accepted(m.Update(d.ID))
	}})
}

// accepted is device.update's answer to an Update that err did or did not refuse.
func accepted(err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}
