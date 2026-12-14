package usage

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrows"
)

// Who works on an account, and what a start costs it: the room check of a placement counts both beside the account's reading.

const (
	// OwnPaceWindowS: an agent's own stretches that ended this recently price it (Costs.USDPerMin) once MinSamples of them stand.
	OwnPaceWindowS = 86400
	// FreshStartTokens is the starting value for what a fresh session's first call reads, before MinSamples of them are measured.
	FreshStartTokens = 40000

	// RecentTurnKey is how long after its last turn start or its last token call an agent still counts as working on its account
	// (WorkingByAccount), seconds; RecentTurnDefault when unset. At most StaleAfterS: an agent counted as working on an account whose
	// reading is stale has spent since that reading, so its floor is refused rather than refreshed, which holds only while the window
	// is no longer than the stale age.
	RecentTurnKey     = "usage_recent_turn_s"
	RecentTurnDefault = 600
)

// RecentTurnOf is usage_recent_turn_s from config, RecentTurnDefault when unset or out of range.
func RecentTurnOf(cfg Config) int64 {
	if n, ok := wholeIn(cfg[RecentTurnKey], 60, StaleAfterS); ok {
		return int64(n)
	}
	return RecentTurnDefault
}

// StartTokens is what agent's start reads again as a cache write: the context of the session it resumes, else a fresh session's first
// call as measured.
func (c *Costs) StartTokens(agent string) int64 {
	if n := c.resume[agent]; n > 0 {
		return n
	}
	return c.fresh
}

// StartPts is what agent's start costs acct in points of its 5-hour window: StartTokens of it (startPts).
func (c *Costs) StartPts(acct, agent string) float64 {
	return c.startPts(acct, agent, c.StartTokens(agent))
}

// startPts is tokens written to the hour-long cache at agent's model's list price, over acct's 5-hour factor; 0 where the factor is
// unknown, which guesses nothing.
func (c *Costs) startPts(acct, agent string, tokens int64) float64 {
	f := c.factors[acct].Short.USDPerPct
	if f <= 0 || tokens <= 0 {
		return 0
	}
	return c.startUSD(agent, tokens) / f
}

// startUSD is tokens written to the hour-long cache at agent's model's list price.
func (c *Costs) startUSD(agent string, tokens int64) float64 {
	model := ""
	if agent != "" && c.kindOf != nil {
		model, _, _ = c.kindOf(agent)
	}
	return Cost(model, Tokens{CC: tokens, CC1h: tokens}, c.prices)
}

// freshFirstCall is the median context of the first main call of each agent session begun after since, FreshStartTokens below
// MinSamples of them.
func freshFirstCall(q db.Q, since int64) (int64, error) {
	firsts, err := workrows.FirstCalls(q, since)
	if err != nil || len(firsts) < MinSamples {
		return FreshStartTokens, err
	}
	sizes := make([]float64, len(firsts))
	for i, n := range firsts {
		sizes[i] = float64(n)
	}
	return int64(median(sizes)), nil
}

// Worker is an agent working on an account, and when it started there: its latest wake reserved on the account or move onto it, 0
// for none.
type Worker struct {
	Agent   string
	Started int64
}

// WorkingByAccount is the agents working on each account. An agent works on an account while a wake reserved there is not answered
// yet; and on the account it is on when it moved there, began a turn, or made a token call within usage_recent_turn_s
// (RecentTurnOf). A turn that ended moments ago counts, as the agent's next wake comes soon, and a session RUNNING with neither a turn
// nor a call in that window (waiting at a prompt) spends nothing and does not.
func (e *Env) WorkingByAccount(q db.Q) (map[string][]Worker, error) {
	now := int64(e.now())
	since := now - RecentTurnOf(e.config())
	called, err := workrows.Callers(q, since)
	if err != nil {
		return nil, err
	}
	agents, err := workrows.Agents(q, now-WakeReserveS)
	if err != nil {
		return nil, err
	}
	found := map[string][]Worker{}
	for _, a := range agents {
		running := a.State == "RUNNING" && !a.Closed
		acct := a.Reserved
		if acct == "" && (called[a.Name] || a.Moved > since || (running && a.Turn > since)) {
			acct = a.Account
		}
		if acct == "" {
			continue
		}
		w := Worker{Agent: a.Name}
		if a.WakeAccount == acct {
			w.Started = a.Wake
		}
		if acct == a.Account {
			w.Started = max(w.Started, a.Moved)
		}
		found[acct] = append(found[acct], w)
	}
	return found, nil
}

// placedStartPts is what the start of agent at started costs acct (Costs.startPts): the context of the session its first SessionStart
// since then says it resumed, else of the session it is still to resume, else a fresh session's first call.
func placedStartPts(q db.Q, c *Costs, acct, agent string, started int64) (float64, error) {
	source, session, ok, err := workrows.FirstSessionStart(q, agent, started)
	switch {
	case err != nil:
		return 0, err
	case !ok:
		return c.StartPts(acct, agent), nil
	case source != "resume":
		return c.startPts(acct, agent, c.fresh), nil
	}
	n, err := workrows.SessionContext(q, session, started)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		n = c.fresh
	}
	return c.startPts(acct, agent, n), nil
}
