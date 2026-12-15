package lifecycle

import (
	"slices"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/pause"
)

// Why a person's seat cannot start (AgentView.seat_wait): its person's say or task waits for it, and never runs on another person's
// account.
const (
	SeatMachineOff = "machine_off" // the workspace's machine is not held
	SeatNoAccount  = "no_account"  // its person has no account of the agent's vendor logged in on its machine
	SeatNotAllowed = "not_allowed" // the workspace's accounts rule leaves out every account of theirs
)

// SeatLogin is the login that ends a SeatNoAccount wait (AgentView.seat_login): an account of Vendor, Account when its person already added
// one, nil when they have none to log in.
type SeatLogin struct {
	Vendor  string  `json:"vendor"`
	Account *string `json:"account"`
}

// SeatWait is why agent, a person's seat, cannot start: SeatMachineOff while held, why its machine cannot take it whatever is logged in
// there (pause.MachineWhy), told first since an offline runner reports no accounts; else SeatNotAllowed, or SeatNoAccount with the login
// that ends it, when its person's accounts cannot run it. "" when it can start, or agent is no person's seat.
func (l *Launcher) SeatWait(agent, held string) (string, *SeatLogin) {
	_, person, err := paths.PersonSeat(l.Q, paths.AgentKey(l.Home, agent))
	if err != nil || person == "" {
		return "", nil
	}
	if pause.MachineWhy(held) != "" {
		return SeatMachineOff, nil
	}
	mine, err := team.AccountsOf(l.Q, person)
	if err != nil {
		return "", nil
	}
	vendor := l.Ports.Vendors.AgentVendor(agent)
	var named, leftOut []string // theirs, by the workspace's accounts rule
	allowed, _ := l.accountsRule(agent)
	for _, a := range paths.ListAccounts(l.Home) {
		if !mine[a] || l.Ports.Vendors.AccountVendor(a) != vendor {
			continue
		}
		if allowed == nil || slices.Contains(allowed, a) {
			named = append(named, a)
		} else {
			leftOut = append(leftOut, a)
		}
	}
	if len(named) == 0 && len(leftOut) > 0 { // logging one in would not start it
		return SeatNotAllowed, nil
	}
	m := l.machineOf(agent)
	if m.node != "" && m.dirs == nil { // its session is on a runner not heard from yet: held_on says so
		return "", nil
	}
	for _, a := range named {
		if m.node == "" && l.Ports.Accounts.MayStart(a) || m.dirs[a] != "" {
			return "", nil
		}
	}
	login := &SeatLogin{Vendor: vendor}
	if len(named) > 0 {
		login.Account = &named[0]
	}
	return SeatNoAccount, login
}
