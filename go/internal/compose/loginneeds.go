package compose

import (
	"slices"
	"strconv"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/pause"
)

func (p *Parts) loginTarget(cfg Config, agent string) (lifecycle.LoginTarget, hold.Reason) {
	held := pause.StartsHeld(p.db, nowOf(cfg.Now)()).First()
	machine := ""
	if cfg.Nodes != nil {
		machine = cfg.Nodes.Self
	}
	if placer, ok := placerOf(cfg); ok {
		machine = placer.Machine(agent)
		if held.None() {
			held = placer.HeldByMachine(agent).First()
			if held.IsBusy() && p.LC.Gate.Passed(agent) {
				held = hold.Reason{}
			}
		}
	}
	if held.None() && cfg.Nodes != nil {
		if why := cfg.Nodes.Takes(machine); !why.None() {
			held = why
		} else if !p.hasLoginTool(cfg, machine, agent) {
			held = hold.Reason{Kind: hold.ToolMissing, Device: machine, Name: cfg.Nodes.NodeName(machine), Cause: "the tool is not installed",
				Vendor: p.LC.Launch.Ports.Vendors.AgentVendor(agent)}
		}
	}
	return lifecycle.LoginTarget{Machine: machine, Local: cfg.Nodes == nil || machine == cfg.Nodes.Self}, held
}

func (p *Parts) hasLoginTool(cfg Config, machine, agent string) bool {
	if cfg.Nodes == nil {
		return true
	}
	beat, _, heard := cfg.Nodes.Heard(machine)
	if !heard {
		return machine == cfg.Nodes.Self
	}
	return slices.Contains(beat.Has.CLIs, p.LC.Launch.Ports.Vendors.AgentVendor(agent))
}

func (p *Parts) expiredLogin(cfg Config, agent string, row *db.AgentState) bool {
	account := row.Account.String
	if account == "" {
		return false
	}
	if cfg.Nodes != nil {
		if node := cfg.Nodes.DeviceOf(agent); node != "" {
			facts := row.StopFactsMap()
			failureID, err := strconv.ParseInt(facts["failure_event"], 10, 64)
			return facts["login_node"] == node && err == nil && failureID > 0 &&
				cfg.Nodes.AccountLoginFailed(node, account, facts["login_folder"], failureID)
		}
	}
	return (team.Accounts{Home: cfg.Home}).Stalled(account).LoginExpired()
}

// loginStart identifies starts and failed sessions where a login can help. A failed session can still have its terminal.
func (p *Parts) loginStart(cfg Config, agent string, row *db.AgentState) (required string, eligible bool, err error) {
	if row != nil {
		switch {
		case row.State == states.Stalled && verdict.ParseStuckKind(row.StopKind.String) == verdict.StuckLogin:
			required = row.Account.String
			if !p.expiredLogin(cfg, agent, row) {
				return "", false, nil
			}
		case row.Terminal.String != "" && !row.Closed() || !states.Evaluated[row.State]: // a closed one's pane holds no session
			return "", false, nil
		}
	}
	handoff, err := db.InFlightFor(p.db, agent)
	return required, err == nil && handoff == nil, err
}

func (p *Parts) loginStatus(cfg Config, launch *lifecycle.Launcher, agent string, row *db.AgentState) (string, *team.LoginNeed) {
	required, eligible, err := p.loginStart(cfg, agent, row)
	if err != nil || !eligible {
		return "", nil
	}
	if placer, ok := placerOf(cfg); ok && placer.OldTool(agent).OldTool {
		return "", nil
	}
	target, held := p.loginTarget(cfg, agent)
	target.Required = required
	return launch.LoginStatus(agent, target, held)
}

func (p *Parts) pendingLoginTarget(cfg Config, agent string) (lifecycle.LoginTarget, bool, error) {
	row, err := db.GetAgentState(p.db, agent)
	if err != nil {
		return lifecycle.LoginTarget{}, false, err
	}
	required, eligible, err := p.loginStart(cfg, agent, row)
	if err != nil || !eligible {
		return lifecycle.LoginTarget{}, false, err
	}
	target, held := p.loginTarget(cfg, agent)
	target.Required = required
	if !held.None() || required != "" && !target.Local {
		return target, held.None(), nil
	}
	waiting, err := p.LC.Manager.WaitingFor(agent)
	if err == nil && !waiting && required != "" {
		waiting, err = db.CurrentTaskStillAsking(p.db, agent)
		if err == nil && !waiting {
			recovery := loginRecovery{accounts: team.Accounts{Home: cfg.Home}, nodes: cfg.Nodes}
			failure, failed := recovery.failure(p.db, agent, required)
			waiting = failed && (&team.Stall{Error: failure.Error}).LoginExpired() &&
				!recovery.lifted(p.db, agent, required, failure)
		}
	}
	if err != nil || !waiting {
		return lifecycle.LoginTarget{}, false, err
	}
	return target, true, nil
}

// LoginNeedFor serves the account part of a prepared start or a workspace move.
func (p *Parts) LoginNeedFor(cfg Config, agent, person, destination string) (*team.LoginNeed, string, error) {
	if p.LC == nil {
		return nil, "", nil
	}
	var target lifecycle.LoginTarget
	if destination == "" {
		waiting, eligible, err := p.pendingLoginTarget(cfg, agent)
		if err != nil || !eligible {
			return nil, "", err
		}
		target = waiting
	} else {
		if cfg.Nodes == nil || !cfg.Nodes.Takes(destination).None() || !p.hasLoginTool(cfg, destination, agent) {
			return nil, "", nil
		}
		target = lifecycle.LoginTarget{Machine: destination, Local: destination == cfg.Nodes.Self}
	}
	need, _ := p.LC.Launch.LoginNeededOn(agent, person, target)
	if need == nil {
		return nil, "", nil
	}
	return need, p.LC.Launch.PinOf(agent), nil
}
