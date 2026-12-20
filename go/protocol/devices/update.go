package devices

import (
	"github.com/handline/handline/go/protocol/rpc"
)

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
		d, err := m.controlled(c, id, Update, "only the person whose device it is updates it, and an owner the main computer")
		if err != nil {
			return nil, err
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
