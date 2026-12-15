package usage

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// OverPaceRefusal is a subagent's refusal while its agent's account is over its pace under the pace policy.
const OverPaceRefusal = "this account is over its pace for the week: do it yourself"

// NetworkAddressesKey chooses the hosts the network listener serves (connection.addresses); unset serves -listen as before.
const NetworkAddressesKey = "network_addresses"

// StartSubagent is the question before agent's session starts a subagent at at: OverPaceRefusal under the pace policy while the agent's
// account is over its pace, or "" once the start is recorded (db.RecordSubagentStart). A subagent of a defined type (one with a
// definition file, as a reviewer) always starts.
func (e *Env) StartSubagent(q db.Q, agent, session string, at int64, m db.SubagentMeta, defined bool) (string, error) {
	var acct sql.NullString
	if err := q.QueryRow("SELECT account FROM agent_state WHERE agent = ?", agent).Scan(&acct); err != nil && err != sql.ErrNoRows {
		return "", err
	}
	if acct.String != "" && !defined && e.OverPace([]string{acct.String}) != "" {
		return OverPaceRefusal, nil
	}
	return "", db.RecordSubagentStart(q, agent, acct.String, session, at, m)
}
