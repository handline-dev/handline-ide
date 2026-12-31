package placement

import (
	"cmp"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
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
