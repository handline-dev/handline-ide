package proposalwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// workspaceWrite keeps a workspace's icon, tint or session mode on its row; value is checked already (settingsreg.Def.Bad).
func (e *Env) workspaceWrite(c *rpc.Conn, d settingsreg.Def, name, target string, value any) (any, error) {
	id, err := strconv.ParseInt(target, 10, 64)
	if err != nil {
		return nil, err
	}
	ws := actor.Key(actor.Workspace, id)
	by := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		r := team.NewRosterOn(tx, e.Home)
		var changed bool
		var said string
		switch d.Key {
		case "icon":
			icon, _ := value.(string)
			changed, err = r.SetWorkspaceIcon(ws, icon)
			said = name + " is drawn with " + iconWords(icon)
		case "tint":
			tint := int64(-1)
			if value != nil {
				tint, _ = rpc.AsInt(value)
			}
			changed, err = r.SetWorkspaceTint(ws, int(tint))
			said = fmt.Sprintf("%s's tint is %d", name, tint)
			if tint < 0 {
				said = name + "'s tint is picked from its key"
			}
		case "session_mode":
			mode, _ := value.(string)
			changed, err = r.SetWorkspaceSessionMode(ws, mode)
			said = name + "'s sessions run in " + mode + " mode unless an agent says"
		}
		if team.IsRefusal(err) {
			return nil, rpc.Refused(err.Error(), "state", "")
		} else if err != nil {
			return nil, err
		}
		if !changed {
			return map[string]any{"accepted": true, "said": d.Key + " is so already"}, nil
		}
		if err := settingsreg.Record(tx, settingsreg.Workspace, target, d.Key, by, time.Now().Unix()); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": said}, nil
	})
}

// nodeWrite switches a machine On or Off or sets its CPU limit (nil: none), on its node row, for the person whose machine it is: the
// caller's own, or for an agent the owner's.
func (e *Env) nodeWrite(c *rpc.Conn, d settingsreg.Def, node string, value any) (any, error) {
	if e.SetNode == nil {
		return nil, rpc.Refused("this daemon keeps no machines", "state", "")
	}
	person := c.Caller.Person
	switch c.Caller.Kind {
	case "person":
		person = c.Caller.Key
	case "agent":
		owner, err := actor.Owner(e.DB)
		if errors.Is(err, actor.ErrNoOwner) {
			return nil, rpc.Refused("the cluster has no owner whose machine an agent sets", "person", "")
		} else if err != nil {
			return nil, err
		}
		person = owner
	}
	var on *bool
	var pct *int64
	switch d.Key {
	case "on":
		b := value != false
		on = &b
	case "cpu_limit_pct":
		n, _ := rpc.AsInt(value) // nil: 0, no limit
		pct = &n
	}
	if err := e.SetNode(node, person, on, pct, c.Caller.ActorInfo()); err != nil {
		return nil, err
	}
	var said string
	switch {
	case on != nil:
		said = map[bool]string{true: "switched On", false: "switched Off"}[*on] + ": " + node
	case *pct == 0:
		said = node + " has no CPU limit"
	default:
		said = fmt.Sprintf("%s's CPU limit is %d%%", node, *pct)
	}
	return deviceDone(c, node, d.Key, said)
}
