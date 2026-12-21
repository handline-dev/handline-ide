package reads

import (
	"maps"
	"slices"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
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

// VendorWeek is DaemonStatus.weeks' item: the week of one vendor's accounts together, as stats.outlook's by_vendor has it now.
type VendorWeek struct {
	Vendor  string `json:"vendor"`
	LeftPct any    `json:"left_pct"` // nil when no account counts
	Short   bool   `json:"short"`    // they run out within the week ahead
}

// VendorWeeks is DaemonStatus.weeks: every vendor that has an account, by name.
func (e *Env) VendorWeeks(now int64) []VendorWeek {
	out := []VendorWeek{}
	for _, v := range e.weeksNow(now) {
		w := VendorWeek{Vendor: v.vendor, Short: v.pool.RunsOut != nil}
		if t := usage.TotalOf(v.budgets); t.LeftPct != nil {
			w.LeftPct = round(*t.LeftPct, 2)
		}
		out = append(out, w)
	}
	return out
}

// WeekShort is DaemonStatus.week_short: whether any of the vendors runs short.
func WeekShort(weeks []VendorWeek) bool {
	return slices.ContainsFunc(weeks, func(w VendorWeek) bool { return w.Short })
}

// vendorWeek is one vendor's accounts and the guess of their weeks. Only a person moves an agent to another vendor's, so what one
// vendor's accounts use is never spent from another's.
type vendorWeek struct {
	vendor   string
	accounts []string
	budgets  []usage.AccountBudget // of the metered ones
	weights  usage.WeekWeights
	pool     usage.Pool
}

// readAt is when the newest of its accounts' figures was read, 0 with none.
func (v vendorWeek) readAt() int64 {
	var last int64
	for _, b := range v.budgets {
		if b.ReadAt != nil {
			last = max(last, *b.ReadAt)
		}
	}
	return last
}

// vendorWeeks is accounts by vendor, by the vendors' names, each vendor's guess made of its own accounts' use.
func (e *Env) vendorWeeks(accounts []string, bs []usage.AccountBudget, use usage.WeekUse, now int64, ends, outSince map[string]float64) []vendorWeek {
	by, of := map[string]*vendorWeek{}, map[string]*vendorWeek{} // by vendor, by account
	for _, a := range accounts {
		name := team.AccountVendor(e.Home, a)
		if by[name] == nil {
			by[name] = &vendorWeek{vendor: name}
		}
		of[a] = by[name]
		of[a].accounts = append(of[a].accounts, a)
	}
	for _, b := range bs {
		if v := of[b.Account]; v != nil {
			v.budgets = append(v.budgets, b)
		}
	}
	out := make([]vendorWeek, 0, len(by))
	for _, name := range slices.Sorted(maps.Keys(by)) {
		v := by[name]
		v.weights = usage.WeightsOf(v.budgets)
		v.pool = usage.PoolOf(use, v.accounts, now, ends, outSince, v.weights)
		out = append(out, *v)
	}
	return out
}

// poolTogether is every vendor's accounts in one Pool, each going as its own vendor's guess has it.
func poolTogether(vendors []vendorWeek) usage.Pool {
	all := usage.Pool{Weeks: map[string]usage.PoolWeek{}}
	for _, v := range vendors {
		maps.Copy(all.Weeks, v.pool.Weeks)
	}
	return all
}

// weeksNow is the guess stats.outlook makes at now for the accounts listed; none when their samples cannot be read. Whether an account
// is logged out is its last sample's word: the health check asks every few seconds, and asking a vendor's tool starts a process.
func (e *Env) weeksNow(now int64) []vendorWeek {
	use, err := e.weekUse(now)
	if err != nil {
		return nil
	}
	bs, cfg := e.weekBudgets(now)
	listed := paths.ListAccounts(e.Home)
	return e.vendorWeeks(listed, bs, use, now, endsOf(cfg, listed), nil)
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
