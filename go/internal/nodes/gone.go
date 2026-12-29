package nodes

import (
	"context"
	"fmt"

	"github.com/handline/handline/go/kit/hold"
)

// Gone is why node cannot run a session now and will not soon: it is set to Off, or it has been offline long enough to be away (State.Away).
// "" for this machine and for one that is up.
func (r *Registry) Gone(node string) string {
	if node == "" || node == r.Self {
		return ""
	}
	if r.State(node).Away(r.Now()) {
		return "offline"
	}
	if r.Takes(node).Kind == hold.DeviceOff {
		return "set to Off"
	}
	return ""
}

// DropSession forgets agent's session on node without asking node, which cannot be asked: the row leaves node_sessions, so every call the
// runner forwards for it after is refused (not_on_node) and its heartbeat, when it comes back, tells it to end the session.
func (r *Registry) DropSession(agent, node string) error {
	release, err := r.Fence(agent)
	if err != nil {
		return err
	}
	defer release()
	if _, err := r.DB.ExecContext(context.Background(), "DELETE FROM node_sessions WHERE agent = ? AND node = ?", agent, node); err != nil {
		return fmt.Errorf("forget the session of %s on %s: %w", agent, node, err)
	}
	r.forget(agent)
	return nil
}
