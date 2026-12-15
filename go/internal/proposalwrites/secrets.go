package proposalwrites

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/protocol/rpc"
)

// secrets.list, secret.set and secret.remove: the founder's secrets by name, never a value (kit/secrets).

// secretScope is the scope p names and the target that keeps its secrets (team.EnvTarget).
func (e *Env) secretScope(p map[string]any) (scope, target string, err error) {
	for _, s := range []string{settingsreg.Device, settingsreg.Account} {
		if _, has := p[s]; has {
			return "", "", rpc.BadRequestError("a secret is kept at the cluster, a workspace or an agent", s, rpc.InvalidParams)
		}
	}
	scope, name, err := settingsreg.ScopeParam(p)
	if err != nil {
		return "", "", settingsreg.CallError(err)
	}
	target, err = e.Settings.Target(scope, name)
	if err != nil {
		return "", "", settingsreg.CallError(err)
	}
	target, err = team.EnvTarget(e.DB, scope, target)
	return scope, target, err
}

func (e *Env) secretsListMethod(_ *rpc.Conn, p map[string]any) (any, error) {
	scope, target, err := e.secretScope(p)
	if err != nil {
		return nil, err
	}
	store := secrets.New(e.Home)
	var got []secrets.Entry
	switch scope {
	case settingsreg.Agent:
		id, in, werr := team.AgentWorkspace(e.DB, target)
		if werr != nil {
			return nil, werr
		}
		ws := ""
		if in {
			ws = strconv.FormatInt(id, 10)
		}
		got, err = store.For(target, ws)
	case settingsreg.Workspace:
		got, err = store.For("", target)
	default:
		got, err = store.List()
	}
	if err != nil {
		return nil, err
	}
	names, err := e.workspaceNames()
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(got))
	for _, s := range got {
		t := s.Target
		if s.Scope == secrets.Workspace {
			t = names[t]
		}
		out = append(out, map[string]any{"name": s.Name, "scope": s.Scope, "target": t, "set_at": time.Unix(s.SetAt, 0).UTC().Format(time.RFC3339)})
	}
	return map[string]any{"secrets": out}, nil
}

func (e *Env) workspaceNames() (map[string]string, error) {
	rows, err := e.DB.Query("SELECT id, name FROM workspaces")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id int64
		var n string
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[strconv.FormatInt(id, 10)] = n
	}
	return out, rows.Err()
}

func (e *Env) secretSetMethod(_ *rpc.Conn, p map[string]any) (any, error) {
	return e.secretWrite(p, true)
}

func (e *Env) secretRemoveMethod(_ *rpc.Conn, p map[string]any) (any, error) {
	return e.secretWrite(p, false)
}

// secretWrite keeps or deletes one secret. The method keeps no reply (Unkept): a reply kept for a retry is kept with its params.
func (e *Env) secretWrite(p map[string]any, set bool) (any, error) {
	name, _ := p["name"].(string)
	value, _ := p["value"].(string)
	if set && (value == "" || strings.ContainsRune(value, 0)) {
		return nil, rpc.BadRequestError("value is the secret: not empty, and no NUL", "value", rpc.InvalidParams)
	}
	scope, target, err := e.secretScope(p)
	if err != nil {
		return nil, err
	}
	store := secrets.New(e.Home)
	if set {
		err = store.Set(scope, target, name, value)
	} else {
		err = store.Remove(scope, target, name)
	}
	switch {
	case errors.Is(err, protected.ErrNotTheFounder):
		return nil, rpc.Refused(err.Error(), "role", "")
	case errors.Is(err, secrets.ErrBadName):
		return nil, rpc.BadRequestError(err.Error(), "name", rpc.InvalidParams)
	case err != nil:
		return nil, err
	}
	said := fmt.Sprintf("%s kept for the %s", name, scope)
	if !set {
		said = fmt.Sprintf("%s removed from the %s", name, scope)
	}
	return map[string]any{"accepted": true, "said": said}, nil
}
