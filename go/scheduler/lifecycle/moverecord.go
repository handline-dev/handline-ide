package lifecycle

import "github.com/handline/handline/go/data/db"

// RecordClosedConversation keeps a closed session's work before a device move forgets its conversation.
// The caller holds the terminal lock until the move commits or is refused.
func (m *Manager) RecordClosedConversation(agent string) (err error) {
	defer catch(&err)
	row := must(db.GetAgentState(m.Q, agent))
	if row != nil && row.Closed() && row.ResumeSession.String != "" {
		m.recordUnlessKept(agent, row.ResumeSession.String, "device move with an incomplete handoff")
	}
	return nil
}
