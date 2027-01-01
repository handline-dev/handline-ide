package runner

import (
	"context"
	"path/filepath"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// cliUpdate is runner.cli.update: the main computer asks this machine to update a vendor's CLI the way it was installed here
// (cliupdate.Update) and says how it ended. The binary is the one the runner starts for that vendor.
func (r *Runner) cliUpdate(p map[string]any) (any, error) {
	vendor, _ := p["vendor"].(string)
	var tool agent.Tool
	for _, t := range agent.Tools() {
		if t.Vendor == vendor {
			tool = t
		}
	}
	driver, ok := agent.New(vendor, agent.Host{})
	if tool.Vendor == "" || !ok {
		return nil, rpc.BadRequestError("vendor names a CLI the runner knows", "vendor", rpc.InvalidParams)
	}
	res := cliupdate.Update(context.Background(), tool, driver.Binary(), paths.UserHome(), nil)
	if !res.Failed {
		// The new version may offer models its logins' lists did not: read them again now, not at the next round, so an agent that waited
		// for the model starts.
		team.FetchModelLists(r.cfg.AccountsHome, loggedIn(r.cfg.AccountsHome), r.stop, r.cfg.Log)
		r.hasKept.Lock()
		r.hasKept.at = time.Time{}
		r.hasKept.Unlock()
		r.beatSoon()
	}
	return map[string]any{"before": res.Before, "after": res.After, "failed": res.Failed, "reason": res.Reason, "command": res.Command, "output": res.Output}, nil
}

// cliVersions is the version of each vendor's CLI this machine starts, by vendor: the main computer ends a failed update of a CLI that a
// newer version then shows to have been updated, however that came about.
func (r *Runner) cliVersions() map[string]string {
	out := map[string]string{}
	for _, t := range agent.Tools() {
		driver, ok := agent.New(t.Vendor, agent.Host{})
		if !ok || !filepath.IsAbs(driver.Binary()) {
			continue
		}
		if version := r.versions.Of(driver.Binary()); version != "" {
			out[t.Vendor] = version
		}
	}
	return out
}
