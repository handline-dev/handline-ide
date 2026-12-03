package daemon

import (
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// appShell is the Mac app around this daemon, as its shell tells it (app.state) on its own connection: the version it runs, the newer
// one its update channel has ready, and that connection, on which the daemon asks it to install that one (app.update).
type appShell struct {
	mu      sync.Mutex
	conn    *rpc.Conn
	version string
	ready   string
	wait    time.Duration // how long app.update may take to answer; 0 is appUpdateWait
}

// appUpdateWait bounds the shell's answer to app.update, which it gives before it starts again.
const appUpdateWait = 30 * time.Second

// register adds app.state: only the founder's app on this machine's socket tells it.
func (a *appShell) register(s *rpc.Server) {
	s.Register("app.state", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if c.Remote != "" || c.Caller.Kind != "person" || c.HelloClient() != "electron" {
			return nil, rpc.Refused("app.state is the Mac app's own call, on this machine's socket", "app", "")
		}
		version, _ := p["version"].(string)
		if version == "" {
			return nil, rpc.BadRequestError("version is the app's version", "version", rpc.InvalidParams)
		}
		ready, _ := p["ready"].(string)
		root := c.Root()
		a.mu.Lock()
		first := a.conn != root
		a.conn, a.version, a.ready = root, version, ready
		a.mu.Unlock()
		if first {
			root.OnClose(func() { // an app gone has nothing to install
				a.mu.Lock()
				if a.conn == root {
					a.conn, a.ready = nil, ""
				}
				a.mu.Unlock()
			})
		}
		return map[string]any{}, nil
	}})
}

// readyVersion is the version the app has ready to install, "" for none or no app.
func (a *appShell) readyVersion() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ready
}

// update asks the app to install the version it has ready and returns its answer, which it gives before it starts again.
func (a *appShell) update() error {
	a.mu.Lock()
	conn, ready, wait := a.conn, a.ready, a.wait
	a.mu.Unlock()
	if conn == nil {
		return rpc.Refused("the Mac app is not open on this machine", "app", "")
	}
	if ready == "" {
		return rpc.Refused("it runs the newest version", "build", "")
	}
	if wait <= 0 {
		wait = appUpdateWait
	}
	if _, err := conn.Call("app.update", map[string]any{"version": ready}, wait); err != nil {
		if re, ok := errors.AsType[*rpc.Error](err); ok {
			err = errors.New(re.Message)
		}
		return rpc.Refused("the Mac app did not install "+ready+": "+err.Error(), "app", "")
	}
	return nil
}

// updateDevice is device.update: the master's own machine through its Mac app, a lent one through its heartbeat.
func (d *Daemon) updateDevice(device string) error {
	var node string
	if err := d.db.QueryRow("SELECT id FROM nodes WHERE device = ?", device).Scan(&node); errors.Is(err, sql.ErrNoRows) {
		return rpc.Refused("only a Mac or a server that joined takes the master's build", "kind", "")
	} else if err != nil {
		return err
	}
	if node == d.nodes.Self {
		return d.app.update()
	}
	return d.nodes.UpdateNode(node)
}

// machineView is a machine's row on the Cluster page: the master's from its own sampler and app, a lent one's from its newest heartbeat.
func (d *Daemon) machineView(node string) *devices.Machine {
	v := &devices.Machine{Online: d.nodes.Online(node)}
	var err error
	if node == d.nodes.Self {
		v.Version, v.UpdateTo = d.nodes.Version, d.app.readyVersion()
		if d.res != nil {
			if m := d.res.LatestMachine(); m != nil {
				v.CPU = devices.Percent(m.Load1, float64(m.Cores))
				v.Mem = devices.Percent(float64(m.RAMTotal-m.RAMFree), float64(m.RAMTotal))
			}
		}
		err = d.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(state = 'RUNNING'), 0) FROM agent_state
			WHERE terminal IS NOT NULL AND terminal != '' AND instr(terminal, ':') = 0 AND COALESCE(closed_at, 0) = 0`).Scan(&v.Agents, &v.Working)
	} else {
		if b, _, ok := d.nodes.Heard(node); ok {
			v.Version, v.UpdateTo = b.Version, d.nodes.UpdateTo(b)
			v.CPU = devices.Percent(b.Load.Load1, float64(b.Load.Cores))
			v.Mem = devices.Percent(float64(b.Load.RAMTotal-b.Load.RAMFree), float64(b.Load.RAMTotal))
		}
		err = d.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(a.state = 'RUNNING' AND COALESCE(a.closed_at, 0) = 0), 0) FROM node_sessions s
			LEFT JOIN agent_state a ON a.agent = s.agent WHERE s.node = ?`, node).Scan(&v.Agents, &v.Working)
	}
	if err != nil {
		d.cfg.Log("devices: the agents on %s were not counted: %v", node, err)
	}
	return v
}
