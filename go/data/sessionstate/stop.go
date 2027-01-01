package sessionstate

import (
	"encoding/json"
	"fmt"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
)

// Cause is what Failed is told: the kind of the stop and why. A kind that is retried (start, wake, handoff) says What failed ("starts for
// waiting work failed") and Why, and its detail reads "<tries> <what>: <why>"; a kind that waits on a person or an account says What as its
// whole detail. Facts are the rest the card shows (the folder, what the dialog asked, the account).
type Cause struct {
	Kind      verdict.StuckKind
	What, Why string
	Facts     map[string]string
}

// Failed is the one writer of an agent's stop record: it raises the stop or adds a try, sets the next try's due time from the backoff, writes
// one stop event for the chat, and (once the tries reach verdict.MaxTries, or at once for a kind a person ends) puts the agent in STALLED.
// Only Started ends it. It returns the record as it stands and whether this call is the one that put the agent in STALLED.
func Failed(q db.Q, agent string, c Cause) (row *db.AgentState, raised bool, err error) {
	err = atomically(q, func(q db.Q) error {
		var inner error
		row, raised, inner = failed(q, agent, c)
		return inner
	})
	return row, raised, err
}

func failed(q db.Q, agent string, c Cause) (row *db.AgentState, raised bool, err error) {
	if ok, err := allowed(q, agent, stopFailed); err != nil || !ok {
		return nil, false, err
	}
	prev, err := db.GetAgentState(q, agent)
	if err != nil {
		return nil, false, err
	}
	now := db.Now()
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
		row, err = db.GetAgentState(q, agent)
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
	if _, err := db.AddEvent(q, agent, "stop", db.KV{K: "kind", V: string(c.Kind)}, db.KV{K: "tries", V: tries}, db.KV{K: "needed", V: needed},
		db.KV{K: "why", V: db.NullStr(c.Why)}); err != nil {
		return nil, false, err
	}
	row, err = db.GetAgentState(q, agent)
	return row, raised, err
}

// raiseStall turns the row STALLED with the line the sidebar reads: the kind's own words, or the tries so far and why.
func raiseStall(q db.Q, agent string, c Cause, tries int64) error {
	detail := c.What
	if !c.Kind.Immediate() {
		detail = fmt.Sprintf("%d %s", tries, c.What)
		if c.Why != "" {
			detail += ": " + c.Why
		}
	}
	return change(q, agent, stopRaised, 0, "", detail)
}

// Started ends the agent's stop record, its tries too: a start has been proven. Only the bound session's SessionStart, UserPromptSubmit
// and Stop hooks and the reconciler seeing a live session call it. A STALLED row goes back to IDLE. It reports whether there was a stop.
func Started(q db.Q, agent string) (ended bool, err error) {
	return StartedAt(q, agent, 0)
}

// StartedAt ignores a hook from before the last close, leaving the stop for the current session.
func StartedAt(q db.Q, agent string, at int64) (ended bool, err error) {
	err = atomically(q, func(q db.Q) error {
		row, readErr := db.GetAgentState(q, agent)
		if readErr != nil {
			return readErr
		}
		if result := decideAt(stopEnded, row, at); result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		var inner error
		ended, inner = started(q, agent)
		return inner
	})
	return ended, err
}

func started(q db.Q, agent string) (bool, error) {
	row, err := db.GetAgentState(q, agent)
	if err != nil || row == nil || !row.StopKind.Valid {
		return false, err
	}
	const clear = "UPDATE agent_state SET stop_kind = NULL, stop_since = NULL, stop_tries = 0, stop_retry_at = NULL, stop_facts = NULL, updated = ?"
	const clearOnly = clear + " WHERE agent = ?"
	const clearAndIdle = clear + ", state = 'IDLE', wake_at = NULL, detail = 'a session is running; the stop is over', park_reason = NULL WHERE agent = ?"
	result := decide(stopEnded, row)
	if result.refusal != "" {
		refuse(agent, result.refusal)
		return false, nil
	}
	if result.state == rowstate.Idle {
		_, err = q.Exec(clearAndIdle, db.Now(), agent)
	} else {
		_, err = q.Exec(clearOnly, db.Now(), agent)
	}
	if err != nil {
		return false, err
	}
	// since and why are what the chat's record of a stop that asked for a person keeps once the row forgets them.
	_, err = db.AddEvent(q, agent, "stop_ended", db.KV{K: "kind", V: row.StopKind.String}, db.KV{K: "tries", V: row.StopTries},
		db.KV{K: "needed", V: row.StopNeeded()}, db.KV{K: "since", V: row.StopSince.Int64}, db.KV{K: "why", V: db.NullStr(row.StopFactsMap()["why"])})
	return true, err
}

// Retry puts a stopped agent back in the queue with detail as its word and its next try due now. The stop record stays: only a start that
// took ends it (Started), and a try that fails adds to it.
func Retry(q db.Q, agent, detail string) error {
	return atomically(q, func(q db.Q) error {
		ok, err := allowed(q, agent, retryRequested)
		if err != nil || !ok {
			return err
		}
		if err := change(q, agent, retryRequested, 0, "", detail); err != nil {
			return err
		}
		_, err = q.Exec("UPDATE agent_state SET stop_retry_at = ? WHERE agent = ? AND stop_kind IS NOT NULL", db.Now(), agent)
		return err
	})
}

// RetryIf retries only the stop the caller observed. The optional action is
// committed with the retry, so a refused retry cannot leave work behind.
func RetryIf(q db.Q, expected *db.AgentState, detail string, action func(db.Q) error) (changed bool, err error) {
	if expected == nil {
		return false, nil
	}
	err = atomically(q, func(tx db.Q) error {
		row, err := db.GetAgentState(tx, expected.Agent)
		if err != nil {
			return err
		}
		if !sameStop(row, expected) {
			return nil
		}
		if err := Retry(tx, expected.Agent, detail); err != nil {
			return err
		}
		if action != nil {
			if err := action(tx); err != nil {
				return err
			}
		}
		changed = true
		return nil
	})
	return changed, err
}

func sameStop(row, expected *db.AgentState) bool {
	return row != nil && expected != nil && row.State == rowstate.Stalled && expected.State == rowstate.Stalled && row.StopKind == expected.StopKind && row.StopSince == expected.StopSince
}

// LiftIf releases the observed stop, optionally ending its stop record.
func LiftIf(q db.Q, expected *db.AgentState, detail string, endStop bool, before ...func(db.Q) error) (changed bool, err error) {
	if expected == nil {
		return false, nil
	}
	err = atomically(q, func(tx db.Q) error {
		row, err := db.GetAgentState(tx, expected.Agent)
		if err != nil {
			return err
		}
		if !sameStop(row, expected) {
			return nil
		}
		for _, action := range before {
			if err := action(tx); err != nil {
				return err
			}
		}
		if endStop {
			if _, err := started(tx, expected.Agent); err != nil {
				return err
			}
		}
		if err := write(tx, expected.Agent, rowstate.Idle, 0, "", detail); err != nil {
			return err
		}
		changed = true
		return nil
	})
	return changed, err
}
