package proposalwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// workspaceRuleSet is the write of a kept rule on a workspace, or with none the machine default; a null value clears it.
func (e *Env) workspaceRuleSet(c *rpc.Conn, params map[string]any) (any, error) {
	ws, where := int64(team.MachineRules), "the machine default"
	if _, named := params["workspace"]; named {
		w, err := e.workspaceOf(params)
		if err != nil {
			return nil, err
		}
		ws, where = w.id, "workspace "+w.name
	}
	key, _ := params["key"].(string)
	raw, has := params["value"]
	if !has {
		return nil, rpc.BadRequestError("value is the rule's value, or null to clear it", "value", rpc.InvalidParams)
	}
	value, field, why, err := e.ruleValue(e.DB, ws, key, raw)
	if err != nil {
		return nil, err
	}
	if why != "" {
		return nil, rpc.BadRequestError(why, field, rpc.InvalidParams)
	}
	by := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if ws != team.MachineRules {
			if there, err := workspaceThere(tx, ws); err != nil {
				return nil, err
			} else if !there {
				return nil, rpc.NotFoundError(where + " is gone")
			}
		}
		if err := putRule(tx, ws, key, value, by); err != nil {
			return nil, err
		}
		scope, target := settingsreg.Cluster, ""
		if ws != team.MachineRules {
			scope, target = settingsreg.Workspace, strconv.FormatInt(ws, 10)
		}
		if err := settingsreg.Record(tx, scope, target, key, by, time.Now().Unix()); err != nil {
			return nil, err
		}
		done := "set"
		if value == nil {
			done = "cleared"
		}
		return map[string]any{"accepted": true, "said": fmt.Sprintf("%s: %s %s", where, key, done)}, nil
	})
}

// putRule keeps value (from ruleValue) as key's on workspace ws, set by by; nil clears it.
func putRule(tx *sql.Tx, ws int64, key string, value any, by string) error {
	if value == nil {
		return team.ClearRule(tx, ws, key)
	}
	return team.SetRule(tx, ws, key, value, by, time.Now().Unix())
}

func workspaceThere(q db.Q, ws int64) (there bool, err error) {
	err = q.QueryRow("SELECT EXISTS(SELECT 1 FROM workspaces WHERE id = ?)", ws).Scan(&there)
	return there, err
}

// ruleValue is raw as the value key is kept with on workspace ws (a land_by as the agent's key), nil for a nil raw; or why it cannot be,
// and whether the key or the value is at fault.
func (e *Env) ruleValue(q db.Q, ws int64, key string, raw any) (value any, field, why string, err error) {
	d, ok := settingsreg.Lookup(key)
	if !ok || d.Store() != "rule" {
		return nil, "key", team.NotARule(key).Error(), nil
	}
	scope := settingsreg.Workspace
	if ws == team.MachineRules {
		scope = settingsreg.Cluster
	}
	value, why = d.Check(scope, raw)
	if why != "" || value == nil {
		return nil, "value", why, nil
	}
	switch {
	case key == team.RuleAccounts:
		have := paths.ListAccounts(e.Home)
		for _, a := range value.([]string) {
			if !slices.Contains(have, a) {
				return nil, "value", fmt.Sprintf("no account %s (%s)", a, strings.Join(have, ", ")), nil
			}
		}
	case (key == team.RuleLandBy || key == team.RuleScreenCheckBy) && value != "":
		var keys []string
		for _, who := range team.Landers(value.(string)) {
			k, err := addr.Resolve(q, addr.Who{Workspace: ws}, who)
			if _, refused := errors.AsType[*addr.Refusal](err); refused || (err == nil && actor.KindOf(k) != actor.Agent) {
				return nil, "value", "no agent " + who, nil
			} else if err != nil {
				return nil, "", "", err
			}
			keys = append(keys, k)
		}
		if len(keys) == 0 {
			return nil, "value", "no agent in " + value.(string), nil
		}
		if key == team.RuleScreenCheckBy && len(keys) > 1 {
			return nil, "value", key + " names one agent", nil
		}
		value = strings.Join(keys, ",")
	}
	return value, "", "", nil
}
