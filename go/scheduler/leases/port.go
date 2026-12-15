package leases

import (
	"net"
)

func (m *Manager) heldPorts() map[int]bool {
	held := map[int]bool{}
	for _, l := range m.held {
		if l.Kind == Port {
			held[l.Port] = true
		}
	}
	return held
}

// pickPort is a free port the system gives that no lease holds, 0 when it gives none: the system knows what is free on this machine,
// so no range is kept. The caller holds mu.
func (m *Manager) pickPort() int {
	held := m.heldPorts()
	for range 8 {
		ln, err := net.Listen("tcp", ":0")
		if err != nil {
			m.logf("lease: no free port: %v", err)
			return 0
		}
		p := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		if !held[p] {
			return p
		}
	}
	return 0
}
