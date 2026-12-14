package usage

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/handline/handline/go/data/db"
)

// WeekSpend is what the calls since a time cost at list price: the total, by model family, and each agent's spend with the tasks it
// finished in that time and the median of what they cost.
type WeekSpend struct {
	Since   int64
	USD     float64
	ByModel map[string]float64
	Agents  []AgentWeek
}

// AgentWeek is one agent's part: its spend, its tasks done since then, and their median cost (TaskSpend: children included); Median is
// 0 with no task done.
type AgentWeek struct {
	Agent  string
	USD    float64
	Tasks  int
	Median float64
}

// WeekStart is the start of now's week in its own zone: Monday, 00:00.
func WeekStart(now time.Time) time.Time {
	day := (int(now.Weekday()) + 6) % 7
	y, m, d := now.Date()
	return time.Date(y, m, d-day, 0, 0, 0, 0, now.Location())
}

// Family is a model's family word: claude-opus-5-5 is opus; a name it cannot read is itself.
func Family(model string) string {
	name := strings.TrimPrefix(model, "claude-")
	for i := 1; i < len(name); i++ {
		if name[i-1] == '-' && unicode.IsDigit(rune(name[i])) {
			return name[:i-1]
		}
	}
	return name
}

// SameFamily is whether models a and b are one family whatever their spelling: an alias (opus, Opus, opus[1m]) and an id
// (claude-opus-5-5) are; an empty model is of no family.
func SameFamily(a, b string) bool {
	fa, _, _ := strings.Cut(Family(a), "[")
	fb, _, _ := strings.Cut(Family(b), "[")
	return fa != "" && strings.EqualFold(fa, fb)
}

// Week is the spend of the calls made after since.
func (e *Env) Week(q db.Q, since int64) (*WeekSpend, error) {
	table := e.prices()
	out := &WeekSpend{Since: since, ByModel: map[string]float64{}}
	per := map[string]*AgentWeek{}
	at := func(agent string) *AgentWeek {
		if per[agent] == nil {
			per[agent] = &AgentWeek{Agent: agent}
		}
		return per[agent]
	}
	rows, err := q.Query("SELECT "+pricedCols+" FROM token_calls WHERE ts > ? ORDER BY ts, rowid", since)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var agent string
		var c PricedCall
		var t Tokens
		if err := rows.Scan(&agent, &c.TS, &c.Side, &c.Model, &c.Account, &t.Inp, &t.CC, &t.CR, &t.Out, &t.Thinking, &t.CC1h); err != nil {
			rows.Close()
			return nil, err
		}
		usd := Cost(c.Model, t, table)
		out.USD += usd
		out.ByModel[Family(c.Model)] += usd
		if agent != "" {
			at(agent).USD += usd
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	done, err := e.DoneMedians(q, since)
	if err != nil {
		return nil, err
	}
	for owner, d := range done {
		a := at(owner)
		a.Tasks, a.Median = d.Tasks, d.Median
	}
	for _, a := range per {
		out.Agents = append(out.Agents, *a)
	}
	sort.Slice(out.Agents, func(i, j int) bool {
		if out.Agents[i].USD != out.Agents[j].USD {
			return out.Agents[i].USD > out.Agents[j].USD
		}
		return out.Agents[i].Agent < out.Agents[j].Agent
	})
	return out, nil
}

// UsualWindowS is how far back a task's usual cost looks: the tasks its holder finished in the last week.
const UsualWindowS = 7 * 24 * 3600

// Done is an agent's tasks finished in a time and the median of what they cost (TaskSpend: children included).
type Done struct {
	Tasks  int
	Median float64
}

// DoneMedians is each owner's tasks finished after since, not discarded, and their median cost.
func (e *Env) DoneMedians(q db.Q, since int64) (map[string]Done, error) {
	return e.doneMedians(q, since, false)
}

// doneMedians is DoneMedians; paid leaves out a task no call was charged to.
func (e *Env) doneMedians(q db.Q, since int64, paid bool) (map[string]Done, error) {
	byOwner := map[string][]int64{}
	var ids []int64
	rows, err := q.Query("SELECT id, owner FROM tasks WHERE done_at > ? AND discarded_at IS NULL", since)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var owner string
		if err := rows.Scan(&id, &owner); err != nil {
			rows.Close()
			return nil, err
		}
		byOwner[owner] = append(byOwner[owner], id)
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	spend, err := e.TaskSpend(q, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Done, len(byOwner))
	for owner, tids := range byOwner {
		costs := make([]float64, 0, len(tids))
		for _, id := range tids {
			if s := spend[id]; s != nil {
				costs = append(costs, s.USD)
			} else if !paid {
				costs = append(costs, 0)
			}
		}
		if len(costs) > 0 {
			out[owner] = Done{Tasks: len(tids), Median: median(costs)}
		}
	}
	return out, nil
}

// Usual is each agent's usual task cost at now: the median of its tasks finished in the last UsualWindowS that any call was charged to, so
// a task done with no work does not pull it to nothing; an agent with none has no entry.
func (e *Env) Usual(q db.Q, now int64) (map[string]float64, error) {
	done, err := e.doneMedians(q, now-UsualWindowS, true)
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(done))
	for a, d := range done {
		out[a] = d.Median
	}
	return out, nil
}

// Day is what the calls in [from, to) cost at list price: the total, and each task's own calls (not its subtasks'); a call with no task
// counts in the total only.
type Day struct {
	USD    float64
	ByTask map[int64]float64
}

// Between is the spend of the calls made in [from, to).
func (e *Env) Between(q db.Q, from, to int64) (*Day, error) {
	table := e.prices()
	out := &Day{ByTask: map[int64]float64{}}
	rows, err := q.Query("SELECT COALESCE(task_id, 0), "+pricedCols+" FROM token_calls WHERE ts >= ? AND ts < ?", from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var agent string
		var c PricedCall
		var t Tokens
		if err := rows.Scan(&tid, &agent, &c.TS, &c.Side, &c.Model, &c.Account, &t.Inp, &t.CC, &t.CR, &t.Out, &t.Thinking, &t.CC1h); err != nil {
			return nil, err
		}
		usd := Cost(c.Model, t, table)
		out.USD += usd
		if tid != 0 {
			out.ByTask[tid] += usd
		}
	}
	return out, rows.Err()
}

// PaidMedian is the tasks of ids that any call was charged to in spend (TaskSpend) and the median of what they cost; none is the zero Done.
func PaidMedian(spend map[int64]*Spend, ids []int64) Done {
	var costs []float64
	for _, id := range ids {
		if s := spend[id]; s != nil {
			costs = append(costs, s.USD)
		}
	}
	if len(costs) == 0 {
		return Done{}
	}
	return Done{Tasks: len(costs), Median: median(costs)}
}
