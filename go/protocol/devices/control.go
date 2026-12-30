package devices

import (
	"slices"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// The controls a device has, as devices.list names the ones its caller may use.
const (
	Update   = "update"
	Switch   = "switch"
	Rename   = "rename"
	MakeMain = "make_main"
	Remove   = "remove"
)

// controls is each control in the order devices.list gives them, with the method it is called through, whose role still gates it.
var controls = []struct{ name, method string }{
	{Update, "device.update"}, {Switch, "setting.set"}, {Rename, "device.rename"}, {MakeMain, "device.make_master"}, {Remove, "device.revoke"},
}

// Asker is who asks to control a device: Person is the person they are, or the one an agent works for ("" for no one), Owner whether
// that person is an owner, and Role the method role the caller has.
type Asker struct {
	Person string
	Owner  bool
	Role   string
}

// AskerOf is the caller of c as a device control sees it: an agent asks for the person it works for (WorksFor), a device for its person.
func (m *Manager) AskerOf(c *rpc.Conn) (Asker, error) {
	a := Asker{Person: PersonOf(c), Owner: c.Caller.Role == "owner", Role: c.Caller.Role}
	if c.Caller.Kind == "agent" && m.WorksFor != nil {
		var err error
		if a.Person, a.Owner, err = m.WorksFor(c.Caller.Key); err != nil {
			return Asker{}, err
		}
	}
	return a, nil
}

// whose is the person d belongs to: a device paired before people had keys is the first owner's.
func (m *Manager) whose(d Device) string {
	if d.Person != "" {
		return d.Person
	}
	if m.FirstOwner == nil {
		return actor.OwnerKey
	}
	return m.FirstOwner()
}

// Allows is whether a may use control on d: only d's own person and the agents that work for them, except that an owner removes any
// device.
func (m *Manager) Allows(a Asker, d Device, control string) bool {
	return m.allows(a, d, m.whose(d), control)
}

// allows is Allows of d, whose person is whose.
func (m *Manager) allows(a Asker, d Device, whose, control string) bool {
	for _, c := range controls {
		if c.name != control {
			continue
		}
		if spec, ok := rpc.Spec(c.method); ok && !(rpc.Caller{Role: a.Role}).Allows(spec.Role) {
			return false
		}
		mine := a.Person != "" && a.Person == whose
		switch control {
		case Remove:
			return mine || a.Owner
		}
		return mine
	}
	return false
}

// main is whether d is the main computer's own device.
func (m *Manager) main(d Device) bool { return m.Self != "" && d.Node == m.Self }

// MayMakeMainAmong is whether a may make main any device but the main computer's own whose machine passes holds.
func (m *Manager) MayMakeMainAmong(a Asker, holds func(node string) (bool, error)) (bool, error) {
	ds, err := m.store.List()
	if err != nil {
		return false, err
	}
	for _, d := range ds {
		if d.Node == "" || m.main(d) || !m.Allows(a, d, MakeMain) {
			continue
		}
		if held, err := holds(d.Node); err != nil || held {
			return held, err
		}
	}
	return false, nil
}

// mayStopSharingMain is nil when c may turn the main computer's Share off, as setting it there takes: its own person.
func (m *Manager) mayStopSharingMain(c *rpc.Conn) error {
	ds, err := m.store.List()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(ds, m.main)
	if i < 0 {
		return rpc.NotFoundError("no device lends the main computer")
	}
	_, err = m.controlled(c, ds[i].ID, Switch, "only the person whose device it is stops sharing it")
	return err
}

// may is the controls a may use on d, of those d has: a machine is updated, switched and made the main, the main itself never removed.
func (m *Manager) may(a Asker, d Device) []string {
	has := map[string]bool{Update: d.Node != "", Switch: d.Node != "", Rename: true, MakeMain: d.Node != "" && !m.main(d), Remove: !m.main(d)}
	out, whose := []string{}, m.whose(d)
	for _, c := range controls {
		if has[c.name] && m.allows(a, d, whose, c.name) {
			out = append(out, c.name)
		}
	}
	return out
}

// controlled is the device ref names (its id, or its name when one device has it) when c may use control on it, else the refusal that
// says refused, or not found.
func (m *Manager) controlled(c *rpc.Conn, ref, control, refused string) (Device, error) {
	d, found, err := m.device(ref)
	if err != nil {
		return Device{}, err
	}
	if !found {
		return Device{}, rpc.NotFoundError("no such device: " + ref)
	}
	a, err := m.AskerOf(c)
	if err != nil {
		return Device{}, err
	}
	if !m.Allows(a, d, control) {
		return Device{}, rpc.Refused(refused, "person", "")
	}
	return d, nil
}
