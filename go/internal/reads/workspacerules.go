package reads

import (
	"context"
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// workspaceRules is workspace.rules: the kept rules in force for a workspace, or for the one an agent is in (its own beating the machine's),
// or the machine's alone.
func (e *Env) workspaceRules(c *rpc.Conn, params map[string]any) (any, error) {
	ws := int64(team.MachineRules)
	who, named := params["workspace"].(string)
	if agent, _ := params["agent"].(string); !named && agent != "" {
		if t, err := team.LoadTeam(e.Home); err == nil {
			who, named = t.TeamOf(agent), t.TeamOf(agent) != ""
		}
	}
	if named {
		var q sqltext.SQL = "SELECT id FROM workspaces WHERE name = ?"
		arg := any(who)
		if k, n, ok := actor.Parse(who); ok && k == actor.Workspace {
			q, arg = "SELECT id FROM workspaces WHERE id = ?", n
		}
		if err := e.DB.QueryRowContext(context.Background(), string(q), arg).Scan(&ws); errors.Is(err, sql.ErrNoRows) {
			nf := rpc.NotFoundError("no workspace " + who)
			nf.Data = map[string]any{"what": "workspace", "name": who}
			return nil, nf
		} else if err != nil {
			return nil, err
		}
	}
	rules, err := team.KeptRules(e.DB, ws)
	if err != nil {
		return nil, err
	}
	out := []any{}
	res := map[string]any{}
	for _, r := range rules {
		if v, _ := r.Value.(string); r.Key == team.RuleLandBy && len(team.Landers(v)) > 1 {
			res["land_folders"] = team.NewRosterOn(e.DB, e.Home).LanderFolders(v) // where each lands: a push is allowed to its repository's lander
		}
		out = append(out, map[string]any{"key": r.Key, "value": r.Value, "on": team.RuleOn(r.Value), "source": r.Source, "set_by": r.SetBy, "set_at": r.SetAt})
	}
	res["rules"] = out
	if named {
		text, err := team.RulesText(e.DB, actor.Key(actor.Workspace, ws))
		if err != nil {
			return nil, err
		}
		res["text_bytes"], res["limit_bytes"] = len(text), team.RulesTextLimit
	}
	return res, nil
}
