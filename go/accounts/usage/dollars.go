package usage

import (
	"database/sql"
	"encoding/json"
	"os"
	"sort"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// What agents and tasks spend in API-equivalent dollars: each token_calls row priced at list price (Cost). A dollar is the same on every
// account and plan, so one pool of samples serves them all; turning dollars into an account's percent is the account factor's job, not
// this file's (factor.go), and Costs (load.go) prices an agent on an account with both.

const (
	// IdleGapS: a gap between an agent's calls longer than this is idle time, not work: it ends a stretch and counts toward no task.
	IdleGapS = 900
	// PaceWindowS is how far back the dollar pace is read.
	PaceWindowS = 3 * 86400
	// TypicalAgentUSDPerMin is the starting value for what one agent spends per minute of work, before any sample.
	TypicalAgentUSDPerMin = 0.15

	dollarPaceMeta = "dollarpace"
)

// statusSession is the session id an agent's status file names, stale or not: a session id belongs to its agent for good.
func statusSession(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var v struct {
		SessionID string `json:"session_id"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	return v.SessionID
}

// PricedCall is one call as the dollar figures read it.
type PricedCall struct {
	TS             int64
	Side           int
	Model, Account string
	USD            float64
}

// Stretch is a run of an agent's work: calls no more than IdleGapS apart, from Start to End, what they cost after the first (the first
// call's cost belongs to the time before it), and the model and account most of its own calls ran on.
type Stretch struct {
	Start, End     int64
	USD            float64
	Model, Account string
}

// PerMin is the stretch's dollars per minute of work.
func (s Stretch) PerMin() float64 { return s.USD / (float64(s.End-s.Start) / 60) }

// Stretches cuts one agent's calls, in time order, into stretches of at least SegMinS of work: a gap longer than IdleGapS ends one, and
// one reaching SegMaxS is closed and the next begins at its last call. Only rising totals exist here, so a session's restart is a new
// session's calls, never a fall.
func Stretches(calls []PricedCall) []Stretch {
	var out []Stretch
	var open []PricedCall
	flush := func() {
		if len(open) < 2 || open[len(open)-1].TS-open[0].TS < SegMinS {
			return
		}
		s := Stretch{Start: open[0].TS, End: open[len(open)-1].TS}
		models, accts := map[string]int{}, map[string]int{}
		for i, c := range open {
			if i > 0 {
				s.USD += c.USD
			}
			if c.Side == 0 {
				models[c.Model]++
			}
			accts[c.Account]++
		}
		s.Model, s.Account = mostOf(models), mostOf(accts)
		out = append(out, s)
	}
	for _, c := range calls {
		if len(open) > 0 && c.TS-open[len(open)-1].TS > IdleGapS {
			flush()
			open = nil
		}
		open = append(open, c)
		if c.TS-open[0].TS >= SegMaxS {
			flush()
			open = []PricedCall{c}
		}
	}
	flush()
	return out
}

func mostOf(m map[string]int) string {
	best, n := "", 0
	for k, v := range m {
		if v > n || (v == n && k < best) {
			best, n = k, v
		}
	}
	return best
}

// DollarSample is one stretch of one agent: when it ended, the rate, and the model, effort and account it ran on.
type DollarSample struct {
	T          int64   `json:"t"`
	R          float64 `json:"r"` // USD per minute
	Agent      string  `json:"agent"`
	M, E, Acct string
}

// DollarPace is the pooled dollar samples, oldest first, across every account.
type DollarPace struct {
	At               int64          `json:"at"`
	Samples          []DollarSample `json:"samples"`
	FreshStartTokens *int64         `json:"fresh_start_tokens,omitempty"`
}

// Rate is what one agent of model spends per minute of work: the median of the latest Keep samples of its model's family (an alias such
// as opus and an id such as claude-opus-5-5 are one family), else of all agents', else the starting value; with where it came from and
// how many samples stand behind it. Effort is no tier: it rides on each sample only.
func (p *DollarPace) Rate(model string) (float64, string, int) {
	pick := func(match func(DollarSample) bool) (float64, int, bool) {
		return latestMedian(p.Samples, match, func(s DollarSample) float64 { return s.R })
	}
	if model != "" {
		if m, n, ok := pick(func(s DollarSample) bool { return SameFamily(s.M, model) }); ok {
			return m, model, n
		}
	}
	if m, n, ok := pick(func(DollarSample) bool { return true }); ok {
		return m, "all agents", n
	}
	return TypicalAgentUSDPerMin, "starting value", 0
}

// scanPriced reads one pricedCols row.
func scanPriced(rows *sql.Rows) (agent string, c PricedCall, t Tokens, reported *float64, err error) {
	err = rows.Scan(&agent, &c.TS, &c.Side, &c.Model, &c.Account, &t.Inp, &t.CC, &t.CR, &t.Out, &t.Thinking, &t.CC1h, &reported)
	return
}

// priced reads the calls charged to an agent in (lo, hi], priced, by agent in time order.
func priced(q db.Q, table []priceEntry, query sqltext.SQL, args ...any) (map[string][]PricedCall, error) {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]PricedCall{}
	for rows.Next() {
		agent, c, t, reported, err := scanPriced(rows)
		if err != nil {
			return nil, err
		}
		cost, ok := callCost(c.Model, t, table, reported)
		if !ok {
			continue
		}
		c.USD = cost
		out[agent] = append(out[agent], c)
	}
	return out, rows.Err()
}

const pricedCols = "agent, ts, side, model, account, inp, cc, cr, out, thinking, cc1h, reported_usd"

// pricedColsOf is pricedCols of the table named t.
func pricedColsOf(t sqltext.SQL) sqltext.SQL {
	cols := sqltext.Split(pricedCols, ", ")
	for i, c := range cols {
		cols[i] = t + "." + c
	}
	return sqltext.Join(cols, ", ")
}

// RefreshDollarPace keeps the dollar samples and fresh session median from the last PaceWindowS of calls, at most every RefreshEveryS.
func (e *Env) RefreshDollarPace(q db.Q, now int64, force bool) error {
	if !force {
		if p, err := LoadDollarPace(q); err != nil || now-p.At < RefreshEveryS {
			return err
		}
	}
	by, err := priced(q, InputPrices, "SELECT "+pricedCols+" FROM token_calls WHERE agent <> '' AND ts > ? ORDER BY ts, rowid", now-PaceWindowS)
	if err != nil {
		return err
	}
	fresh, err := freshFirstCall(q, now-PaceWindowS)
	if err != nil {
		return err
	}
	p := DollarPace{At: now, Samples: []DollarSample{}, FreshStartTokens: &fresh}
	for agent, calls := range by {
		_, effort, _ := e.kindOf(agent)
		for _, s := range Stretches(calls) {
			p.Samples = append(p.Samples, DollarSample{T: s.End, R: s.PerMin(), Agent: agent, M: s.Model, E: effort, Acct: s.Account})
		}
	}
	sort.SliceStable(p.Samples, func(i, j int) bool { return p.Samples[i].T < p.Samples[j].T })
	if len(p.Samples) > KeepTotal {
		p.Samples = p.Samples[len(p.Samples)-KeepTotal:]
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return db.SetMeta(q, dollarPaceMeta, string(b))
}

// LoadDollarPace is the kept dollar samples; none yet is an empty pace.
func LoadDollarPace(q db.Q) (*DollarPace, error) {
	raw, _, err := db.Meta(q, dollarPaceMeta)
	if err != nil {
		return nil, err
	}
	p := &DollarPace{}
	if raw != "" && json.Unmarshal([]byte(raw), p) != nil {
		p = &DollarPace{} // an unreadable pace is recomputed on the next refresh
	}
	return p, nil
}

// Spend is what a task cost: dollars, minutes of work, and the dollars by agent and by model.
type UnpricedTokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

type Spend struct {
	USD            float64            `json:"usd"`
	Minutes        float64            `json:"minutes"`
	ByAgent        map[string]float64 `json:"by_agent"`
	ByModel        map[string]float64 `json:"by_model"`
	UnpricedTokens UnpricedTokens     `json:"unpriced_tokens"`
	hasCalls       bool
}

func (s *Spend) add(o *Spend) {
	s.USD += o.USD
	s.Minutes += o.Minutes
	s.UnpricedTokens.Input += o.UnpricedTokens.Input
	s.UnpricedTokens.Output += o.UnpricedTokens.Output
	s.UnpricedTokens.CacheRead += o.UnpricedTokens.CacheRead
	s.UnpricedTokens.CacheWrite += o.UnpricedTokens.CacheWrite
	for k, v := range o.ByAgent {
		s.ByAgent[k] += v
	}
	for k, v := range o.ByModel {
		s.ByModel[k] += v
	}
	s.hasCalls = s.hasCalls || o.hasCalls
}

func newSpend() *Spend { return &Spend{ByAgent: map[string]float64{}, ByModel: map[string]float64{}} }

// TaskSpend is what each task in ids cost, its open and closed children's included, at any depth: every call charged to it, and as
// minutes each gap of no more than IdleGapS between two of one agent's calls that were both this task's - a gap that ends or begins on
// another task belongs to neither, so no minute is counted twice up a parent chain. A task with no calls charged under it is absent.
func (e *Env) TaskSpend(q db.Q, ids []int64) (map[int64]*Spend, error) {
	if len(ids) == 0 {
		return map[int64]*Spend{}, nil
	}
	children := map[int64][]int64{}
	rows, err := q.Query("SELECT id, parent_task FROM tasks WHERE parent_task IS NOT NULL")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, p int64
		if err := rows.Scan(&id, &p); err != nil {
			rows.Close()
			return nil, err
		}
		children[p] = append(children[p], id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	subtree := map[int64][]int64{} // each asked task and every task under it
	want := map[int64]bool{}
	for _, id := range ids {
		seen := map[int64]bool{}
		for todo := []int64{id}; len(todo) > 0; todo = todo[1:] {
			if at := todo[0]; !seen[at] {
				seen[at], want[at] = true, true
				subtree[id] = append(subtree[id], at)
				todo = append(todo, children[at]...)
			}
		}
	}
	args := make([]any, 0, len(want))
	for tid := range want {
		args = append(args, tid)
	}
	// prev is the agent's call just before this one, on whatever task: the (agent, ts) index of each store finds it, and SQLite merges
	// the stores' answers. It does so only for this shape: the tasks' calls made first (MATERIALIZED), and an ORDER BY of a column the
	// lookup itself selects (a store's index gives its calls of one second newest row first). Anything else reads every call of every store.
	const prev = " FROM token_calls p WHERE p.agent <> '' AND p.agent = c.agent AND p.ts <= c.ts AND p.rowid <> c.id ORDER BY p.ts DESC LIMIT 1)"
	rows, err = q.Query(string("WITH c AS MATERIALIZED (SELECT rowid AS id, task_id, "+pricedCols+" FROM token_calls WHERE task_id IN ("+
		sqltext.Marks(len(want))+")) SELECT c.task_id, "+pricedColsOf("c")+", (SELECT p.ts"+prev+
		", (SELECT task_id FROM (SELECT p.task_id, p.ts"+prev+") FROM c"), args...)
	if err != nil {
		return nil, err
	}
	own := map[int64]*Spend{}
	for rows.Next() {
		var tid int64
		var agent string
		var c PricedCall
		var t Tokens
		var reported *float64
		var prevTS, prevTask *int64
		if err := rows.Scan(&tid, &agent, &c.TS, &c.Side, &c.Model, &c.Account, &t.Inp, &t.CC, &t.CR, &t.Out, &t.Thinking, &t.CC1h, &reported, &prevTS, &prevTask); err != nil {
			rows.Close()
			return nil, err
		}
		s := own[tid]
		if s == nil {
			s = newSpend()
			own[tid] = s
		}
		usd, isPriced := callCost(c.Model, t, InputPrices, reported)
		s.USD += usd
		s.ByAgent[agent] += usd
		if isPriced {
			s.ByModel[c.Model] += usd
		} else {
			s.UnpricedTokens.Input += t.Inp
			s.UnpricedTokens.Output += t.Out
			s.UnpricedTokens.CacheRead += t.CR
			s.UnpricedTokens.CacheWrite += t.CC
		}
		s.hasCalls = true
		if prevTS != nil && prevTask != nil && *prevTask == tid && c.TS-*prevTS <= IdleGapS {
			s.Minutes += float64(c.TS-*prevTS) / 60
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[int64]*Spend{}
	for _, id := range ids {
		total := newSpend()
		for _, tid := range subtree[id] {
			if s := own[tid]; s != nil {
				total.add(s)
			}
		}
		if total.hasCalls {
			out[id] = total
		}
	}
	return out, nil
}
