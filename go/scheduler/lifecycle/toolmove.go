package lifecycle

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
)

// ToolMoveNotice is what the fresh session on a new tool opens with: the tool it was moved from and to, by whom (a key, "" for no one
// named), and where its last session's transcript is.
func ToolMoveNotice(from, to, by, transcript string) string {
	why := ""
	if by != "" {
		why = " by " + addr.Ref(by)
	}
	if transcript == "" {
		transcript = "not found"
	}
	return fmt.Sprintf("You were moved from %s to %s%s. The task record is the authority; your last session's transcript: %s.", from, to, why, transcript)
}

// toolNote is ToolMoveNotice for agent's start when its tool changed since its last session, "" when it did not. by is who restarted it;
// a closed agent's change is said by who made it (db.SettingsByMeta, which its launch clears).
func (m *Manager) toolNote(agent, by string) string {
	if m.ToolMoved == nil {
		return ""
	}
	from, to := m.ToolMoved(agent)
	if from == to {
		return ""
	}
	if by == "" {
		by, _ = must2(db.Meta(m.Q, db.SettingsByMeta(agent)))
	}
	_, path := m.Handoff.PreviousSession(m.Q, agent, m.Agents.CurrentAccount(m.Q, agent))
	return ToolMoveNotice(team.ToolTitle(from), team.ToolTitle(to), by, path)
}
