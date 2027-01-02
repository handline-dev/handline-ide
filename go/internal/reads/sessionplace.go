package reads

import (
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
)

// addPlaces says which machine the agent's open session is on, as its terminal's handle names it (session_on), and which one the
// daemon records it on when that is another (recorded_on): its node_sessions row, which with none and a session open is this one,
// as nodes.Registry.SessionNode answers.
func (e *Env) addPlaces(x *viewCtx, name string, row *db.AgentState, view map[string]any) error {
	if x.placed == nil {
		rows, err := query(e.DB, "SELECT agent, node FROM node_sessions")
		if err != nil {
			return err
		}
		x.self, x.placed = joined.NodeIDOf(e.Home), map[string]string{}
		for _, r := range rows {
			x.placed[r.str("agent")] = r.str("node")
		}
	}
	on := ""
	if row != nil && row.Terminal.String != "" && !row.Closed() {
		on = x.self
		if node, _, remote := term.OnRunner(row.Terminal.String); remote {
			on = node
		}
	}
	recorded := x.placed[name]
	if recorded == "" && on != "" {
		recorded = x.self
	}
	view["session_on"], view["recorded_on"] = orNone(on), nil
	if recorded != on {
		view["recorded_on"] = orNone(recorded)
	}
	return nil
}
