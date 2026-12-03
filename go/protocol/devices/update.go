package devices

import (
	"errors"
	"sync"

	"github.com/handline/handline/go/protocol/rpc"
)

// mayUpdate is whether c may update d: a person their own devices; the owner, and an agent, which works for the owner, the owner's.
func mayUpdate(c *rpc.Conn, d Device) bool {
	if p := personOf(c); p != "" && d.Person == p {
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

// registerUpdate adds device.update and devices.update_all. Each answers once, when every update it asked was handed over or refused.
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
		if err := m.Update(d.ID); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	}})
	s.Register("devices.update_all", rpc.Method{Waits: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if m == nil || m.Update == nil {
			return nil, rpc.Refused("this daemon hands no build to its machines", "build", "")
		}
		ds, err := m.store.List()
		if err != nil {
			return nil, err
		}
		var lent []Device
		var own *Device
		for _, d := range ds {
			if d.Node == "" || !mayUpdate(c, d) || m.Machine == nil {
				continue
			}
			if v := m.Machine(d.Node); v == nil || v.UpdateTo == "" {
				continue
			}
			if d.Node == m.Self {
				own = &d
			} else {
				lent = append(lent, d)
			}
		}
		updated, refused := []any{}, []any{}
		var mu sync.Mutex
		run := func(d Device) {
			err := m.Update(d.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				refused = append(refused, map[string]any{"device": d.ID, "name": d.Name, "reason": reasonOf(err)})
				return
			}
			updated = append(updated, map[string]any{"device": d.ID, "name": d.Name})
		}
		var wg sync.WaitGroup
		for _, d := range lent {
			wg.Go(func() { run(d) })
		}
		wg.Wait()
		if own != nil { // last: the Mac app it asks starts again on the new version
			run(*own)
		}
		return map[string]any{"updated": updated, "refused": refused}, nil
	}})
}

// reasonOf is a refusal's own words, without its code.
func reasonOf(err error) string {
	if re, ok := errors.AsType[*rpc.Error](err); ok {
		return re.Message
	}
	return err.Error()
}
