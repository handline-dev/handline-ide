package nodes

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
)

// Held is node's newest heartbeat and whether the limit on cellular data holds it back now: its network is cellular data or in Low
// Data Mode, and its person has not turned the limit off there. It says nothing of the relay, whose limits no setting lifts.
func (r *Registry) Held(node string) (runner.Beat, bool) {
	b, _, _ := r.Heard(node)
	return b, b.Metered && r.cellularLimit(node)
}

// cellularLimit is node's setting; on when it cannot be read.
func (r *Registry) cellularLimit(node string) bool {
	on, err := team.NodeCellularLimit(r.DB, node)
	if err != nil {
		r.log("nodes: %s: its limit on cellular data is not read, so it holds: %v", node, err)
		return true
	}
	return on
}
