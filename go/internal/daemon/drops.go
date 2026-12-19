package daemon

import (
	"cmp"
	"database/sql"
	"errors"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// dropsSweepLoop removes, at the start and on each look until the daemon closes, the files dropped on windows here that closed.
func (d *Daemon) dropsSweepLoop() {
	defer d.wg.Done()
	t := time.NewTicker(runner.BeatEvery)
	defer t.Stop()
	for {
		d.tchan.SweepDrops()
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
	}
}

// terminalWhere is the name of machine node ("" for this one) and whether the caller of c is on it: over the local socket it is this
// machine, over the network the machine whose device the caller's token is (an app on a lent Mac uses that Mac's).
func (d *Daemon) terminalWhere(c *rpc.Conn, node string) (string, bool, error) {
	if node == "" {
		node = d.nodes.Self
	}
	caller := ""
	if c.Remote == "" {
		caller = d.nodes.Self
	} else if device, _ := c.Caller.Info["device"].(string); device != "" {
		n, err := d.nodeOfDevice(device)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", false, err
		}
		caller = n
	}
	name := d.ownName()
	if node != d.nodes.Self {
		got, err := dbpkg.NodeName(d.db, node, name)
		if err != nil {
			return "", false, err
		}
		name = cmp.Or(got, node)
	}
	return name, caller != "" && caller == node, nil
}
