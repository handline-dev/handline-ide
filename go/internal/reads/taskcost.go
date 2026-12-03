package reads

import (
	"sync"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/scheduler/settings"
)

// usualCache keeps each home's usual task costs until a task finishes, one drops out of the week, or the hour turns: reading them prices
// every call of a week's finished tasks, too much for each tasks.list.
var usualCache = struct {
	sync.Mutex
	key  map[string]usualKey
	vals map[string]map[string]float64
}{key: map[string]usualKey{}, vals: map[string]map[string]float64{}}

type usualKey struct{ hour, last, n int64 }

// usual is each agent's usual task cost now (usage.Env.Usual).
func (e *Env) usual() (map[string]float64, error) {
	now := time.Now().Unix()
	k := usualKey{hour: now / 3600}
	if err := e.DB.QueryRow("SELECT COALESCE(MAX(done_at), 0), COUNT(*) FROM tasks WHERE done_at > ? AND discarded_at IS NULL",
		now-usage.UsualWindowS).Scan(&k.last, &k.n); err != nil {
		return nil, err
	}
	usualCache.Lock() // held while it reads: readers at a miss wait for the one read, not each make their own
	defer usualCache.Unlock()
	if v, ok := usualCache.vals[e.Home]; ok && usualCache.key[e.Home] == k {
		return v, nil
	}
	v, err := e.usageEnv().Usual(e.DB, now)
	if err != nil {
		return nil, err
	}
	usualCache.key[e.Home], usualCache.vals[e.Home] = k, v
	return v, nil
}

// costFields reads what a task's cost line shows: its assignee's usual, and whether it runs above it by that agent's cost_ask_times.
type costFields struct {
	usual map[string]float64
	set   *settings.Settings
	times map[string]int64
}

func (e *Env) costFields() (*costFields, error) {
	u, err := e.usual()
	if err != nil {
		return nil, err
	}
	return &costFields{usual: u, set: &settings.Settings{Home: e.Home, Roster: team.NewRoster(e.Home)}, times: map[string]int64{}}, nil
}

// fill puts usual_usd, above and cost_reason on task, row t, which spent spent (nil: nothing).
func (c *costFields) fill(task map[string]any, t row, spent *usage.Spend) {
	owner := t.str("owner")
	task["usual_usd"], task["above"], task["cost_reason"] = nil, false, t.strOrNil("cost_reason")
	usual, has := c.usual[owner]
	if !has {
		return
	}
	task["usual_usd"] = usual
	times, read := c.times[owner]
	if !read {
		times = c.set.CostAskTimes(owner)
		c.times[owner] = times
	}
	task["above"] = Above(spent, usual, times)
}

// Above is whether a task that spent spent runs past times its usual cost: never with times 0, no usual or no spend.
func Above(spent *usage.Spend, usual float64, times int64) bool {
	return times > 0 && usual > 0 && spent != nil && spent.USD > float64(times)*usual
}
