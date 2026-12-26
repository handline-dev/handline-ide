package db

import (
	"encoding/json"
	"fmt"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/rowstate"
)

// Cause is what Stop is told: the kind of the stop and why. A kind that is retried (start, wake, handoff) says What failed ("starts for
// waiting work failed") and Why, and its detail reads "<tries> <what>: <why>"; a kind that waits on a person or an account says What as its
// whole detail. Facts are the rest the card shows (the folder, what the dialog asked, the account).
type Cause struct {
	Kind      verdict.StuckKind
	What, Why string
	Facts     map[string]string
}

// StopNeeded is whether the stop record asks for a person: the tries reached verdict.MaxTries, or at once for a kind only a person or an
// account ends (dialog, trust, login, credits).
func (s *AgentState) StopNeeded() bool {
	return s != nil && s.StopKind.Valid && verdict.ParseStuckKind(s.StopKind.String).Needed(s.StopTries)
}

// Stop is the one writer of an agent's stop record: it raises the stop or adds a try, sets the next try's due time from the backoff, writes
// one stop event for the chat, and (once the tries reach verdict.MaxTries, or at once for a kind a person ends) puts the agent in STALLED.
// Only Started ends it. It returns the record as it stands and whether this call is the one that put the agent in STALLED.
func Stop(q Q, agent string, c Cause) (row *AgentState, raised bool, err error) {
	prev, err := GetAgentState(q, agent)
	if err != nil {
		return nil, false, err
	}
	now := Now()
	var facts any
	f := map[string]string{}
	for k, v := range c.Facts {
		f[k] = v
	}
	if c.Why != "" {
		f["why"] = c.Why
	}
	if len(f) > 0 {
		b, err := json.Marshal(f)
		if err != nil {
			return nil, false, err
		}
		facts = string(b)
	}
	// A stop a person or an account must end (a dialog, trust, login) is no failed try. A stop that already asks for a person keeps its own
	// kind and facts when another kind fails behind it: the failure is only counted. One that needs a person at once takes the record over.
	if prev.StopNeeded() && prev.State == rowstate.Stalled && !c.Kind.Immediate() && verdict.ParseStuckKind(prev.StopKind.String) != c.Kind {
		if _, err := q.Exec("UPDATE agent_state SET stop_tries = stop_tries + 1 WHERE agent = ?", agent); err != nil {
			return nil, false, err
		}
		row, err = GetAgentState(q, agent)
		return row, false, err
	}
	try := int64(1)
	if c.Kind.Immediate() {
		try = 0
	}
	var tries int64
	if err := q.QueryRow("INSERT INTO agent_state(agent, state, updated, stop_kind, stop_since, stop_tries, stop_facts) VALUES(?,?,?,?,?,?,?) "+
		"ON CONFLICT(agent) DO UPDATE SET stop_kind = excluded.stop_kind, stop_since = COALESCE(agent_state.stop_since, excluded.stop_since), "+
		"stop_tries = agent_state.stop_tries + ?, stop_facts = excluded.stop_facts, updated = excluded.updated RETURNING stop_tries",
		agent, rowstate.Idle, now, string(c.Kind), now, try, facts, try).Scan(&tries); err != nil {
		return nil, false, err
	}
	var retryAt any
	if after := c.Kind.RetryAfter(int(tries)); after > 0 {
		retryAt = now + int64(after.Seconds())
	}
	if _, err := q.Exec("UPDATE agent_state SET stop_retry_at = ? WHERE agent = ?", retryAt, agent); err != nil {
		return nil, false, err
	}
	needed := c.Kind.Needed(tries)
	if needed {
		raised = prev == nil || prev.State != rowstate.Stalled
		if err := raiseStall(q, agent, c, tries); err != nil {
			return nil, false, err
		}
	}
	if _, err := AddEvent(q, agent, "stop", KV{K: "kind", V: string(c.Kind)}, KV{K: "tries", V: tries}, KV{K: "needed", V: needed},
		KV{K: "why", V: nullStr(c.Why)}); err != nil {
		return nil, false, err
	}
	row, err = GetAgentState(q, agent)
	return row, raised, err
}

// raiseStall turns the row STALLED with the line the sidebar reads: the kind's own words, or the tries so far and why.
func raiseStall(q Q, agent string, c Cause, tries int64) error {
	detail := c.What
	if !c.Kind.Immediate() {
		detail = fmt.Sprintf("%d %s", tries, c.What)
		if c.Why != "" {
			detail += ": " + c.Why
		}
	}
	if _, err := q.Exec("UPDATE agent_state SET state = ?, wake_at = NULL, detail = ?, park_reason = NULL WHERE agent = ?", rowstate.Stalled, nullStr(detail), agent); err != nil {
		return err
	}
	return stallSeen(q, agent)
}

// Started ends the agent's stop record, its tries too: a start has been proven. Only the bound session's SessionStart, UserPromptSubmit
// and Stop hooks and the reconciler seeing a live session call it. A STALLED row goes back to IDLE. It reports whether there was a stop.
func Started(q Q, agent string) (bool, error) {
	row, err := GetAgentState(q, agent)
	if err != nil || row == nil || !row.StopKind.Valid {
		return false, err
	}
	const clear = "UPDATE agent_state SET stop_kind = NULL, stop_since = NULL, stop_tries = 0, stop_retry_at = NULL, stop_facts = NULL, updated = ?"
	const clearOnly = clear + " WHERE agent = ?"
	const clearAndIdle = clear + ", state = 'IDLE', wake_at = NULL, detail = 'a session is running; the stop is over', park_reason = NULL WHERE agent = ?"
	if row.State == rowstate.Stalled {
		_, err = q.Exec(clearAndIdle, Now(), agent)
	} else {
		_, err = q.Exec(clearOnly, Now(), agent)
	}
	if err != nil {
		return false, err
	}
	// since and why are what the chat's record of a stop that asked for a person keeps once the row forgets them.
	_, err = AddEvent(q, agent, "stop_ended", KV{K: "kind", V: row.StopKind.String}, KV{K: "tries", V: row.StopTries},
		KV{K: "needed", V: row.StopNeeded()}, KV{K: "since", V: row.StopSince.Int64}, KV{K: "why", V: nullStr(row.StopFactsMap()["why"])})
	return true, err
}
