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
	done := map[string][]int64{}
	var ids []int64
	rows, err = q.Query("SELECT id, owner FROM tasks WHERE done_at > ? AND discarded_at IS NULL", since)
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
		done[owner] = append(done[owner], id)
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
	for owner, tids := range done {
		a := at(owner)
		a.Tasks = len(tids)
		costs := make([]float64, len(tids))
		for i, id := range tids {
			if s := spend[id]; s != nil {
				costs[i] = s.USD
			}
		}
		a.Median = median(costs)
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
