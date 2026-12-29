package nodes

import (
	"time"

	"github.com/handline/handline/go/kit/hold"
)

// OfflineHour reports an established offline spell from the durable last heartbeat.
func (r *Registry) OfflineHour(node string, lastSeen int64) bool {
	if node == "" || node == r.Self || lastSeen <= 0 {
		return false
	}
	now := r.Now()
	state := r.State(node)
	return !state.Up && now.Sub(time.Unix(lastSeen, 0)) >= time.Hour && state.Away(now)
}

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
