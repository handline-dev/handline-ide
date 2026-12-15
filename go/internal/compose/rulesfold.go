package compose

import (
	"database/sql"
	"math"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

// rulesFoldKey is the setting that turns the rules fold off ("off"); it runs by default.
const rulesFoldKey = "rules_fold"

// rulesFold is the daily fold of each person's comments into their rules, on that person's claude account logged in here and not paused
// with the most headroom; none when no such account has any left, so it never takes what the agents need nor spends another person's
// account or one they paused.
func rulesFold(cfg Config, q *sql.DB, uenv *usage.Env) *rulesfold.Daily {
	home := cfg.Home
	return &rulesfold.Daily{DB: q, Log: cfg.Log, Now: nowOf(cfg.Now),
		On: func() bool { return usage.LoadConfig(home)[rulesFoldKey] != "off" },
		Model: func(person string) (rulesfold.Model, bool) {
			theirs, err := team.AccountsOf(q, person)
			if err != nil {
				cfg.Log("rules fold %s: whose accounts are whose was not read: %v", person, err)
				return nil, false
			}
			best, most := "", math.Inf(-1)
			for _, a := range paths.ListAccounts(home) {
				if !theirs[a] || team.AccountVendor(home, a) != team.DefaultVendor || !(team.Accounts{Home: home}).LoggedIn(a) || uenv.PausedWhy(a) != "" {
					continue
				}
				if h, ok := uenv.Headroom(a); ok && h > 0 && h > most {
					best, most = a, h
				}
			}
			if best == "" {
				return nil, false
			}
			dir, err := team.AccountConfigDir(home, best)
			if err != nil {
				return nil, false
			}
			return rulesfold.Claude(cfg.CLI, dir, cfg.Env), true
		},
	}
}
