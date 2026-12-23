package lifecycle

import (
	"slices"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/pause"
)

const (
	SeatMachineOff = "machine_off"
	SeatNoAccount  = "no_account"
	SeatNotAllowed = "not_allowed"
)

// ToolMissingWhy is the machine reason when the agent's tool is not installed there.
const ToolMissingWhy = "the tool is not installed"

// LoginTarget is the machine to evaluate. Required is the account an expired session must log back into.
type LoginTarget struct {
	Machine  string
	Local    bool
	Required string
}

// LoginNeededOn reads account eligibility for a prospective launch, including when the target machine has no workspace.
func (l *Launcher) LoginNeededOn(agent, person string, destination LoginTarget) (*team.LoginNeed, bool) {
	node := destination.Machine
	if destination.Local {
		node = ""
	}
	target := l.machineAt(node)
	if destination.Local && l.Ports.OwnLogins != nil {
		target.logins = l.Ports.OwnLogins()
	}
	if node != "" && target.dirs == nil {
		return nil, false
	}
	mine, err := team.AccountsOf(l.Q, person)
	if err != nil {
		return nil, false
	}
	vendor := l.Ports.Vendors.AgentVendor(agent)
	if _, available := team.WebLoginArgv(vendor); !available {
		return nil, false
	}
	allowed, _ := l.accountsRule(agent)
	pin := l.PinOf(agent)
	if destination.Required != "" && pin != "" && destination.Required != pin {
		return nil, false
	}
	required := destination.Required
	if required == "" {
		required = pin
	}
	refused := l.modelRefused(agent)
	out := &team.LoginNeed{Machine: destination.Machine, Vendor: vendor, Accounts: []string{}}
	hasVendor, allowedVendor := false, false
	for _, account := range paths.ListAccounts(l.Home) {
		if !mine[account] || l.Ports.Vendors.AccountVendor(account) != vendor {
			continue
		}
		hasVendor = true
		if (required != "" && required != account) || (allowed != nil && !slices.Contains(allowed, account)) {
			continue
		}
		allowedVendor = true
		if destination.Required == "" && l.loggedInOn(target, account) {
			return nil, false
		}
		if isRefused(refused, account) || !l.fitsAfterLogin(agent, account, vendor, pin) {
			continue
		}
		out.Accounts = append(out.Accounts, account)
	}
	if len(out.Accounts) == 0 && (required != "" || allowed != nil || hasVendor) {
		return nil, allowed != nil && !allowedVendor
	}
	if len(out.Accounts) > 1 {
		best := l.Ports.Usage.PickAccount(out.Accounts, agent)
		if index := slices.Index(out.Accounts, best); index > 0 {
			copy(out.Accounts[1:index+1], out.Accounts[:index])
			out.Accounts[0] = best
		}
	}
	return out, false
}

// fitsAfterLogin checks the account gates that would remain after its login.
func (l *Launcher) fitsAfterLogin(agent, account, vendor, pin string) bool {
	if paths.Removing(l.Home, account) {
		return false
	}
	status := l.Ports.Usage.Read(account)
	if status.Paused || (pin == "" || !status.Unmetered) && !l.Ports.Usage.Admit(account, agent, vendor).Fits {
		return false
	}
	stall := (team.Accounts{Home: l.Home}).Stalled(account)
	return stall == nil || stall.LoginExpired()
}

// LoginStatus is the login and seat state for the agent on its own machine.
func (l *Launcher) LoginStatus(agent string, destination LoginTarget, held string) (string, *team.LoginNeed) {
	key := paths.AgentKey(l.Home, agent)
	_, person, err := paths.PersonSeat(l.Q, key)
	if err != nil {
		return "", nil
	}
	seat := person != ""
	if held != "" {
		switch {
		case seat && pause.MachineWhy(held) != "":
			return SeatMachineOff, nil
		case !seat && actor.KindOf(key) == actor.Agent && pause.MachineWhy(held) == ToolMissingWhy:
			// An owner's agent has no seat to wait on; the need still tells the person which tool to install.
			person, err = addr.OwnerOf(l.Q, key)
			if err == nil && actor.IsPerson(person) {
				return "", &team.LoginNeed{Machine: destination.Machine, Vendor: l.Ports.Vendors.AgentVendor(agent), Accounts: []string{}, ToolMissing: true}
			}
		}
		return "", nil
	}
	if !seat {
		if actor.KindOf(key) != actor.Agent {
			return "", nil
		}
		person, err = addr.OwnerOf(l.Q, key)
		if err != nil {
			return "", nil
		}
	}
	if !actor.IsPerson(person) {
		return "", nil
	}
	need, excluded := l.LoginNeededOn(agent, person, destination)
	switch {
	case seat && excluded:
		return SeatNotAllowed, nil
	case seat && need != nil:
		return SeatNoAccount, need
	}
	return "", need
}
