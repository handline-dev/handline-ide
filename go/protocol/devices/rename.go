package devices

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/handline/handline/go/protocol/rpc"
)

// MaxName is the most characters a device's name has.
const MaxName = 40

// cleanName is name as a device keeps it, trimmed; ok is false unless it is one line of 1 to MaxName characters.
func cleanName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxName || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", false
	}
	return name, true
}

// Rename gives the device ref names (its id, or its name when one device has it) name, which no other device has, and tells it as
// device.changed.
func (m *Manager) Rename(ref, name string, actor map[string]any, emit Emit) error {
	name, ok := cleanName(name)
	if !ok {
		return rpc.BadRequestError("name is one line of 1 to 40 characters", "name", rpc.InvalidParams)
	}
	d, found, err := m.device(ref)
	if err != nil {
		return err
	}
	if found {
		found, err = m.store.Rename(d.ID, name)
	}
	switch {
	case errors.Is(err, ErrNameTaken):
		return rpc.Refused("Another device is called "+name, "name", "")
	case err != nil:
		return err
	case !found:
		return rpc.NotFoundError("no such device: " + ref)
	}
	was := d.Name
	d.Name = name
	if emit != nil {
		emit("device.changed", m.Row(d), actor, was+" renamed to "+name)
	}
	if m.Renamed != nil {
		m.Renamed()
	}
	return nil
}

func registerRename(s *rpc.Server, m *Manager, emit Emit) {
	s.Register("device.rename", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := p["device"].(string)
		if !ok {
			return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
		}
		name, ok := p["name"].(string)
		if !ok {
			return nil, rpc.BadRequestError("name is a string", "name", rpc.InvalidParams)
		}
		if m == nil {
			return nil, rpc.Refused("the network listener is off", "network", "")
		}
		d, err := m.controlled(c, id, Rename, "only the person whose device it is renames it")
		if err != nil {
			return nil, err
		}
		if err := m.Rename(d.ID, name, c.Caller.ActorInfo(), emit); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	}})
}
