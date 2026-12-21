package reads

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

var validEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// optionsRole is the first line of the role that is not its own title, as one line of at most 200 characters.
func (e *Env) optionsRole(name string) string {
	b, err := team.AgentInstruction(e.DB, name, db.PartRole)
	if err != nil {
		return ""
	}
	var lines []string
	for _, ln := range strings.Split(b, "\n") {
		if strings.TrimSpace(ln) != "" {
			lines = append(lines, strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(ln), "#")))
		}
	}
	if e.DB != nil {
		if _, n, err := paths.AgentNamed(e.DB, name); err == nil && n != "" {
			name = n // the title names the agent, not its key
		}
	}
	pick := ""
	if len(lines) > 1 && strings.HasPrefix(strings.ToLower(lines[0]), strings.ToLower(name)) {
		pick = lines[1]
	} else if len(lines) > 0 {
		pick = lines[0]
	}
	if r := []rune(pick); len(r) > 200 {
		pick = string(r[:200])
	}
	return pick
}

// defaultNames is the name an agent made with no name typed would get in each workspace (names.Plain), by workspace key.
func (e *Env) defaultNames() (map[string]any, error) {
	out := map[string]any{}
	if e.DB == nil {
		return out, nil
	}
	rows, err := e.DB.Query("SELECT id FROM workspaces ORDER BY id")
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		n, err := names.Free(e.DB, names.Agent, id, names.Plain...)
		if err != nil {
			return nil, err
		}
		out[actor.Key(actor.Workspace, id)] = n
	}
	return out, nil
}

// agentOptions is agent.options: what the new-agent form and a model menu offer. tool_models is each tool's models; with agent, tools is
// the tools that agent may move to.
func (e *Env) agentOptions(_ *rpc.Conn, params map[string]any) (any, error) {
	const agentOptional = false
	agent, err := e.chatAgent(params, agentOptional)
	if err != nil {
		return nil, err
	}
	roles := []any{}
	for _, n := range paths.ListAgents(e.Home) {
		roles = append(roles, map[string]any{"name": n, "description": e.optionsRole(n)})
	}
	accts := []any{}
	for _, a := range paths.ListAccounts(e.Home) {
		in, known := e.loginState(a)
		accts = append(accts, map[string]any{"name": a, "login_state": loginName(in, known)})
	}
	defaults, err := e.defaultNames()
	if err != nil {
		return nil, err
	}
	versions, err := e.modelVersions()
	if err != nil {
		return nil, err
	}
	out := map[string]any{"repos": e.repos(), "roles": roles, "models": strs(team.ClaudeFamilies), "model_versions": versions,
		"efforts": strs(validEfforts), "accounts": accts, "default_names": defaults, "tool_models": toolModels(e.Home)}
	if agent != "" {
		tools := e.toolsOf(agent)
		out["tools"], out["move_models"] = tools, e.moveModels(agent, tools)
	}
	return out, nil
}

// moveModels is AgentOptions.move_models: for each of tools but agent's own, the model and effort a move there starts on (team.MoveModel).
func (e *Env) moveModels(agent string, tools []any) []any {
	out := []any{}
	cfg, err := team.NewRoster(e.Home).Read(agent)
	if err != nil {
		return out
	}
	own, model, effort := team.Parts(cfg)
	models := team.ToolModels(e.Home)
	for _, t := range tools {
		to, _ := t.(string)
		if to == own {
			continue
		}
		if m, eff, ok := team.MoveModel(e.Home, models, own, model, effort, to); ok {
			out = append(out, map[string]any{"tool": to, "model": m.ID, "effort": eff})
		}
	}
	return out
}

// toolModels is every tool's models (team.ToolModels), Claude Code's first and then by vendor: each with its tool and the tool's title.
func toolModels(home string) []any {
	models := team.ToolModels(home)
	vendors := slices.Sorted(maps.Keys(models))
	slices.SortStableFunc(vendors, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	out := []any{}
	for _, v := range vendors {
		for _, m := range models[v] {
			out = append(out, map[string]any{"tool": v, "tool_title": team.ToolTitle(v), "id": m.ID, "name": m.Name, "family": m.Family,
				"version": m.Version, "efforts": strs(m.Efforts), "default_effort": m.DefaultEffort, "short": m.Short})
		}
	}
	return out
}

// rank puts the default vendor first.
func rank(vendor string) int {
	if vendor == team.DefaultVendor {
		return 0
	}
	return 1
}

// toolsOf is the tools agent may move to (Tools), its own alone when no one can say.
func (e *Env) toolsOf(agent string) []any {
	if e.Tools != nil {
		if tools := e.Tools(agent); tools != nil {
			return strs(tools)
		}
	}
	cfg, err := team.NewRoster(e.Home).Read(agent)
	if err != nil {
		return []any{}
	}
	own, _, _ := team.Parts(cfg)
	return []any{own}
}

// modelVersionRe takes the version from a model id: claude-opus-5-5 and claude-haiku-4-5-20251001 give 5-5 and 4-5.
var modelVersionRe = regexp.MustCompile(`^claude-[a-z]+-(\d+(?:-\d{1,2})?)(?:-|\[|$)`)

// modelVersions is, by family, the version its newest recorded call ran ("5.5"); a family never run is left out.
func (e *Env) modelVersions() (map[string]any, error) {
	rows, err := e.DB.Query(`SELECT model, MAX(ts) FROM token_calls GROUP BY model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, newest := map[string]any{}, map[string]int64{}
	for rows.Next() {
		var id string
		var ts int64
		if err := rows.Scan(&id, &ts); err != nil {
			return nil, err
		}
		for _, f := range team.ClaudeFamilies {
			m := modelVersionRe.FindStringSubmatch(id)
			if m == nil || !strings.HasPrefix(id, "claude-"+f+"-") {
				continue
			}
			if old, ok := newest[f]; !ok || ts > old {
				newest[f], out[f] = ts, strings.ReplaceAll(m[1], "-", ".")
			}
		}
	}
	return out, rows.Err()
}

func strs(xs []string) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func loginName(in, known bool) string {
	switch {
	case !known:
		return "unknown"
	case in:
		return "ok"
	}
	return "needs_login"
}
