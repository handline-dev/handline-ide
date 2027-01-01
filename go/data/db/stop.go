package db

import "github.com/handline/handline/go/agentctl/verdict"

// StopNeeded is whether the stop record asks for a person: the tries reached verdict.MaxTries, or at once for a kind only a person or an
// account ends (dialog, trust, login, credits).
func (s *AgentState) StopNeeded() bool {
	return s != nil && s.StopKind.Valid && verdict.ParseStuckKind(s.StopKind.String).Needed(s.StopTries)
}
