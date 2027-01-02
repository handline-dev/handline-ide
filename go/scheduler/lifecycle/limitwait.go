package lifecycle

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/timefmt"
)

// LimitWait is the one answer to whether an agent waits at a usage limit and what can be done about it: the status, AgentView.limit_wait,
// and agent.switch_now all read it. A paused account or a full workspace is no limit: no switch solves it.
type LimitWait struct {
	Account      string // the account it waits on
	Cause        string // usage or usage_7d
	Since, Until int64  // Until is when Account has no full window left, 0 when not known
	Text         string // the status line
	LimitChoices
}

// LimitChoices is what an agent at a usage limit can do about it.
type LimitChoices struct {
	Accounts   []string      // the accounts agent.switch_now takes now, best first
	OtherTools []string      // the accounts with room of other tools, as otherTools orders them
	First      *AccountReset // set only when every account of its tool that it may use is at its limit
}

// switchable and noSwitch say whether a switch can be made at all (LimitChoices).
const switchable, noSwitch = false, true

// AccountReset is an account at its limit and when it is free, 0 when not known.
type AccountReset struct {
	Account string
	Until   int64
}

// LimitWait is the wait at a usage limit agent is in, nil for none. No row records the whole of it: it is read at each ask, so it ends when
// what holds the agent does.
func (v *Mover) LimitWait(agent string, row *db.AgentState) (w *LimitWait, err error) {
	defer catch(&err)
	w, from := v.limitHeld(agent, row)
	if w == nil {
		return nil, nil
	}
	can := switchable
	if v.startsAnew(row) {
		can = noSwitch
	}
	w.LimitChoices = v.launch().LimitChoices(agent, v.waitExclude(agent, from), can)
	return w, nil
}

// LimitHeld is LimitWait without the choices, for a caller that asks only what holds the agent and until when.
func (v *Mover) LimitHeld(agent string, row *db.AgentState) (w *LimitWait, err error) {
	defer catch(&err)
	w, _ = v.limitHeld(agent, row)
	return w, nil
}

// limitHeld is the wait and the account it is on, nil for none.
func (v *Mover) limitHeld(agent string, row *db.AgentState) (*LimitWait, string) {
	s, _ := v.waiting(agent, row)
	if s == nil {
		return nil, ""
	}
	w := &LimitWait{Account: s.From, Cause: s.Cause, Since: s.Since}
	if full := v.launch().FullWait(agent, s.From); full != nil {
		w.Until, w.Text = full.Reset, DescribeWakeWait(full)
	} else { // a park whose window is no longer full: it waits for the wake the park set
		w.Until = row.WakeAt.Int64
		w.Text = "wakes at " + timefmt.Stamp(w.Until, timefmt.Clock)
	}
	return w, s.From
}

// startsAnew is a closed agent with nothing to wake it in: it gets a new start, which switch_now cannot make.
func (v *Mover) startsAnew(row *db.AgentState) bool {
	return row.Closed() && row.Terminal.String == "" && v.M.keptWorktree(row) == ""
}

// waiting is the wait at a usage limit as the switch a park records, nil for none: the park's own row while its wake is ahead, else the
// one read from what holds a closed agent's wake, which derived says.
func (v *Mover) waiting(agent string, row *db.AgentState) (wait *db.AccountSwitch, derived bool) {
	m := v.M
	if row == nil || row.State == states.Stalled {
		return nil, false
	}
	if live := must(db.LiveSwitch(m.Q, row, m.now())); live != nil {
		if live.Phase != db.SwitchWaiting || v.launch().AccountUsage(live.From).Paused {
			return nil, false
		}
		// A wake that is wanted now and finds its workspace full waits for that slot, which no switch gives.
		if must(m.WouldWake(row)) && v.launch().WorkspaceWait(m.Q, agent) != nil {
			return nil, false
		}
		return live, false
	}
	wait = v.closedWait(agent, row)
	return wait, wait != nil
}

// closedWait is the wait of a closed agent whose wake an account's limit holds, as the switch a park at that limit records; nil for none.
func (v *Mover) closedWait(agent string, row *db.AgentState) *db.AccountSwitch {
	m := v.M
	if !row.Closed() {
		return nil
	}
	cause := must(m.ClosedWakeCause(agent, row))
	// The wake the hold is on is also a deadline come due: a park at the limit's, or one with a message or task still to be told.
	atWall := verdict.ParkReason(row.ParkReason.String) == verdict.ParkWall
	if cause == nil && (!m.wakeDue(row) || !atWall && !m.waitingFor(agent)) {
		return nil
	}
	from, long := v.heldAt(agent, row)
	if from == "" || v.launch().AccountUsage(from).Paused {
		return nil
	}
	kind := "usage"
	if long {
		kind = "usage_7d"
	}
	// It has waited since something first had to be told to it, not since its session closed.
	since := int64(math.MaxInt64)
	if cause != nil {
		for _, r := range cause.Requests {
			since = min(since, r.TS)
		}
	}
	if since == math.MaxInt64 {
		since = 0
	}
	return &db.AccountSwitch{Agent: agent, Cause: kind, From: from, Phase: db.SwitchWaiting, Since: max(since, row.ClosedAt.Int64)}
}

// heldAt is the account whose limit holds the wake of a closed agent, "" for none, and whether it is its long window. An agent a person
// moved waits on where it was sent; any other on its own account, or with no session to resume on the one the wake waits for.
func (v *Mover) heldAt(agent string, row *db.AgentState) (acct string, long bool) {
	m := v.M
	if owed := m.moveOwed(agent, row); owed != nil {
		to, _ := owed["to"].(string)
		if full := v.launch().FullWait(agent, to); full != nil && v.launch().WorkspaceWait(m.Q, agent) == nil {
			return to, full.IsLong
		}
		return "", false
	}
	w := v.launch().WakeWait(m.Q, agent, row)
	if w == nil || w.Slot {
		return "", false
	}
	if own := row.Account.String; own != "" && own != w.Account {
		if full := v.launch().FullWait(agent, own); full != nil {
			return own, full.IsLong
		}
	}
	return w.Account, w.IsLong
}

// FullWait is acct's limit as it holds agent, the full window that lifts last, so its Reset is when the account is free; nil when no
// window is full.
func (l *Launcher) FullWait(agent, acct string) *WakeWait {
	w := l.Ports.Usage.Wall(acct, agent)
	if w == nil {
		return nil
	}
	if w.Longer != nil {
		w = w.Longer
	}
	return &WakeWait{Account: acct, Label: l.Ports.Usage.Label(acct), Pct: w.Pct, Reset: w.Reset, Window: w.Label, IsLong: w.Long}
}

// LimitChoices is what agent, at a usage limit, can do: exclude is the accounts a switch does not go to (account -> why), noSwitch that
// no switch can be made whatever the accounts. A pinned agent has no choice.
func (l *Launcher) LimitChoices(agent string, exclude map[string]string, noSwitch bool) (c LimitChoices) {
	if l.PinOf(agent) != "" {
		return c
	}
	m := l.machineOf(agent)
	if !noSwitch {
		skip := maps.Clone(exclude)
		if skip == nil {
			skip = map[string]string{}
		}
		for acct := l.Closest(agent, skip); acct != ""; acct = l.Closest(agent, skip) {
			skip[acct] = "listed"
			if l.Ports.Usage.Wall(acct, agent) == nil {
				c.Accounts = append(c.Accounts, acct)
			}
		}
	}
	c.OtherTools = l.otherTools(m, agent)
	c.First = l.firstReset(m, agent)
	return c
}

// otherTools is the accounts of tools other than agent's that agent could move to, grouped by tool: the most room first in each
// group, the tool with the best account first.
func (l *Launcher) otherTools(m machine, agent string) []string {
	own := l.Ports.Vendors.AgentVendor(agent)
	allowed, _ := l.accountsRule(agent)
	others := l.othersAccounts(agent)
	tools, room := map[string]string{}, map[string]float64{}
	var out []string
	for _, a := range paths.ListAccounts(l.Home) {
		tool := l.Ports.Vendors.AccountVendor(a)
		if tool == own || !l.loggedInOn(m, a) || others[a] || allowed != nil && !slices.Contains(allowed, a) {
			continue
		}
		if l.Ports.Usage.Read(a).Paused || l.Ports.Usage.Wall(a, agent) != nil || !l.Ports.Usage.Admit(a, agent, tool, "").Fits {
			continue
		}
		h, ok := l.Ports.Usage.Headroom(a)
		if !ok {
			h = 0
		}
		tools[a], room[a] = tool, h
		out = append(out, a)
	}
	slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(room[b], room[a]) })
	rank := map[string]int{}
	for _, a := range out {
		if _, seen := rank[tools[a]]; !seen {
			rank[tools[a]] = len(rank)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(rank[tools[a]], rank[tools[b]]) })
	return out
}

// firstReset is the first account to be free when every account of agent's tool that it may use is at its limit, else nil: a paused or
// logged-out one is not at its limit.
func (l *Launcher) firstReset(m machine, agent string) *AccountReset {
	vendor := l.Ports.Vendors.AgentVendor(agent)
	var first *AccountReset
	rank := func(until int64) int64 {
		if until == 0 {
			return math.MaxInt64
		}
		return until
	}
	for _, a := range paths.ListAccounts(l.Home) {
		if l.leftOut(agent, a) != "" {
			continue
		}
		if l.Ports.Usage.Read(a).Paused {
			return nil
		}
		if l.Ports.Usage.NotFor(a, vendor) {
			continue
		}
		w := l.FullWait(agent, a)
		if w == nil || !l.loggedInOn(m, a) {
			return nil
		}
		if first == nil || rank(w.Reset) < rank(first.Until) {
			first = &AccountReset{Account: a, Until: w.Reset}
		}
	}
	return first
}
