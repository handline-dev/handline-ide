package nodes

import (
	"slices"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// levelWithin is how many seconds a copy may lag and still read as level with the master: a pull each second keeps it this close.
const levelWithin = 10

// Holds is whether node keeps the team's data and may take over as the main computer: the main computer, or a machine whose share is
// in force (ShareOf). No other machine keeps any of it, an owner's own included.
func (r *Registry) Holds(node string) (bool, error) {
	if node == r.Self {
		return true, nil
	}
	if r.ShareOf == nil {
		return false, nil
	}
	share, err := r.ShareOf(node)
	return err == nil && share.Mode != config.ShareOff, err
}

// OpensBoard is whether node's build, as its last heartbeat said it, can open the board as it is now; heard is false before a
// heartbeat, when it is not known to. A build that says no step is older than any board that asks.
func (r *Registry) OpensBoard(node string) (opens, heard bool, err error) {
	need, err := store.NeededVersion(r.DB)
	if err != nil {
		return false, false, err
	}
	r.mu.Lock()
	beat := r.beats[node].beat
	r.mu.Unlock()
	heard = beat.Version != "" || beat.Schema != 0
	return heard && beat.Schema >= need, heard, nil
}

// CopyElsewhere is whether a machine other than the main computer keeps the team's data.
func (r *Registry) CopyElsewhere() (bool, error) {
	ids, err := r.others()
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if holds, err := r.Holds(id); err != nil || holds {
			return holds, err
		}
	}
	return false, nil
}

// dataStatus is data.status: where the board is held. chats is the main computer first, then each shared machine, which keeps a
// copy; the main computer alone is a team with no copy.
// shareable is whether another machine of the team could be shared and keep one. A machine whose copy last held all of the master's more than the copy's retention ago has stopped: it will start over from a
// snapshot. One on the relay is paused, as the daemon pulls nothing there, nor while held on cellular data or in Low Data Mode (why cellular). Workspaces are listed with no folders yet.
func (r *Registry) dataStatus(_ *rpc.Conn, _ map[string]any) (any, error) {
	self := joined.NodeIDOf(r.Home)
	chats := []any{map[string]any{"node": self, "main": true, "state": "live"}}
	ids, err := r.others()
	if err != nil {
		return nil, err
	}
	now, shareable := time.Now(), false
	for _, id := range ids {
		holds, err := r.Holds(id)
		if err != nil {
			return nil, err
		}
		if holds {
			row := r.copyState(id, now)
			opens, heard, err := r.OpensBoard(id)
			if err != nil {
				return nil, err
			}
			if heard && !opens {
				row["update_needed"] = true
			}
			chats = append(chats, row)
			continue
		}
		person, err := r.PersonOfNode(id)
		if err != nil {
			return nil, err
		}
		shareable = shareable || person != ""
	}
	held, err := team.HeldWorkspaces(r.DB)
	if err != nil {
		return nil, err
	}
	workspaces := []any{}
	for _, w := range held {
		workspaces = append(workspaces, map[string]any{"workspace": actor.Key(actor.Workspace, w.ID), "node": w.Machine, "folders": []any{}})
	}
	return map[string]any{"chats": chats, "shareable": shareable, "workspaces": workspaces}, nil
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
	_, onHold := r.Held(node)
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
	case onHold:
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

// CopyHolders is the shared devices that keep a copy of the board with what each last held, as a heartbeat tells them: the one among
// them that takes over from a master gone is named from this list (runner.Successor). A machine whose copy holds nothing yet, or
// whose build is not known to open the board (OpensBoard), is left out.
func (r *Registry) CopyHolders() ([]runner.CopyHolder, error) {
	ids, err := r.others()
	if err != nil {
		return nil, err
	}
	out := []runner.CopyHolder{}
	for _, id := range ids {
		if holds, err := r.Holds(id); err != nil {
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
		if opens, _, err := r.OpensBoard(id); err != nil {
			return nil, err
		} else if !opens {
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

// others is every machine but the main computer, in the order they joined.
func (r *Registry) others() ([]string, error) {
	ids, err := team.NodesByJoin(r.DB)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(ids, func(id string) bool { return id == r.Self }), nil
}
