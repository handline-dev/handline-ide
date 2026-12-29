package proposalwrites

import (
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/devices"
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

// nodeWrite switches a machine On or Off, sets its limit on cellular data (nil: on), its CPU limit (nil: none) its share (nil: its person's default) or the people it shares with, on its node row, for the person whose machine it is
// and the agents that work for them.
func (e *Env) nodeWrite(c *rpc.Conn, d settingsreg.Def, node string, value any) (any, error) {
	if e.SetNode == nil {
		return nil, rpc.Refused("this daemon keeps no machines", "state", "")
	}
	var set devices.NodeSet
	var said string
	switch d.Key {
	case "on":
		on := value != false
		set.On = &on
		said = map[bool]string{true: "switched On", false: "switched Off"}[on] + ": " + node
	case "cellular_limit":
		limit := value != false
		set.CellularLimit = &limit
		said = node + "'s limit on cellular data is " + map[bool]string{true: "on", false: "off"}[limit]
	case "cpu_limit_pct":
		pct, _ := rpc.AsInt(value) // nil: 0, no limit
		set.CPULimit = &pct
		said = fmt.Sprintf("%s's CPU limit is %d%%", node, pct)
		if pct == 0 {
			said = node + " has no CPU limit"
		}
	case settingsreg.ShareKey:
		share, _ := value.(string) // nil: "", its person's default
		set.Share = &share
		said = node + " shares " + map[string]string{"": "as its person's default", settingsreg.ShareOff: "with nobody",
			settingsreg.ShareTeam: "with the team", settingsreg.SharePeople: "with the people it names"}[share]
	case settingsreg.ShareWithKey:
		with := []string{}
		if l, ok := value.([]any); ok { // nil: none
			for _, x := range l {
				if k, ok := x.(string); ok {
					with = append(with, k)
				}
			}
		} else if l, ok := value.([]string); ok {
			with = l
		}
		set.ShareWith = &with
		said = fmt.Sprintf("%s shares with %d named people", node, len(with))
	}
	if err := e.SetNode(node, c, set); err != nil {
		return nil, err
	}
	return deviceDone(c, node, d.Key, said)
}

// accountWrite keeps one of an account's values on its row (nil: back to its default), and who changed it. A last day turns the month
// cycle on, and taking it away turns the cycle off, since a cycle with no last day never ends.
func (e *Env) accountWrite(c *rpc.Conn, d settingsreg.Def, acct string, cur settingsreg.Item, value any) (any, error) {
	next := orDefault(value, cur.Default)
	if settingsreg.Same(next, cur.Value) || next == nil && cur.Value == nil {
		return c.Effect(func(*sql.Tx) (map[string]any, error) {
			return map[string]any{"accepted": true, "said": d.Key + " is so already"}, nil
		})
	}
	params := map[string]any{"account": acct, d.Key: next}
	keys := []string{d.Key}
	if d.Key == "cycle_end" {
		params["cycle"] = next != nil
		keys = append(keys, "cycle")
	}
	said, err := e.AccountSet(params)
	if err != nil {
		return nil, err
	}
	if said == "" { // a value equal once normalized (a trimmed label, a fee given as a number)
		return c.Effect(func(*sql.Tx) (map[string]any, error) {
			return map[string]any{"accepted": true, "said": d.Key + " is so already"}, nil
		})
	}
	by := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		now := time.Now().Unix()
		for _, k := range keys {
			if err := settingsreg.Record(tx, settingsreg.Account, acct, k, by, now); err != nil {
				return nil, err
			}
		}
		return map[string]any{"accepted": true, "said": said}, nil
	})
}
