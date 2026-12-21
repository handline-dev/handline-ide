package housekeeping

import (
	"strings"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// LoginCheckEveryS is how often the account stall warnings are refreshed.
const LoginCheckEveryS = 60

// LoginWatch keeps warnings for accounts stalled on errors a login cannot fix, while their subscription is current.
type LoginWatch struct {
	Home    string
	checked int64
}

// Check writes only what changed and removes warnings whose stalls are over.
func (w *LoginWatch) Check(q db.Q, now int64) error {
	if now-w.checked < LoginCheckEveryS {
		return nil
	}
	w.checked = now
	accounts := team.Accounts{Home: w.Home}
	cfg := usage.LoadConfig(w.Home)
	today := time.Unix(now, 0).Format("2006-01-02")
	wanted := map[string]bool{}
	for _, a := range paths.ListAccounts(w.Home) {
		if end := cfg.EndDate(a); end != "" && end < today {
			continue
		}
		stall := accounts.Stalled(a)
		if stall == nil || stall.LoginExpired() {
			continue
		}
		wanted[a] = true
		need := db.LoginNeed{Since: int64(stall.At), Unusable: team.StallWord(stall.Error)}
		if v, _, err := db.Meta(q, db.LoginNeedPrefix+a); err != nil {
			return err
		} else if kept, ok := db.ReadLoginNeed(v); ok && kept.Unusable != "" {
			need.Since = kept.Since
		}
		if err := db.SetLoginNeed(q, a, need); err != nil {
			return err
		}
	}
	names, err := db.MetaNames(q, db.LoginNeedPrefix)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !wanted[strings.TrimPrefix(name, db.LoginNeedPrefix)] {
			if err := db.ClearMeta(q, name); err != nil {
				return err
			}
		}
	}
	return nil
}
