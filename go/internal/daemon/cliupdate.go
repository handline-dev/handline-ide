package daemon

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/cliupdates"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// cliUpdates is the updates of vendors' CLIs on machines (device.update_cli), built at the first ask.
func (d *Daemon) cliUpdates() *cliupdates.Env {
	d.cliupdatesOnce.Do(func() {
		env := &cliupdates.Env{DB: d.db, Self: d.nodes.Self, Log: d.cfg.Log, Name: d.nodes.NodeName, Stop: d.stop,
			Hold: func(node, vendor, cause string) func() {
				if h, ok := d.nodes.Placer.(interface {
					HoldVendor(node, vendor, cause string) func()
				}); ok {
					return h.HoldVendor(node, vendor, cause)
				}
				d.cfg.Log("cli update: the placer cannot hold a vendor's new sessions: the update runs without that hold")
				return func() {}
			},
			Busy:          d.busyAgents,
			Local:         d.updateOwnCLI,
			Remote:        d.nodes.UpdateCLI,
			InstallLocal:  d.installOwnCLI,
			InstallRemote: d.nodes.InstallCLI,
			Updated:       d.oweCLIRestarts,
			Changed: func(node, vendor string) {
				d.nodesChanged()
				d.refreshAgentViews()
			},
		}
		d.cliupdatesEnv = env
	})
	return d.cliupdatesEnv
}

func (d *Daemon) installOwnCLI(vendor string) cliupdate.Result {
	var tool agent.Tool
	for _, candidate := range agent.Tools() {
		if candidate.Vendor == vendor {
			tool = candidate
		}
	}
	driver, ok := agent.New(vendor, agent.Host{})
	if !ok || tool.Vendor == "" {
		return cliupdate.Result{Failed: true, Reason: "That tool is not one Handline knows"}
	}
	result := cliupdate.Install(context.Background(), tool, driver.Binary, nil)
	if !result.Failed {
		team.FetchModelLists(d.cfg.Home, team.LoggedInNames(d.cfg.Home, d.stop), d.stop, d.cfg.Log)
		select {
		case d.looks.stale <- struct{}{}:
		default:
		}
	}
	return result
}

func (d *Daemon) startCLIInstall(dev devices.Device, vendor, person, requestID string) (map[string]any, error) {
	node, err := d.nodeOfDevice(dev.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, rpc.Refused("only a Mac or a server that joined installs its tools from here", "kind", "")
	}
	if err != nil {
		return nil, err
	}
	if vendor != "claude" && vendor != "codex" {
		return nil, rpc.BadParam("vendor is claude or codex", "vendor")
	}
	if row, found, err := d.cliUpdates().ReplayInstall(node, vendor, person, requestID); err != nil {
		return nil, err
	} else if found {
		return row.Listed(), nil
	}
	if !d.nodes.State(node).Up {
		return nil, rpc.Refused("the device is offline", "state", "")
	}
	beat, _, known := d.nodes.Heard(node)
	if !known || !beat.Has.CLIInstalls[vendor] {
		return nil, rpc.Refused("this device cannot install that tool", "state", "")
	}
	if node != d.nodes.Self {
		if why := d.nodes.WireWhy(node, runner.WireCLIInstall, "install a CLI"); why != "" {
			return nil, rpc.Refused(why, "state", "")
		}
	}
	row, err := d.cliUpdates().StartInstall(node, vendor, person, requestID)
	if err != nil {
		return nil, err
	}
	return row.Listed(), nil
}

// refreshAgentViews lets an old-tool hold follow the machine facts it uses.
func (d *Daemon) refreshAgentViews() {
	if d.cfg.RefreshAgents != nil {
		d.cfg.RefreshAgents()
	}
}

// updateOwnCLI updates the vendor's CLI this machine starts, the way it was installed here.
func (d *Daemon) updateOwnCLI(vendor string) cliupdate.Result {
	var tool agent.Tool
	for _, t := range agent.Tools() {
		if t.Vendor == vendor {
			tool = t
		}
	}
	driver, ok := agent.New(vendor, agent.Host{})
	if tool.Vendor == "" || !ok {
		return cliupdate.Result{Failed: true, Reason: "That tool is not one Handline knows"}
	}
	res := cliupdate.Update(context.Background(), tool, driver.Binary(), paths.UserHome(), nil)
	if !res.Failed {
		// The new version may offer models the lists did not: read them again now, so an agent that waited for the model starts.
		team.FetchModelLists(d.cfg.Home, team.LoggedInNames(d.cfg.Home, d.stop), d.stop, d.cfg.Log)
		select {
		case d.looks.stale <- struct{}{}:
		default:
		}
	}
	return res
}

// busyAgents are the agents of vendor whose turn is under way on node ("" is this machine in DeviceOf's words, the master's id here too).
func (d *Daemon) busyAgents(node, vendor string) ([]string, error) {
	working, err := db.WorkingAgents(d.db)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, agent := range working {
		if d.runsOn(agent, node, vendor) {
			out = append(out, agent)
		}
	}
	return out, nil
}

// runsOn is whether agent runs vendor's CLI on node.
func (d *Daemon) runsOn(agent, node, vendor string) bool {
	on := d.nodes.DeviceOf(agent)
	if on == "" {
		on = d.nodes.Self
	}
	return on == node && d.vendorOfAgent(agent) == vendor
}

// oweCLIRestarts keeps, for each session of vendor open on node as its CLI was updated, that it is to be started again (the tick does).
func (d *Daemon) oweCLIRestarts(node, vendor string) {
	open, err := db.OpenSessions(d.db)
	if err != nil {
		d.cfg.Log("cli update: the open sessions could not be read, so none is restarted: %v", err)
		return
	}
	for _, s := range open {
		if d.runsOn(s.Agent, node, vendor) {
			if err := db.OweCLIRestart(d.db, s.Agent, s.Terminal); err != nil {
				d.cfg.Log("cli update: %s could not be kept for a restart: %v", s.Agent, err)
			}
		}
	}
}

// reportOwnCLIs tells the updates the version of each CLI this machine starts, as a runner's heartbeat does for its own: a failed update on
// the main computer ends when a newer version shows, however it came about.
func (d *Daemon) reportOwnCLIs() {
	for _, t := range agent.Tools() {
		if driver, ok := agent.New(t.Vendor, agent.Host{}); ok && filepath.IsAbs(driver.Binary()) {
			if version := d.cliVersions.Of(driver.Binary()); version != "" {
				d.cliUpdates().Reported(d.nodes.Self, t.Vendor, version)
			}
		}
	}
}

// ownCLIVersions is the version of each CLI this machine starts, by vendor, the way a runner's heartbeat says them.
func (d *Daemon) ownCLIVersions() map[string]string {
	out := map[string]string{}
	for _, t := range agent.Tools() {
		if driver, ok := agent.New(t.Vendor, agent.Host{}); ok && filepath.IsAbs(driver.Binary()) {
			if version := d.cliVersions.Of(driver.Binary()); version != "" {
				out[t.Vendor] = version
			}
		}
	}
	return out
}

func (d *Daemon) vendorOfAgent(agent string) string {
	if d.nodes.VendorOf != nil {
		return d.nodes.VendorOf(agent)
	}
	return "claude"
}

// startCLIUpdate is device.update_cli's body: the node the device is, and the action of the update begun for the person.
func (d *Daemon) startCLIUpdate(dev devices.Device, vendor, person, requestID string) (map[string]any, error) {
	node, err := d.nodeOfDevice(dev.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, rpc.Refused("only a Mac or a server that joined updates its tools from here", "kind", "")
	} else if err != nil {
		return nil, err
	}
	known := false
	for _, t := range agent.Tools() {
		known = known || t.Vendor == vendor
	}
	if !known {
		return nil, rpc.BadParam("vendor is claude or codex", "vendor")
	}
	row, err := d.cliUpdates().Start(node, vendor, person, requestID)
	if err != nil {
		return nil, err
	}
	return row.Listed(), nil
}

// readCLIUpdate is device.cli_update's body.
func (d *Daemon) readCLIUpdate(dev devices.Device, vendor string) (map[string]any, error) {
	node, err := d.nodeOfDevice(dev.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return map[string]any{"action": nil, "command": "", "output": ""}, nil
	} else if err != nil {
		return nil, err
	}
	row, found, err := actions.Last(d.db, actions.KindCLIUpdate, cliupdates.Subject(node, vendor))
	out := map[string]any{"action": nil, "command": "", "output": ""}
	if err != nil || !found {
		return out, err
	}
	out["action"] = row.Listed()
	if row.State == actions.Failed {
		out["command"], _ = row.Facts["command"].(string)
		out["output"], _ = row.Facts["output"].(string)
	}
	return out, nil
}
