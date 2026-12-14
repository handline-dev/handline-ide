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
	SeatNoAccount  = "no_account"  // its person added no account of the agent's vendor
	SeatNotAllowed = "not_allowed" // the workspace's accounts rule leaves out every account of theirs
)

// SeatWait is why agent, a person's seat, cannot start: SeatMachineOff while held, the start gate's reason for it, is its machine's
// (pause.MachineWhy), told first since an offline runner reports no accounts; else SeatNoAccount or SeatNotAllowed when its person's
// accounts cannot run it. "" when it can start, or agent is no person's seat.
func (l *Launcher) SeatWait(agent, held string) string {
	_, person, err := paths.PersonSeat(l.Q, paths.AgentKey(l.Home, agent))
	if err != nil || person == "" {
		return ""
	}
	if pause.MachineWhy(held) != "" {
		return SeatMachineOff
	}
	mine, err := team.AccountsOf(l.Q, person)
	if err != nil {
		return ""
	}
	vendor := l.Ports.Vendors.AgentVendor(agent)
	var theirs []string
	for _, a := range paths.ListAccounts(l.Home) {
		if mine[a] && l.Ports.Vendors.AccountVendor(a) == vendor {
			theirs = append(theirs, a)
		}
	}
	if len(theirs) == 0 {
		return SeatNoAccount
	}
	if allowed, _ := l.accountsRule(agent); allowed != nil && !slices.ContainsFunc(theirs, func(a string) bool { return slices.Contains(allowed, a) }) {
		return SeatNotAllowed
	}
	return ""
}
