package sessionrpc

import (
	"fmt"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/chatcarry"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// carryMax is the most chats a workspace's lead is handed to carry on from.
const carryMax = 12

// carryAsk is workspace.create's carry: the person's own Claude Code chats, by session id, and whether the lead proposes a team from them.
type carryAsk struct {
	chats []string
	team  bool
}

// carryParam reads workspace.create's carry, nil for none. Only the owner carries chats, and only into a workspace on this machine: they
// are the files of the person on it, which a member must not reach by a call, nor another machine's lead.
func (e *Env) carryParam(c *rpc.Conn, params map[string]any, machine string) (*carryAsk, error) {
	raw, ok := params["carry"]
	if !ok || raw == nil {
		return nil, nil
	}
	obj, isObj := raw.(map[string]any)
	if !isObj {
		return nil, rpc.BadParam("carry is an object with chats and team", "carry")
	}
	list, isList := obj["chats"].([]any)
	team, isBool := obj["team"].(bool)
	if !isList || !isBool {
		return nil, rpc.BadParam("carry is an object with chats (session ids) and team (true or false)", "carry")
	}
	if !c.Caller.Allows("owner") {
		return nil, rpc.Refused("only the owner carries chats on from their own Claude Code", "role", "")
	}
	if machine != "" {
		return nil, rpc.BadParam("chats are carried only into a workspace that runs where they are kept", "carry")
	}
	ask := &carryAsk{team: team}
	for _, v := range list {
		id, _ := v.(string)
		if chatcarry.Find(paths.UserHome(), id) == "" {
			return nil, rpc.BadParam(fmt.Sprintf("%q is no chat in your own Claude Code", id), "carry")
		}
		if !slices.Contains(ask.chats, id) {
			ask.chats = append(ask.chats, id)
		}
	}
	if len(ask.chats) == 0 || len(ask.chats) > carryMax {
		return nil, rpc.BadParam(fmt.Sprintf("carry names from 1 to %d chats", carryMax), "carry")
	}
	return ask, nil
}

// keepCarry keeps ask, none for a workspace with no carry, for the lead of the workspace named ws, which the lead's first launch reads.
func (e *Env) keepCarry(ws string, ask *carryAsk) error {
	if ask == nil {
		return nil
	}
	lead, err := paths.AgentKeyIn(e.DB, ws+"/"+names.Lead)
	if err != nil {
		return err
	}
	if lead == "" {
		return fmt.Errorf("the lead of %s is not registered", ws)
	}
	wsKey, err := paths.WorkspaceKeyIn(e.DB, ws)
	if err != nil {
		return err
	}
	_, id, _ := actor.Parse(wsKey)
	return db.SetCarry(e.DB, db.Carry{Workspace: id, Agent: lead, Team: ask.team, Chats: ask.chats}, e.now().Unix())
}
