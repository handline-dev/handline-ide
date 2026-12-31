package db

import "crypto/rand"

// SetStartToken records agent's explicit start of its current task: a new token for the session it has on a runner now, when that runner
// stamps its work reports with it (stamps), else none, so the start before it no longer counts either. A change of current task ends it.
func SetStartToken(q Q, agent string, stamps bool) error {
	var token any
	if stamps {
		token = rand.Text()
	}
	_, err := q.Exec("UPDATE agent_state SET start_token = ?, start_session = (SELECT session FROM node_sessions WHERE agent = ?) WHERE agent = ?", token, agent, agent)
	return err
}

// EndStartTokens ends every start: a board taken over may be behind, and a token it holds again would count reports for a start that
// is over.
func EndStartTokens(q Q) error {
	_, err := q.Exec("UPDATE agent_state SET start_token = NULL WHERE start_token IS NOT NULL")
	return err
}
