package placement

import (
	"cmp"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
)

// tooOld is what a person reads of node's CLI of vendor when it cannot run model: "" unless another machine that is up has a newer
// version of that CLI and a login of the vendor whose model list holds model, so an update applies; then it is the CLI's name and its
// version on node. b is node's newest heartbeat. It reads other machines' heartbeats, the master's own among them, so it is asked
// outside the placer's lock.
func (p *Placer) tooOld(node, vendor, model string, b runner.Beat) string {
	have := b.Has.CLIVersions[vendor]
	if model == "" || have == "" {
		return ""
	}
	for _, other := range p.Reg.HeardNodes() {
		if other == node || !p.Reg.State(other).Up {
			continue
		}
		ob, _, heard := p.Reg.Heard(other)
		if !heard || !cliupdate.Newer(ob.Has.CLIVersions[vendor], have) {
			continue
		}
		for _, a := range ob.Accounts {
			if cmp.Or(a.Vendor, team.DefaultVendor) == vendor && !a.LoginFailed && slices.Contains(a.Models, model) {
				return strings.ToUpper(vendor[:1]) + vendor[1:] + " " + have + " is too old"
			}
		}
	}
	return ""
}

// ownModelWhy is why this machine's accounts do not have the model of n's agent, the zero Why when they do or nothing says: the one
// thing of its logins that holds it, as a start would only be refused for it at its first turn.
func (p *Placer) ownModelWhy(n need) nodes.Why {
	if n.anyLogin || !team.ListsModels(n.cli) {
		return nodes.Why{}
	}
	const heard = false // this machine sends itself no heartbeat
	if why := p.Reg.AccountsWhy(n.agent, n.cli, p.Reg.Self, runner.Beat{}, heard); why.Cause == team.OffNoModel {
		return why
	}
	return nodes.Why{}
}

func (p *Placer) oldReason(node string, n need, why nodes.Why, beat runner.Beat) hold.Reason {
	if why.Cause != team.OffNoModel {
		return hold.Reason{}
	}
	old := p.tooOld(node, n.cli, why.Model, beat)
	if old == "" {
		return hold.Reason{}
	}
	result := p.on(hold.DeviceUnfit, node, old+" for "+why.Model)
	result.Vendor, result.OldTool = n.cli, true
	if can, ok := beat.Has.CLIUpdates[n.cli]; ok {
		result.CanUpdate = &can
	}
	return result
}

// OldTool is the old CLI that holds the next session when no other machine can take it.
func (p *Placer) OldTool(agent string) hold.Reason {
	n, err := p.needOf(agent)
	if err != nil || n.agent == "" || !n.wait.None() || team.HasTerminal(p.DB, n.agent) {
		return hold.Reason{}
	}
	if n.assigner == "" {
		task, err := p.taskOf(n.agent)
		if err != nil {
			return hold.Reason{}
		}
		n.assigner = task.assigner
		if n.assigner == "" {
			n.assigner, err = addr.OwnerOf(p.DB, n.agent)
			if err != nil {
				return hold.Reason{}
			}
		}
	}
	var candidates []candidate
	if p.Reg.ShareOf != nil && n.assigner != "" {
		candidates, _ = p.candidates(n)
		for _, candidate := range candidates {
			if candidate.node != n.machine && !candidate.blocked && !candidate.loggedOut {
				return hold.Reason{}
			}
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	why := p.oldToolOn(n.machine, n)
	if why.OldTool {
		return why
	}
	for _, candidate := range candidates {
		if candidate.node == n.machine {
			continue
		}
		why = p.oldToolOn(candidate.node, n)
		if why.OldTool {
			return why
		}
	}
	return hold.Reason{}
}

// oldToolOn reports a CLI hold only when this machine can otherwise host the workspace.
func (p *Placer) oldToolOn(node string, n need) hold.Reason {
	if known, err := team.NodeKnown(p.DB, node); err != nil || (!known && node != p.Reg.Self) {
		return hold.Reason{}
	}
	if n.wsID != 0 && !p.hasCopy(n, node) {
		return hold.Reason{}
	}
	if n.gone != "" && node == n.home {
		return hold.Reason{}
	}
	if n.task != 0 {
		if why := p.taskShare(n, node); !why.None() {
			return hold.Reason{}
		}
	} else if why := p.unshared(node, n); !why.None() {
		return hold.Reason{}
	}
	return p.unfit(node, n)
}
