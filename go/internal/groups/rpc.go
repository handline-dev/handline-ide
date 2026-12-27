// Package groups serves the groups inside a workspace: their changes, their undo and their history. The rules are data/team's (Group).
package groups

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// Register adds groups.change, groups.undo and groups.changes.
func Register(s *rpc.Server) {
	s.Register("groups.change", rpc.Method{Handler: change})
	s.Register("groups.undo", rpc.Method{Handler: undo})
	s.Register("groups.changes", rpc.Method{Read: true, Handler: changes})
}

// workspaceOf is the workspace p names: not_found for none, refused not_self for an agent of another.
func workspaceOf(q db.Q, c *rpc.Conn, p map[string]any) (int64, error) {
	key, _ := p["workspace"].(string)
	k, id, ok := actor.Parse(key)
	if !ok || k != actor.Workspace {
		return 0, rpc.BadRequestError("workspace is a workspace key, such as w1", "workspace", rpc.InvalidParams)
	}
	if _, found, err := team.WorkspaceMachine(q, id); err != nil {
		return 0, err
	} else if !found {
		return 0, rpc.NotFoundError("no workspace " + key)
	}
	if c.Caller.Kind == "agent" {
		mine, _, err := team.AgentWorkspace(q, c.Caller.Key)
		if err != nil {
			return 0, err
		}
		if mine != id {
			return 0, rpc.Refused("an agent changes and reads only its own workspace's groups", "not_self", "")
		}
	}
	return id, nil
}

// changing is workspaceOf for a change: the owner's, or an agent's of that workspace.
func changing(q db.Q, c *rpc.Conn, p map[string]any) (int64, error) {
	if c.Caller.Kind != "agent" && c.Caller.Role != "owner" {
		return 0, rpc.Refused("the owner and the workspace's agents change its groups", "role", "")
	}
	return workspaceOf(q, c, p)
}

func change(c *rpc.Conn, p map[string]any) (any, error) {
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		ws, err := changing(tx, c, p)
		if err != nil {
			return nil, err
		}
		op, err := opOf(tx, ws, p["op"])
		if err != nil {
			return nil, err
		}
		made, err := team.ChangeGroups(tx, ws, op, c.Caller.Actor(), rpc.Said(p), time.Now().Unix())
		return answer(made, err)
	})
}

func undo(c *rpc.Conn, p map[string]any) (any, error) {
	id, ok := rpc.AsInt(p["change"])
	if !ok {
		return nil, rpc.BadRequestError("change is a change's id", "change", rpc.InvalidParams)
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		ws, err := changing(tx, c, p)
		if err != nil {
			return nil, err
		}
		made, err := team.UndoGroups(tx, ws, id, c.Caller.Actor(), rpc.Said(p), time.Now().Unix())
		if errors.Is(err, sql.ErrNoRows) {
			return nil, rpc.NotFoundError(fmt.Sprintf("no change %d of this workspace's groups", id))
		}
		return answer(made, err)
	})
}

func answer(made team.GroupChange, err error) (map[string]any, error) {
	if team.IsRefusal(err) {
		return nil, rpc.Refused(err.Error(), "state", "")
	}
	if err != nil {
		return nil, err
	}
	out := map[string]any{"change": orNull(made.ID), "said": made.What}
	if made.Made != 0 {
		out["group"] = made.Made
	}
	return out, nil
}

// opOf reads a contract GroupOp, its agents' words as the workspace's agents call each other.
func opOf(q db.Q, ws int64, raw any) (team.GroupOp, error) {
	bad := func(why string) (team.GroupOp, error) {
		return team.GroupOp{}, rpc.BadRequestError(why, "op", rpc.InvalidParams)
	}
	m, _ := raw.(map[string]any)
	var op team.GroupOp
	op.Op, _ = m["op"].(string)
	op.Name, _ = m["name"].(string)
	var err error
	agentOf := func(v any) (string, error) {
		word, _ := v.(string)
		key, err := addr.Resolve(q, addr.Who{Workspace: ws}, word)
		if r, ok := errors.AsType[*addr.Refusal](err); ok {
			return "", rpc.BadRequestError(r.Error(), "op", rpc.InvalidParams)
		}
		if err == nil && actor.KindOf(key) != actor.Agent {
			return "", rpc.BadRequestError(word+" is no agent", "op", rpc.InvalidParams)
		}
		return key, err
	}
	switch op.Op {
	case "make":
		list, _ := m["agents"].([]any)
		for _, v := range list {
			key, err := agentOf(v)
			if err != nil {
				return op, err
			}
			op.Agents = append(op.Agents, key)
		}
	case "move":
		if op.Agent, err = agentOf(m["agent"]); err != nil {
			return op, err
		}
		// null is no group, and is said: a move that names none is a mistake, not a way out of a group
		to, named := m["group"]
		if !named {
			return bad("a move names its group, null for none")
		}
		if to == nil {
			return op, nil
		}
		fallthrough
	case "rename", "remove":
		var ok bool
		if op.Group, ok = rpc.AsInt(m["group"]); !ok || op.Group == 0 {
			return bad("group is a group's id, as workspaces.list gives it")
		}
	case "reorder":
		list, _ := m["groups"].([]any)
		for _, v := range list {
			id, ok := rpc.AsInt(v)
			if !ok {
				return bad("groups are the groups' ids in their new order")
			}
			op.Groups = append(op.Groups, id)
		}
	default:
		return bad("op is make, move, rename, remove or reorder")
	}
	return op, nil
}

func changes(c *rpc.Conn, p map[string]any) (any, error) {
	q := c.Server().DB
	ws, err := workspaceOf(q, c, p)
	if err != nil {
		return nil, err
	}
	limit := 50
	if n, ok := rpc.AsInt(p["limit"]); ok && n >= 1 && n <= 200 {
		limit = int(n)
	}
	list, err := team.GroupChanges(q, ws, limit)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(list))
	for i, ch := range list {
		out[i] = map[string]any{"id": ch.ID, "by": ch.By, "at": time.Unix(ch.At, 0).UTC().Format(time.RFC3339), "op": ch.Op, "what": ch.What,
			"said": ch.Said, "undoes": orNull(ch.Undoes), "undone_by": orNull(ch.UndoneBy)}
	}
	return map[string]any{"changes": out}, nil
}

func orNull(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
