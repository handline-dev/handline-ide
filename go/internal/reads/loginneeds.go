package reads

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

type loginKey struct {
	machine, vendor, pin string
}

type loginGroup struct {
	team.LoginNeed
	key       loginKey
	agents    []string
	stalled   []string
	last      int64
	current   map[string]int
	preferred map[string]int
	eligible  map[string]int
}

func (e *Env) moveLoginNeeds(c *rpc.Conn, params map[string]any) (any, error) {
	workspace, _ := params["workspace"].(string)
	if strings.TrimSpace(workspace) == "" {
		return nil, badParam("workspace is a workspace's key or name", "workspace")
	}
	target, _ := params["machine"].(string)
	if strings.TrimSpace(target) == "" {
		return nil, badParam("machine is a machine's node id", "machine")
	}
	out := []map[string]any{}
	ws, found, err := team.WorkspaceToMove(e.DB, workspace)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, rpc.NotFoundError("workspace not found")
	}
	if ws.Machine != target && viewer(c) != "" {
		groups, err := e.loginGroups(viewer(c), target, ws.ID)
		if err != nil {
			return nil, err
		}
		for _, group := range groups {
			out = append(out, map[string]any{"login_need": group.LoginNeed, "agent_count": len(group.agents)})
		}
	}
	return map[string]any{"needs": out}, nil
}

// loginGroups reads only the viewer's agents. A move considers prospective starts, while Requests considers live held work.
func (e *Env) loginGroups(person, target string, workspace int64) ([]*loginGroup, error) {
	if e.LoginNeedFor == nil {
		return nil, nil
	}
	where := "(COALESCE(s.terminal, '') = '' OR s.state = 'STALLED')"
	args := []any{person}
	if workspace != 0 {
		where = "a.workspace = ?"
		args = append(args, workspace)
	}
	rows, err := query(e.DB, `SELECT a.id, s.account, s.state, COALESCE(
		(SELECT MAX(r.ts) FROM requests r WHERE r.target = 'a' || a.id AND r.typed_at IS NULL), s.updated, 0) AS last
		FROM agents a JOIN people p ON 'p' || p.id = a.owner LEFT JOIN agent_state s ON s.agent = 'a' || a.id
		WHERE a.owner = ? AND p.removed_at IS NULL AND a.enabled = 1 AND `+where+` ORDER BY a.id`, args...)
	if err != nil {
		return nil, err
	}
	out := []*loginGroup{}
	groups := map[loginKey]*loginGroup{}
	for _, row := range rows {
		agent := actor.Key(actor.Agent, row.i("id"))
		need, pin, err := e.LoginNeedFor(agent, person, target)
		if err != nil {
			return nil, err
		}
		if need == nil {
			continue
		}
		key := loginKey{need.Machine, need.Vendor, pin}
		group := groups[key]
		if group == nil {
			group = &loginGroup{key: key, LoginNeed: team.LoginNeed{Machine: need.Machine, Vendor: need.Vendor, Accounts: []string{}},
				current: map[string]int{}, preferred: map[string]int{}, eligible: map[string]int{}}
			groups[key] = group
			out = append(out, group)
		}
		display := e.ShownAs(person, agent)
		if !slices.Contains(group.agents, display) {
			group.agents = append(group.agents, display)
		}
		if row.str("state") == "STALLED" && slices.Contains(need.Accounts, row.str("account")) {
			group.stalled = append(group.stalled, agent)
		}
		group.last = max(group.last, row.i("last"))
		if current := row.str("account"); target != "" && slices.Contains(need.Accounts, current) {
			group.current[current]++
		}
		if len(need.Accounts) > 0 {
			group.preferred[need.Accounts[0]]++
		}
		for _, account := range need.Accounts {
			if group.eligible[account] == 0 {
				group.Accounts = append(group.Accounts, account)
			}
			group.eligible[account]++
		}
	}
	for _, group := range out {
		slices.SortStableFunc(group.Accounts, func(left, right string) int {
			return cmp.Or(cmp.Compare(group.current[right], group.current[left]),
				cmp.Compare(group.preferred[right], group.preferred[left]),
				cmp.Compare(group.eligible[right], group.eligible[left]))
		})
	}
	return out, nil
}

func (e *Env) requestLoginGroups() ([]*loginGroup, error) {
	if e.once != nil && e.once.loginsRead {
		return e.once.logins, nil
	}
	groups, err := e.loginGroups(e.person(), "", 0)
	if err == nil && e.once != nil {
		e.once.logins, e.once.loginsRead = groups, true
	}
	return groups, err
}

func (e *Env) loginRequestRows() ([]map[string]any, error) {
	groups, err := e.requestLoginGroups()
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(groups))
	for _, group := range groups {
		title := "Log in to " + group.Vendor
		if group.key.pin != "" {
			title = "Log in to " + team.AccountLabel(e.DB, group.key.pin)
		}
		row := pendingRow(nil, title, "decide", []int64{}, unread{}, ts(group.last))
		row["source"], row["need"] = "login", NeedDecision
		id := sha256.Sum256([]byte(strings.Join([]string{group.Machine, group.Vendor, group.key.pin}, "\x00")))
		row["id"] = "login-" + hex.EncodeToString(id[:])
		row["login_need"], row["agents"] = group.LoginNeed, group.agents
		rows = append(rows, row)
	}
	return rows, nil
}
