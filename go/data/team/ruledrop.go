package team

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
)

// dropFromRules takes agent (a key) out of the rules that name agents, on every level. A rule left naming none is cleared; one that
// still names another keeps who set it and when.
func dropFromRules(q db.Q, agent string) error {
	rows, err := q.Query("SELECT workspace, key, value, set_by, set_at FROM workspace_settings WHERE key IN (?, ?)", RuleLandBy, RuleScreenCheckBy)
	if err != nil {
		return err
	}
	defer rows.Close()
	type rule struct {
		ws         int64
		key, setBy string
		left       []string
		setAt      int64
	}
	var named []rule
	for rows.Next() {
		var r rule
		var raw, value string
		if err := rows.Scan(&r.ws, &r.key, &raw, &r.setBy, &r.setAt); err != nil {
			return err
		}
		if json.Unmarshal([]byte(raw), &value) != nil || !Lands(value, agent) {
			continue
		}
		r.left = slices.DeleteFunc(Landers(value), func(who string) bool { return who == agent })
		named = append(named, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range named {
		if len(r.left) == 0 {
			err = ClearRule(q, r.ws, r.key)
		} else {
			err = SetRule(q, r.ws, r.key, strings.Join(r.left, ","), r.setBy, r.setAt)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
