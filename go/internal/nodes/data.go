package nodes

import (
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// levelWithin is how many seconds a copy may lag and still read as level with the master: a pull each second keeps it this close.
const levelWithin = 10

// holdsBoard is whether node may keep a copy of the board and take it over: one of the owners' machines, or a machine its person
// shares (its share is not off), whoever owns it. A personal machine of another person keeps none.
func (r *Registry) holdsBoard(node string) (bool, error) {
	if owner, err := r.ownerNode(node); err != nil || owner {
		return owner, err
	}
	share, _, person, err := db.NodeShare(r.DB, node)
	if err != nil {
		return false, err
	}
	return person.Valid && share.Valid && share.String != config.ShareOff, nil
}

// keepsCopy is whether node's owner has it keep a copy of the board (data.keep_copy).
func (r *Registry) keepsCopy(node string) (bool, error) { return team.NodeKeepsCopy(r.DB, node) }

// keepCopy is data.keep_copy: the owner has a machine keep a copy of the board, or stop. Off, its pulls are refused and it drops its
// copy; on, it pulls again from a snapshot.
func (r *Registry) keepCopy(_ *rpc.Conn, p map[string]any) (any, error) {
	node, ok := p["node"].(string)
	if !ok {
		return nil, rpc.BadRequestError("node is a string", "node", rpc.InvalidParams)
	}
	on, ok := p["on"].(bool)
	if !ok {
		return nil, rpc.BadRequestError("on is true or false", "on", rpc.InvalidParams)
	}
	if node == joined.NodeIDOf(r.Home) {
		return nil, rpc.Refused("the main computer holds the board itself", "node", "")
	}
	if holds, err := r.holdsBoard(node); err != nil {
		return nil, err
	} else if !holds {
		return nil, rpc.Refused("only a shared machine keeps a copy of the board", "owner", "")
	}
	if found, err := db.SetNodeKeepCopy(r.DB, node, on); err != nil {
		return nil, err
	} else if !found {
		return nil, rpc.NotFoundError("no such machine: " + node)
	}
	if !on && r.Copy != nil {
		r.Copy.set(node, nil)
	}
	return map[string]any{"accepted": true}, nil
}

// dataStatus is data.status: where the board is held. chats is the main computer first, then each owner's machine that keeps a
// copy. A machine whose copy last held all of the master's more than the copy's retention ago has stopped: it will start over from a
// snapshot. One on the relay is paused, as the daemon pulls nothing there, nor on phone data (why cellular). Workspaces are listed with no folders yet.
func (r *Registry) dataStatus(_ *rpc.Conn, _ map[string]any) (any, error) {
	self := joined.NodeIDOf(r.Home)
	chats := []any{map[string]any{"node": self, "main": true, "state": "live"}}
	ids, err := team.NodesKeepingCopy(r.DB, self)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, id := range ids {
		if holds, err := r.holdsBoard(id); err != nil {
			return nil, err
		} else if holds {
			chats = append(chats, r.copyState(id, now))
		}
	}
	held, err := team.HeldWorkspaces(r.DB)
	if err != nil {
		return nil, err
	}
	workspaces := []any{}
	for _, w := range held {
		workspaces = append(workspaces, map[string]any{"workspace": actor.Key(actor.Workspace, w.ID), "node": w.Machine, "folders": []any{}})
	}
	return map[string]any{"chats": chats, "workspaces": workspaces}, nil
}

// copyState is one DataCopy row of a machine that keeps a copy.
func (r *Registry) copyState(node string, now time.Time) map[string]any {
	row := map[string]any{"node": node, "main": false}
	var at time.Time
	var held bool
	if r.Copy != nil {
		r.Copy.mu.Lock()
		at, held = r.Copy.matched[node]
		r.Copy.mu.Unlock()
	}
	r.mu.Lock()
	l := r.links[node]
	r.mu.Unlock()
	b, _, _ := r.Heard(node)
	metered := b.Metered
	var since any
	lag := now.Sub(at)
	if held {
		since = at.UTC().Format("2006-01-02T15:04:05Z")
	}
	switch {
	case held && lag > boardcopy.Keep:
		row["state"], row["since"] = "stopped", since
	case l != nil && l.Door == rpc.RelayDoor:
		row["state"], row["since"], row["why"] = "paused", since, "relay"
	case metered:
		row["state"], row["since"], row["why"] = "paused", since, "cellular"
	case held && int64(lag.Seconds()) < levelWithin:
		row["state"] = "live"
	default:
		row["state"] = "behind"
		if held {
			row["behind_s"] = int64(lag.Seconds())
		}
	}
	return row
}

// CopyHolders is the owner's machines that keep a copy of the board with what each last held, as a heartbeat tells them: the one among
// them that takes over from a master gone is named from this list (runner.Successor). A machine whose copy holds nothing yet is left out.
func (r *Registry) CopyHolders() ([]runner.CopyHolder, error) {
	ids, err := team.NodesKeepingCopy(r.DB, joined.NodeIDOf(r.Home))
	if err != nil {
		return nil, err
	}
	out := []runner.CopyHolder{}
	for _, id := range ids {
		if holds, err := r.holdsBoard(id); err != nil {
			return nil, err
		} else if !holds || r.Copy == nil {
			continue
		}
		r.Copy.mu.Lock()
		upto := r.Copy.upto[id]
		r.Copy.mu.Unlock()
		if upto == 0 {
			continue
		}
		device, err := team.NodeDevice(r.DB, id)
		if err != nil {
			return nil, err
		}
		relayID, err := db.AccountDevice(r.DB, device)
		if err != nil {
			return nil, err
		}
		out = append(out, runner.CopyHolder{Node: id, Relay: relayID, Upto: upto})
	}
	return out, nil
}
