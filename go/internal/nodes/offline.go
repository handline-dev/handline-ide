package nodes

import "github.com/handline/handline/go/kit/hold"

// Offline names the machine holding an agent's work when its session or its next start is waiting for an offline machine.
func (r *Registry) Offline(agent string) (string, bool) {
	node, err := r.SessionNode(agent)
	if err == nil && node != "" && node != r.Self && r.State(node).Away(r.Now()) {
		return node, true
	}
	if r.Placer != nil {
		why := r.Placer.Held(agent).Machine()
		if why.Kind == hold.DeviceOffline {
			return why.Device, true
		}
	}
	return "", false
}
