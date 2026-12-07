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

// masterFirst is the master's own device when it has an update of its own and c may update it, nil otherwise: an Update anywhere in
// the cluster updates the master first, and the other machines follow its version.
func (m *Manager) masterFirst(c *rpc.Conn) (*Device, error) {
	if m.Machine == nil || m.Self == "" {
		return nil, nil
	}
	if v := m.Machine(m.Self); v == nil || v.UpdateTo == "" {
		return nil, nil
	}
	ds, err := m.store.List()
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.Node == m.Self && mayUpdate(c, d) {
			return &d, nil
		}
	}
	return nil, nil
}

// press starts the cluster update an Update asks for; undo drops it again, and present takes it to the master's present release.
func (m *Manager) press() (undo, present func()) {
	if m.Press == nil {
		return func() {}, func() {}
	}
	return m.Press()
}

// registerUpdate adds device.update and devices.update_all. Each starts a cluster update, kept until every machine runs its version,
// and answers once, when every update it asked was handed over or refused; while the master has an update of its own, each updates the
// master alone, and the other machines follow it; one the master refuses updates the others to its present release.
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
		own, err := m.masterFirst(c)
		if err != nil {
			return nil, err
		}
		undo, present := m.press()
		if own != nil && d.Node != "" && d.Node != m.Self { // every other machine follows the master's version
			err := m.Update(own.ID)
			if err == nil {
				return accepted(nil)
			}
			present()
			if m.Update(d.ID) != nil { // a master that cannot update stops no other machine from taking its present release
				undo()
				return nil, err
			}
			return accepted(nil)
		}
		if err := m.Update(d.ID); err != nil {
			undo()
			return nil, err
		}
		return accepted(nil)
	}})
	s.Register("devices.update_all", rpc.Method{Waits: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if m == nil || m.Update == nil {
			return nil, rpc.Refused("this daemon hands no build to its machines", "build", "")
		}
		ds, err := m.store.List()
		if err != nil {
			return nil, err
		}
		own, err := m.masterFirst(c)
		if err != nil {
			return nil, err
		}
		undo, present := m.press()
		updated, refused := []any{}, []any{}
		var mu sync.Mutex
		run := func(d Device) error {
			err := m.Update(d.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				refused = append(refused, map[string]any{"device": d.ID, "name": d.Name, "reason": reasonOf(err)})
				return err
			}
			updated = append(updated, map[string]any{"device": d.ID, "name": d.Name, "master": d.Node != "" && d.Node == m.Self})
			return nil
		}
		if own != nil {
			if run(*own) == nil { // the others follow it
				return map[string]any{"updated": updated, "refused": refused}, nil
			}
			present()
		}
		var lent []Device
		for _, d := range ds {
			if d.Node == "" || d.Node == m.Self || !mayUpdate(c, d) || m.Machine == nil {
				continue
			}
			if v := m.Machine(d.Node); v != nil && v.UpdateTo != "" {
				lent = append(lent, d)
			}
		}
		var wg sync.WaitGroup
		for _, d := range lent {
			wg.Go(func() { _ = run(d) })
		}
		wg.Wait()
		if len(updated) == 0 {
			undo()
		}
		return map[string]any{"updated": updated, "refused": refused}, nil
	}})
}

// accepted is device.update's answer to an Update that err did or did not refuse.
func accepted(err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}

// reasonOf is a refusal's own words, without its code.
func reasonOf(err error) string {
	if re, ok := errors.AsType[*rpc.Error](err); ok {
		return re.Message
	}
	return err.Error()
}
