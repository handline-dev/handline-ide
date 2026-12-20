package proposalwrites

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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
		got, err = inForce(store, target, ws)
	case settingsreg.Workspace:
		got, err = inForce(store, "", target)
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
		out = append(out, map[string]any{"name": s.Name, "scope": s.Scope, "target": t, "runs_only": s.Runs, "set_at": time.Unix(s.SetAt, 0).UTC().Format(time.RFC3339)})
	}
	return map[string]any{"secrets": out}, nil
}

// secretsInForce are the secrets kept for scope's target (a settings target), there or at a wider scope, for its sessions or runs.
func (e *Env) secretsInForce(scope, target string) ([]secrets.Entry, error) {
	store := secrets.New(e.Home)
	switch scope {
	case settingsreg.Agent:
		key, err := team.EnvTarget(e.DB, scope, target)
		if err != nil {
			return nil, err
		}
		id, in, err := team.AgentWorkspace(e.DB, key)
		if err != nil {
			return nil, err
		}
		ws := ""
		if in {
			ws = strconv.FormatInt(id, 10)
		}
		return inForce(store, key, ws)
	case settingsreg.Workspace:
		return inForce(store, "", target)
	}
	all, err := store.List()
	var out []secrets.Entry
	for _, s := range all {
		if s.Scope == secrets.Cluster {
			out = append(out, s)
		}
	}
	return out, err
}

// inForce is the secrets in force for an agent's sessions and then those for its runs only, which its run proposals may name.
func inForce(store secrets.Store, agent, ws string) ([]secrets.Entry, error) {
	got, err := store.For(agent, ws)
	if err != nil {
		return nil, err
	}
	runs, err := store.RunsFor(agent, ws)
	return append(got, runs...), err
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

// valueProblem is why value cannot be kept as a secret, or "". A binary file read as text holds a NUL or the replacement character
// where its bytes are not UTF-8: refused, not kept altered.
func valueProblem(value string) string {
	if strings.ContainsRune(value, 0) || strings.ContainsRune(value, utf8.RuneError) {
		return "is not text: a binary file cannot be kept as a secret; keep its text form (a .p8 key is text)"
	}
	return ""
}

func (e *Env) secretSetMethod(_ *rpc.Conn, p map[string]any) (any, error) {
	return e.secretWrite(p, true)
}

func (e *Env) secretRemoveMethod(_ *rpc.Conn, p map[string]any) (any, error) {
	return e.secretWrite(p, false)
}

// secretModeMethod is secret.mode: it moves a kept secret between the agents' sessions and runs only, its value never leaving the store.
func (e *Env) secretModeMethod(_ *rpc.Conn, p map[string]any) (any, error) {
	name, _ := p["name"].(string)
	runs, ok := p["runs_only"].(bool)
	if !ok {
		return nil, rpc.BadRequestError("runs_only is true for runs only, false for the agents' sessions", "runs_only", rpc.InvalidParams)
	}
	scope, target, err := e.secretScope(p)
	if err != nil {
		return nil, err
	}
	secretSaveMu.Lock()
	defer secretSaveMu.Unlock()
	err = secrets.New(e.Home).SetMode(scope, target, name, runs)
	switch {
	case errors.Is(err, protected.ErrNotTheFounder):
		return nil, rpc.Refused(err.Error(), "role", "")
	case errors.Is(err, secrets.ErrBadName):
		return nil, rpc.BadRequestError(err.Error(), "name", rpc.InvalidParams)
	case errors.Is(err, secrets.ErrNotKept):
		return nil, rpc.Refused(fmt.Sprintf("%s is not kept for the %s: keep it first", name, scope), "state", "")
	case err != nil:
		return nil, err
	}
	said := fmt.Sprintf("%s reaches the %s's sessions", name, scope)
	if runs {
		said = fmt.Sprintf("%s is kept for the %s's runs only", name, scope)
	}
	return map[string]any{"accepted": true, "said": said}, nil
}

// secretWrite keeps or deletes one secret. The method keeps no reply (Unkept): a reply kept for a retry is kept with its params.
func (e *Env) secretWrite(p map[string]any, set bool) (any, error) {
	name, _ := p["name"].(string)
	value, _ := p["value"].(string)
	runs, _ := p["runs_only"].(bool)
	if set && value == "" {
		return nil, rpc.BadRequestError("value is the secret: not empty", "value", rpc.InvalidParams)
	}
	if why := valueProblem(value); set && why != "" {
		return nil, rpc.BadRequestError("value "+why, "value", rpc.InvalidParams)
	}
	scope, target, err := e.secretScope(p)
	if err != nil {
		return nil, err
	}
	store := secrets.New(e.Home)
	secretSaveMu.Lock() // an answer to a secret proposal that is put back never puts back over this
	defer secretSaveMu.Unlock()
	if set {
		err = store.Set(scope, target, name, value, runs)
	} else {
		err = store.Remove(scope, target, name, runs)
	}
	switch {
	case errors.Is(err, protected.ErrNotTheFounder):
		return nil, rpc.Refused(err.Error(), "role", "")
	case errors.Is(err, secrets.ErrBadName):
		return nil, rpc.BadRequestError(err.Error(), "name", rpc.InvalidParams)
	case err != nil:
		return nil, err
	}
	where := "the " + scope
	if runs {
		where += "'s runs only"
	}
	said := fmt.Sprintf("%s kept for %s", name, where)
	if !set {
		said = fmt.Sprintf("%s removed from %s", name, where)
	}
	return map[string]any{"accepted": true, "said": said}, nil
}
