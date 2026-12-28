package usage

import (
	"database/sql"
	"math"
	"sort"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrows"
	"github.com/handline/handline/go/kit/paths"
)

// What one more agent costs an account and how full the account is. The costs are dollars (dollars.go) over the account's
// factors (factor.go); with nothing measured a typical agent's starting value stands.

const (
	// TypicalAgentBurnPerS is the starting value for what one agent costs, percent of the shortest
	// window per second.
	TypicalAgentBurnPerS = 0.75 / 60
	// MinStretchS is the least stretch worth beginning: below it a start costs more than it gets back.
	MinStretchS = 30 * 60

	Keep       = 15
	MinSamples = 5

	// WakeReserveS: a reservation no launch answered in this long is let go.
	WakeReserveS = 300
)

// StretchS is how long an account lasts before its wall with one more agent on it, at that agent's cost.
func StretchS(headroomPct, fillPerS, agentPerS float64) float64 {
	rate := max(0.0, fillPerS) + agentPerS
	if rate > 0 {
		return headroomPct / rate
	}
	return math.Inf(1)
}

// Costs is what one more agent costs, read once and shared by every account's load: its model's dollar pace (DollarPace), turned into
// points of an account's windows by that account's factors (AccountFactors).
type Costs struct {
	pace    *DollarPace
	factors map[string]AccountFactors
	kindOf  func(agent string) (model, effort string, ok bool)
	now     int64
	prices  []priceEntry
	resume  map[string]int64 // the context of the session each closed agent resumes, tokens
	fresh   int64            // what a fresh session's first call reads, tokens
}

// LongPerShort is the points of the week one point of the 5-hour window costs on acct: its 5-hour factor over its week factor; ok false
// when either is unknown, and no 5-hour figure can be turned into the week's.
func (c *Costs) LongPerShort(acct string) (float64, bool) {
	f, ok := c.factors[acct]
	if !ok || f.Short.USDPerPct <= 0 || f.Long.USDPerPct <= 0 {
		return 0, false
	}
	return f.Short.USDPerPct / f.Long.USDPerPct, true
}

// USDPerMin is what agent spends per minute of work, where it came from, and the samples behind it: the median of its own latest
// stretches that ended within OwnPaceWindowS on its configured model's family, its subagents' calls included, once MinSamples stand;
// else its model's (DollarPace.Rate). A stretch with no call of its own has no model and is left out, and a model change prices the
// agent at the new model's pace until MinSamples stretches on it stand.
func (c *Costs) USDPerMin(agent string) (float64, string, int) {
	model := ""
	if agent != "" && c.kindOf != nil {
		model, _, _ = c.kindOf(agent)
	}
	if agent != "" {
		own := func(s DollarSample) bool {
			return s.Agent == agent && s.T > c.now-OwnPaceWindowS && s.M != "" && (model == "" || SameFamily(s.M, model))
		}
		if m, n, ok := latestMedian(c.pace.Samples, own, func(s DollarSample) float64 { return s.R }); ok {
			return m, "own pace", n
		}
	}
	return c.pace.Rate(model)
}

// Describe is what one agent of agent's kind costs acct in percent of its 5-hour window per second, where it came from and the samples
// behind it: its dollar pace over the account's 5-hour factor, else the starting value.
func (c *Costs) Describe(acct, agent string) (float64, string, int) {
	f := c.factors[acct].Short.USDPerPct
	usd, source, n := c.USDPerMin(agent)
	if f <= 0 || n == 0 {
		return TypicalAgentBurnPerS, "starting value", 0
	}
	return usd / 60 / f, source, n
}

// PerS is what one agent of agent's kind costs acct, percent of its 5-hour window per second.
func (c *Costs) PerS(acct, agent string) float64 { p, _, _ := c.Describe(acct, agent); return p }

// Burn is how fast acct's 5-hour window fills with agents mid-turn on it, percent per second: the sum of their costs. ok false when the
// account has no factor or no agent's pace is measured yet, so nothing is guessed.
func (c *Costs) Burn(acct string, agents []string) (float64, bool) {
	if c.factors[acct].Short.USDPerPct <= 0 {
		return 0, false
	}
	if _, _, n := c.pace.Rate(""); n == 0 {
		return 0, false
	}
	sum := 0.0
	for _, a := range agents {
		sum += c.PerS(acct, a)
	}
	return sum, true
}

// LoadCosts reads the dollar pace, the account factors and what a start reads again.
func (e *Env) LoadCosts(q db.Q) (*Costs, error) {
	pace, err := LoadDollarPace(q)
	if err != nil {
		return nil, err
	}
	factors, err := Factors(q)
	if err != nil {
		return nil, err
	}
	now := int64(e.now())
	resume, err := workrows.ResumeContexts(q)
	if err != nil {
		return nil, err
	}
	fresh := int64(FreshStartTokens)
	if pace.FreshStartTokens != nil {
		fresh = *pace.FreshStartTokens
	}
	return &Costs{pace: pace, factors: factors, kindOf: e.kindOf, now: now, prices: InputPrices, resume: resume, fresh: fresh}, nil
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// latestMedian is the median of rate over the newest Keep of samples (oldest first) that pick takes, with how many; ok false below
// MinSamples.
func latestMedian[T any](samples []T, pick func(T) bool, rate func(T) float64) (float64, int, bool) {
	var vals []float64
	for i := len(samples) - 1; i >= 0 && len(vals) < Keep; i-- {
		if pick(samples[i]) {
			vals = append(vals, rate(samples[i]))
		}
	}
	if len(vals) < MinSamples {
		return 0, 0, false
	}
	return median(vals), len(vals), true
}

func decodeObject(raw string, out *map[string]any) bool {
	var v any
	if decodeNumbers([]byte(raw), &v) != nil {
		return false
	}
	m, ok := v.(map[string]any)
	*out = m
	return ok
}

// kindOf is the agent's (model, effort) as configured; the model of another vendor than the default is prefixed with it.
func (e *Env) kindOf(agent string) (string, string, bool) {
	cfg, err := e.agentConfig(agent)
	if err != nil {
		return "", "", false // one agent's bad config is not the estimate's problem
	}
	vendor, model, effort := team.Parts(cfg)
	if vendor != team.DefaultVendor {
		model = vendor + "/" + model
	}
	return model, effort, true
}

// Load is how full an account is with agents, as opposed to with usage.
type Load struct {
	Account string
	Active  int // agents working on it (WorkingByAccount)
	// Holding is the agents that have it with a session open or a wake reserved on it, between turns too (HoldersByAccount).
	Holding int
	Burn    *float64 // percent of the shortest window per second (Costs.Burn); nil unknown
	// Starts is what the starts placed on it since its reading cost, points of its 5-hour window: the reading cannot show them yet.
	Starts float64
	// USDPerH is what the agents working on it spend, dollars per hour of work (Costs.USDPerMin).
	USDPerH float64
	Costs   *Costs
}

// HoldDroppedKind lets go a slot held for a start that will not happen (workrows.HoldDroppedKind).
const HoldDroppedKind = workrows.HoldDroppedKind

const activeSQL = "SELECT agent, state, closed_at, " + workrows.ReservedSQL + " AS reserved FROM agent_state WHERE reserved IS NOT NULL OR " +
	"(closed_at IS NULL AND (state = 'RUNNING' OR " +
	"EXISTS (SELECT 1 FROM events m WHERE m.agent = agent_state.agent " +
	"AND m.kind = 'moved_account' AND m.id > COALESCE((SELECT MAX(s.id) FROM events s " +
	"WHERE s.agent = agent_state.agent AND s.kind = 'Stop'), 0))))"

// ActiveByAccount is the agents mid-turn, by the account each is running on. An agent just moved counts from
// the move until its next Stop, and a woken one from its wake_reserved event on the account reserved, unless it is seen running.
func (e *Env) ActiveByAccount(q db.Q) (map[string][]string, error) {
	rows, err := q.Query(activeSQL, int64(e.now())-WakeReserveS)
	if err != nil {
		return nil, err
	}
	type row struct {
		agent, state, reserved string
		closed                 bool
	}
	var got []row
	for rows.Next() {
		var agent, state string
		var closedAt sql.NullInt64
		var reserved sql.NullString
		if err := rows.Scan(&agent, &state, &closedAt, &reserved); err != nil {
			rows.Close()
			return nil, err
		}
		got = append(got, row{agent, state, reserved.String, closedAt.Valid && closedAt.Int64 != 0})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	found := map[string][]string{}
	for _, r := range got {
		running := r.state == "RUNNING" && !r.closed
		acct := r.reserved
		if running || r.reserved == "" {
			a, err := team.CurrentAccount(q, r.agent)
			if err != nil {
				return nil, err
			}
			acct = a
		}
		if acct != "" {
			found[acct] = append(found[acct], r.agent)
		}
	}
	return found, nil
}

// ActiveAgents is how many agents are mid-turn on each account, exclude left out.
func (e *Env) ActiveAgents(q db.Q, exclude string) (map[string]int, error) {
	by, err := e.ActiveByAccount(q)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for a, names := range by {
		n := 0
		for _, x := range names {
			if x != exclude {
				n++
			}
		}
		if n > 0 {
			out[a] = n
		}
	}
	return out, nil
}

// ReadAll is every account's load: the agents working on it (WorkingByAccount) at their costs, and what the starts placed on it after
// its reading cost; exclude leaves one agent out of the counts, the burn and the starts, the one being placed.
func (e *Env) ReadAll(q db.Q, exclude string) (map[string]*Load, error) {
	snap, err := e.SnapshotLoads(q)
	if err != nil {
		return nil, err
	}
	return snap.Without(exclude)
}

// LoadSnapshot is what ReadAll reads from the board once: who works on which account and what each costs. A read that asks about many
// agents in a row (agents.list) takes one snapshot and asks Without for each, instead of reading the board again for every agent.
type LoadSnapshot struct {
	e     *Env
	q     db.Q
	by    map[string][]Worker
	costs *Costs
	// working is the agents counted in by: leaving out any other changes nothing.
	working map[string]bool
	// holders is the agents holding each account (HoldersByAccount); held is every agent in it.
	holders map[string][]string
	held    map[string]bool

	mu  sync.Mutex
	all map[string]*Load // Without("")
}

// SnapshotLoads reads the working agents and their costs now.
func (e *Env) SnapshotLoads(q db.Q) (*LoadSnapshot, error) {
	by, err := e.WorkingByAccount(q)
	if err != nil {
		return nil, err
	}
	costs, err := e.LoadCosts(q)
	if err != nil {
		return nil, err
	}
	holders, err := e.HoldersByAccount(q)
	if err != nil {
		return nil, err
	}
	s := &LoadSnapshot{e: e, q: q, by: by, costs: costs, working: map[string]bool{}, holders: holders, held: map[string]bool{}}
	for _, hs := range holders {
		for _, h := range hs {
			s.held[h] = true
		}
	}
	for _, ws := range by {
		for _, w := range ws {
			s.working[w.Agent] = true
		}
	}
	return s, nil
}

// Without is every account's load with exclude left out of the counts, the burn and the starts. An agent that is not working or holding is in
// none of them, so for it the one shared answer is returned: callers do not change what they get.
func (s *LoadSnapshot) Without(exclude string) (map[string]*Load, error) {
	if !s.working[exclude] && !s.held[exclude] {
		exclude = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if exclude == "" && s.all != nil {
		return s.all, nil
	}
	e, q, by, costs := s.e, s.q, s.by, s.costs
	out := map[string]*Load{}
	for _, a := range paths.ListAccounts(e.Home) {
		var on []string
		var starts, usdPerH float64
		read := e.Read(a).CollectedAt
		for _, w := range by[a] {
			if w.Agent == exclude {
				continue
			}
			on = append(on, w.Agent)
			usd, _, _ := costs.USDPerMin(w.Agent)
			usdPerH += usd * 60
			if read != nil && w.Started > *read {
				pts, err := placedStartPts(q, costs, a, w.Agent, w.Started)
				if err != nil {
					return nil, err
				}
				starts += pts
			}
		}
		holding := 0
		for _, h := range s.holders[a] {
			if h != exclude {
				holding++
			}
		}
		l := &Load{Account: a, Active: len(on), Holding: holding, Starts: starts, USDPerH: usdPerH, Costs: costs}
		if b, ok := costs.Burn(a, on); ok {
			l.Burn = &b
		}
		out[a] = l
	}
	if exclude == "" {
		s.all = out
	}
	return out, nil
}
