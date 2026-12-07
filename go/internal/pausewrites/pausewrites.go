// Package pausewrites serves daemon.pause and daemon.resume, the founder's switch over new work (package pause).
package pausewrites

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/pause"
	"github.com/handline/handline/go/scheduler/sysres"
)

// Register adds daemon.pause and daemon.resume. changed runs after each one that changed the pause, lifted when it ended it: the daemon
// tells the status topic, and has the work a lifted pause held go on at once. A resume while no machine is On also switches one On: the
// caller's, or self (the master's own) for a caller that is no machine, such as a phone or a browser; switched is told its node.
// now is the clock; nil is time.Now.
func Register(s *rpc.Server, now func() time.Time, self string, changed func(lifted bool), switched func(node string)) {
	if now == nil {
		now = time.Now
	}
	s.Register("daemon.pause", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		at := now()
		var until int64
		if raw, ok := p["until"]; ok {
			str, _ := raw.(string)
			t, err := time.Parse(time.RFC3339, str)
			if err != nil {
				return nil, rpc.BadRequestError("until is an RFC 3339 time", "until", rpc.InvalidParams)
			}
			if until = t.Unix(); until <= at.Unix() { // whole seconds, as the pause is kept
				return nil, rpc.BadRequestError("until is not in the future", "until", rpc.InvalidParams)
			}
		}
		res, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if _, err := pause.Set(tx, at, until); err != nil {
				return nil, err
			}
			said := "New work is paused until it is resumed."
			if until != 0 {
				said = "New work is paused until " + timefmt.Stamp(until, timefmt.Clock) + "."
			}
			return map[string]any{"accepted": true, "said": said}, nil
		})
		if err == nil && changed != nil {
			changed(false)
		}
		return res, err
	}})
	s.Register("daemon.resume", rpc.Method{Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		was, node := false, ""
		device, _ := c.Caller.Info["device"].(string)
		res, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			st, err := pause.Get(tx, now())
			if err != nil {
				return nil, err
			}
			var on string
			node, on, err = switchOnIfNone(tx, device, self)
			if err != nil {
				return nil, err
			}
			was = st != nil || on != ""
			if st != nil {
				if err := pause.Clear(tx); err != nil {
					return nil, err
				}
			}
			switch {
			case !was:
				return map[string]any{"accepted": true, "said": "New work was not paused."}, nil
			case on != "":
				return map[string]any{"accepted": true, "said": "New work goes on: " + on + " is switched On."}, nil
			}
			return map[string]any{"accepted": true, "said": "New work goes on."}, nil
		})
		if err == nil && node != "" && switched != nil {
			switched(node)
		}
		if err == nil && was && changed != nil {
			changed(true)
		}
		return res, err
	}})
}

// switchOnIfNone switches On the machine of device (self when device is no machine's) when no machine is On, and says its id and name;
// "" when one was On already, or the cluster has no machine.
func switchOnIfNone(tx *sql.Tx, device, self string) (id, name string, err error) {
	id = self
	var mine string
	if err := tx.QueryRowContext(context.Background(), "SELECT id FROM nodes WHERE device = ? AND ? != ''", device, device).Scan(&mine); err == nil {
		id = mine
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	r, err := tx.ExecContext(context.Background(), "UPDATE nodes SET working = 1 WHERE id = ? AND NOT EXISTS (SELECT 1 FROM nodes WHERE working = 1)", id)
	if err != nil {
		return "", "", err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return "", "", nil
	}
	name, err = db.NodeName(tx, id, sysres.MachineName())
	return id, name, err
}
