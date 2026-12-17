package reads

import (
	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/kit/paths"
)

// WeekLeftPct is DaemonStatus.week_left_pct: stats.outlook's budget.left_pct now, at two places, or nil when no account counts.
func (e *Env) WeekLeftPct(now int64) any {
	bs, _ := e.weekBudgets(now)
	if t := usage.TotalOf(bs); t.LeftPct != nil {
		return round(*t.LeftPct, 2)
	}
	return nil
}

// WeekShort is DaemonStatus.week_short: whether the accounts together run out within the week ahead, as stats.outlook's pool guesses it.
func (e *Env) WeekShort(now int64) bool { return e.weekPool(now).RunsOut != nil }

// weekPool is the guess stats.outlook makes at now for the accounts listed; none when their samples cannot be read. Whether an account
// is logged out is its last sample's word: the health check asks every few seconds, and asking a vendor's tool starts a process.
func (e *Env) weekPool(now int64) usage.Pool {
	use, err := e.weekUse(now)
	if err != nil {
		return usage.Pool{}
	}
	bs, cfg := e.weekBudgets(now)
	listed := paths.ListAccounts(e.Home)
	return usage.PoolOf(use, listed, now, endsOf(cfg, listed), nil, usage.WeightsOf(bs))
}

// weekBudgets are the metered accounts' weeks in plan money, and the config they were read with.
func (e *Env) weekBudgets(now int64) ([]usage.AccountBudget, usage.Config) {
	ue := &usage.Env{Home: e.Home, Now: func() float64 { return float64(now) }}
	cfg := ue.CurrentConfig()
	ue.Config = func() usage.Config { return cfg } // read once, not again for each account
	var bs []usage.AccountBudget
	for _, a := range paths.ListAccounts(e.Home) {
		if st := ue.Read(a); !st.Unmetered {
			bs = append(bs, e.accountBudget(cfg, a, st, now))
		}
	}
	return bs, cfg
}

// weekUse is what the accounts' weeks used as of now.
func (e *Env) weekUse(now int64) (usage.WeekUse, error) {
	l := e.Weeks
	if l == nil {
		l = &WeekLog{}
	}
	return l.At(e.DB, now)
}
