package lifecycle

import (
	"fmt"
	"slices"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/scheduler/sysres"
)

// movedNote is the line a fresh session of an agent opens with when its workspace moved to another machine since the agent last started:
// what its folder there kept stays there (memory and the handoff note follow the agent). The line is given once per move: the move's
// action records which agents were told. "" when its workspace has no finished move it was not told of.
func (m *Manager) movedNote(agent string) string {
	ws, ok, err := team.AgentWorkspace(m.Q, agent)
	if err != nil || !ok {
		return ""
	}
	last, found, err := lastDoneMove(m.Q, actor.Key(actor.Workspace, ws))
	if err != nil || !found {
		return ""
	}
	told, _ := last.Facts["told"].([]any)
	if slices.Contains(told, any(agent)) {
		return ""
	}
	facts := last.Facts
	if facts == nil {
		facts = map[string]any{}
	}
	facts["told"] = append(told, agent)
	if err := actions.SetFacts(m.Q, last.ID, facts); err != nil {
		return "" // not recorded: better unsaid than said at every start
	}
	from, to := m.moveNodeName(last.Facts["from"]), m.moveNodeName(last.Facts["to"])
	return fmt.Sprintf("Your workspace moved from %s to %s on %s; files in your agent folder there other than memory and the handoff note stayed on %s.",
		from, to, time.Unix(last.EndedAt, 0).UTC().Format("2006-01-02"), from)
}

// lastDoneMove is the newest move of subject that is done.
func lastDoneMove(q db.Q, subject string) (actions.Row, bool, error) {
	rows, err := actions.Of(q, "move", actions.Done)
	if err != nil {
		return actions.Row{}, false, err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Subject == subject {
			return rows[i], true, nil
		}
	}
	return actions.Row{}, false, nil
}

func (m *Manager) moveNodeName(node any) string {
	id, _ := node.(string)
	if name, err := db.NodeName(m.Q, id, sysres.MachineName()); err == nil && name != "" {
		return name
	}
	return id
}
