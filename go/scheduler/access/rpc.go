package access

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// Emit puts one event on a topic (stream_log), for access.changed.
type Emit func(topic, typ string, data map[string]any) error

// Register adds access.grant, access.list and access.rule_remove. live gives the agent's running session a folder at once and says whether it
// did (nil never does); a grant it did not give applies from the next session.
func Register(srv *rpc.Server, home string, emit Emit, live func(agent, dir string) bool) {
	registerSandbox(srv, home, emit)
	srv.Register("access.grant", rpc.Method{Waits: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		agent, path, err := agentPath(home, p)
		if err != nil {
			return nil, err
		}
		scope, _ := p["scope"].(string)
		if scope != "once" && scope != "always" {
			return nil, rpc.BadRequestError("scope is once or always", "scope", rpc.InvalidParams)
		}
		st, err := os.Stat(path)
		if err != nil {
			e := rpc.NotFoundError("no file or folder at " + path)
			e.Data = map[string]any{"what": "path", "name": path}
			return nil, e
		}
		out, err := changed(c, home, emit, agent, func(tx *sql.Tx) (map[string]any, error) {
			g, err := Put(tx, agent, path, scope, time.Now().Unix())
			return map[string]any{"accepted": true, "grant": g.Map(), "applies_from": "next_session"}, err
		})
		// Kept first, then typed: a write that fails leaves no folder given without its grant. /add-dir takes a folder only.
		if err != nil || live == nil || !st.IsDir() {
			return out, err
		}
		db := c.Server().DB
		if ok, err := Running(db, agent); err != nil || !ok || !live(agent, path) {
			return out, err
		}
		tx, err := db.Begin()
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if err := GivenNow(tx, agent, path); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		out["applies_from"] = "now"
		return out, nil
	}})
	srv.Register("access.list", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		agent, err := agentNamed(home, p)
		if err != nil {
			return nil, err
		}
		gs, err := Grants(c.Server().DB, agent)
		if err != nil {
			return nil, err
		}
		rs, err := ownRules(c.Server().DB, home, agent)
		if err != nil {
			return nil, err
		}
		return map[string]any{"grants": maps(gs), "rules": ruleMaps(rs)}, nil
	}})
	srv.Register("access.rule_remove", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		agent, err := agentNamed(home, p)
		if err != nil {
			return nil, err
		}
		rule, _ := p["rule"].(string)
		if rule == "" {
			return nil, rpc.BadRequestError("rule is the rule as access.list gives it", "rule", rpc.InvalidParams)
		}
		return changed(c, home, emit, agent, func(tx *sql.Tx) (map[string]any, error) {
			owner, err := RuleOwner(tx, agent)
			if err != nil {
				return nil, err
			}
			removed, err := RemoveRule(home, owner, rule)
			return map[string]any{"accepted": true, "removed": removed, "applies_from": "next_session"}, err
		})
	}})
}

// ruleMaps is the rules as the contract's AllowRule.
func ruleMaps(rs []Rule) []map[string]any {
	out := make([]map[string]any, len(rs))
	for i, r := range rs {
		out[i] = map[string]any{"rule": r.Rule, "at": time.Unix(r.At, 0).UTC().Format(time.RFC3339)}
	}
	return out
}

// changed runs a grant or rule change and says the agent's grants and rules after it, as the change left them, on the agents topic.
func changed(c *rpc.Conn, home string, emit Emit, agent string, fn func(tx *sql.Tx) (map[string]any, error)) (map[string]any, error) {
	var now map[string]any
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		out, err := fn(tx)
		if err == nil {
			now, err = Changed(tx, home, agent)
		}
		return out, err
	})
	if err != nil {
		return nil, err
	}
	return out, emit("agents", "access.changed", now)
}

// Changed is the access.changed event for the agent as it stands: its grants and the always-allowed rules its sessions start with.
func Changed(q db.Q, home, agent string) (map[string]any, error) {
	gs, err := Grants(q, agent)
	if err != nil {
		return nil, err
	}
	rs, err := ownRules(q, home, agent)
	if err != nil {
		return nil, err
	}
	return map[string]any{"agent": agent, "grants": maps(gs), "rules": ruleMaps(rs)}, nil
}

func agentNamed(home string, p map[string]any) (string, error) {
	name, _ := p["agent"].(string)
	if name == "" {
		return "", rpc.BadRequestError("agent is an agent's name", "agent", rpc.InvalidParams)
	}
	for _, n := range paths.ListAgents(home) {
		if n == name {
			return name, nil
		}
	}
	e := rpc.NotFoundError("no such agent: " + name)
	e.Data = map[string]any{"what": "agent", "name": name}
	return "", e
}

func agentPath(home string, p map[string]any) (string, string, error) {
	path, _ := p["path"].(string)
	if !strings.HasPrefix(path, "/") || len(path) > 4096 || filepath.Clean(path) != path || textsafe.Oneline(path) != path {
		return "", "", rpc.BadRequestError("path is an absolute path on one line, with no .. part", "path", rpc.InvalidParams)
	}
	agent, err := agentNamed(home, p)
	return agent, path, err
}

// Map is the grant as the contract's Grant.
func (g Grant) Map() map[string]any {
	return map[string]any{"path": g.Path, "scope": g.Scope, "at": time.Unix(g.At, 0).UTC().Format(time.RFC3339)}
}

func maps(gs []Grant) []map[string]any {
	out := make([]map[string]any, len(gs))
	for i, g := range gs {
		out[i] = g.Map()
	}
	return out
}

// ownRules is the rules agent's sessions start with, kept under it or, for a temp, under the agent it was hired from.
func ownRules(q db.Q, home, agent string) ([]Rule, error) {
	owner, err := RuleOwner(q, agent)
	if err != nil {
		return nil, err
	}
	return Rules(home, owner)
}

// registerSandbox adds sandbox.always and sandbox.always_remove: a workspace's always list of sandbox allowances.
func registerSandbox(srv *rpc.Server, home string, emit Emit) {
	srv.Register("sandbox.always", rpc.Method{Read: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		ws, err := workspaceNamed(c.Server().DB, p)
		if err != nil {
			return nil, err
		}
		es, err := SandboxAlways(home, ws)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, len(es))
		for i, e := range es {
			out[i] = map[string]any{"kind": e.Kind, "value": e.Value, "since": time.Unix(e.At, 0).UTC().Format(time.RFC3339)}
		}
		return map[string]any{"entries": out}, nil
	}})
	srv.Register("sandbox.always_remove", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		ws, err := workspaceNamed(c.Server().DB, p)
		if err != nil {
			return nil, err
		}
		kind, _ := p["kind"].(string)
		value, _ := p["value"].(string)
		if kind == "" {
			return nil, rpc.BadRequestError("kind is the entry's kind as sandbox.always gives it", "kind", rpc.InvalidParams)
		}
		removed := false
		out, err := c.Effect(func(*sql.Tx) (map[string]any, error) {
			removed, err = RemoveSandboxAlways(home, ws, kind, value)
			return map[string]any{"accepted": true, "removed": removed}, err
		})
		if err == nil && removed && emit != nil {
			err = emit("agents", "sandbox.always_changed", map[string]any{"workspace": ws})
		}
		return out, err
	}})
}

// workspaceNamed is the key of the workspace p's workspace param names, a key or a name.
func workspaceNamed(q db.Q, p map[string]any) (string, error) {
	name, _ := p["workspace"].(string)
	if kind, _, ok := actor.Parse(name); ok && kind == actor.Workspace {
		return name, nil
	}
	key, err := paths.WorkspaceKeyIn(q, name)
	if err != nil {
		return "", err
	}
	if key == "" {
		e := rpc.NotFoundError("no such workspace: " + name)
		e.Data = map[string]any{"what": "workspace", "name": name}
		return "", e
	}
	return key, nil
}
