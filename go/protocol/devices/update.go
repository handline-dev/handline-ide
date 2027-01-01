package devices

import (
	"database/sql"
	"errors"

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
		d, err := m.controlled(c, id, Update, "only the person whose device it is updates it")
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

// registerCLIUpdate adds device.update_cli and device.cli_update: a vendor's CLI updated on a machine by the person who may update it.
func registerCLIUpdate(s *rpc.Server, m *Manager) {
	device := func(c *rpc.Conn, p map[string]any) (Device, string, error) {
		id, _ := p["device"].(string)
		vendor, _ := p["vendor"].(string)
		if id == "" || vendor == "" {
			return Device{}, "", rpc.BadRequestError("device and vendor are strings", "device", rpc.InvalidParams)
		}
		if matched, found, err := m.device(id); err != nil {
			return Device{}, "", err
		} else if (!found || matched.ID != id) && m.NodeDevice != nil {
			resolved, err := m.NodeDevice(id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return Device{}, "", err
			}
			if resolved != "" {
				id = resolved
			}
		}
		d, err := m.controlled(c, id, Update, "only the person whose device it is updates its tools")
		return d, vendor, err
	}
	change := func(method string) func(*rpc.Conn, map[string]any) (any, error) {
		return func(c *rpc.Conn, p map[string]any) (any, error) {
			unavailable := "this daemon updates no tools"
			if method == "device.install_cli" {
				unavailable = "this daemon installs no tools"
			}
			if m == nil {
				return nil, rpc.Refused(unavailable, "state", "")
			}
			start := m.UpdateCLI
			if method == "device.install_cli" {
				start = m.InstallCLI
			}
			if start == nil {
				return nil, rpc.Refused(unavailable, "state", "")
			}
			d, vendor, err := device(c, p)
			if err != nil {
				return nil, err
			}
			requestID, _ := p["request_id"].(string)
			action, err := start(d, vendor, c.Caller.Actor(), requestID)
			if err != nil {
				return nil, err
			}
			return c.Effect(func(*sql.Tx) (map[string]any, error) { return map[string]any{"accepted": true, "action": action}, nil })
		}
	}
	s.Register("device.update_cli", rpc.Method{Handler: change("device.update_cli")})
	s.Register("device.install_cli", rpc.Method{Handler: change("device.install_cli")})
	s.Register("device.cli_update", rpc.Method{Read: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if m == nil || m.CLIUpdate == nil {
			return map[string]any{"action": nil, "command": "", "output": ""}, nil
		}
		d, vendor, err := device(c, p)
		if err != nil {
			return nil, err
		}
		return m.CLIUpdate(d, vendor)
	}})
}
