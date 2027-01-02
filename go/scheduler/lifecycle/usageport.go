package lifecycle

import (
	"math"
	"sync"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
)

// UsageAdapter is the UsagePort the launch and the wake read, over the usage package's status, pick and load.
type UsageAdapter struct {
	Env *usage.Env
	Q   db.Q
	// snap, when set, is the one reading of every account's load this adapter answers from, instead of reading the board for each ask.
	snap *loadSnap
}

// loadSnap is a lazily taken usage.LoadSnapshot; a read that cannot be taken is returned each time, not kept.
type loadSnap struct {
	mu sync.Mutex
	s  *usage.LoadSnapshot
}

// loads is ReadAll for one ask: from the snapshot of a scoped adapter, else a fresh reading.
func (u *UsageAdapter) loads(exclude string) (map[string]*usage.Load, error) {
	if u.snap == nil {
		return u.Env.ReadAll(u.Q, exclude)
	}
	u.snap.mu.Lock()
	if u.snap.s == nil {
		s, err := u.Env.SnapshotLoads(u.Q)
		if err != nil {
			u.snap.mu.Unlock()
			return nil, err
		}
		u.snap.s = s
	}
	s := u.snap.s
	u.snap.mu.Unlock()
	return s.Without(exclude)
}

// Scoped is this adapter answering every load from one reading taken at its first ask: for a read that asks about many agents.
func (u *UsageAdapter) Scoped() *UsageAdapter {
	return &UsageAdapter{Env: u.Env, Q: u.Q, snap: &loadSnap{}}
}

var _ UsagePort = (*UsageAdapter)(nil)

// Read is the account's usage status as launch uses it.
func (u *UsageAdapter) Read(acct string) AccountStatus { return u.statusOf(acct, u.Env.Read(acct)) }

// ReadAs is Read as it applies to agent's model.
func (u *UsageAdapter) ReadAs(acct, agent string) AccountStatus {
	return u.statusOf(acct, u.Env.ReadAs(acct, agent))
}

// Wall is usage's one answer to whether the account is at its limit for agent's model.
func (u *UsageAdapter) Wall(acct, agent string) *usage.Wall {
	return u.Env.ReadAs(acct, agent).AtWall()
}

func (u *UsageAdapter) statusOf(acct string, st *usage.AccountStatus) AccountStatus {
	out := AccountStatus{Exists: st.Exists, Stale: st.Stale(), AgeS: st.AgeS(), ShortTrusted: st.ShortTrusted(), LongTrusted: st.LongTrusted(),
		ShortLabel: st.Short.Label(), LongLabel: st.Long.Label(), ShortReset: st.Short.Reset, LongReset: st.Long.Reset, Unmetered: st.Unmetered,
		Paused: u.Env.PausedWhy(acct) != "", WeekLine: st.WeekLine}
	return out
}

// PickAccount is the usage pick of the best candidate for agent: a never-run account is a real place to go, and this is the one caller about
// to place an agent, so a carried or idle-floored candidate is asked fresh. No candidate, a load or a pick that cannot be read picks
// nobody: fail closed. (usage.PickOpts reads no candidates as every account, which would place an agent on one it may not run on.)
func (u *UsageAdapter) PickAccount(candidates []string, agent string) string {
	return u.pick(candidates, agent, agent)
}

// PickBeside is PickAccount with agent's own load counted.
func (u *UsageAdapter) PickBeside(candidates []string, agent string) string {
	return u.pick(candidates, agent, "")
}

func (u *UsageAdapter) pick(candidates []string, agent, exclude string) string {
	if len(candidates) == 0 {
		return ""
	}
	loads, err := u.loads(exclude)
	if err != nil {
		return ""
	}
	picked, _, err := u.Env.Pick(u.Q, usage.PickOpts{Candidates: candidates, Bootstrap: true, Load: loads, Agent: agent})
	if err != nil {
		return ""
	}
	return picked
}

// OverPace is why the usage policy starts no extra hands on any of accts.
func (u *UsageAdapter) OverPace(accts []string) string { return u.Env.OverPace(accts) }

// NotFor is whether no agent of vendor is ever placed on the account (another vendor's, its cycle ended, paused, or unreadable).
func (u *UsageAdapter) NotFor(acct, vendor string) bool { return u.Env.NotFor(acct, vendor) != "" }

// PickReasons is the pick's reasons with no live refresh: a display must not cost a network call. A load that cannot be read gives none.
func (u *UsageAdapter) PickReasons(candidates []string, agent string) []usage.Reason {
	loads, err := u.loads(agent)
	if err != nil {
		return nil
	}
	_, reasons, _ := u.Env.Pick(u.Q, usage.PickOpts{Candidates: candidates, Bootstrap: true, Load: loads, Agent: agent})
	return reasons
}

// Admit is the Fits tier of verdict.Admit for the account.
func (u *UsageAdapter) Admit(acct, agent, vendor, model string) verdict.Admission {
	return u.Env.FitAdmission(acct, agent, vendor, model)
}

// Standing is usage's standing of the account for agent's start, agent's own load left out; a load that cannot be read tells neither
// a gap nor a runway.
func (u *UsageAdapter) Standing(acct, agent string) usage.Standing {
	loads, err := u.loads(agent)
	if err != nil {
		return usage.Standing{RunwayS: math.Inf(1)}
	}
	return u.Env.Standing(acct, agent, loads[acct])
}

// Label is the account's name as a person or an agent reads it in a sentence: its tool follows it when another account has its label.
func (u *UsageAdapter) Label(acct string) string { return u.Env.NameOf(acct) }

// ManualSplit is whether the person whose accounts agent runs on has anything but account_split auto: manual, none of their own, or one
// that cannot be read, which keeps the agent where it is.
func (u *UsageAdapter) ManualSplit(agent string) bool {
	split, err := team.AccountSplitOf(u.Q, agent)
	return err != nil || split != config.SplitAuto
}

// Headroom is what the account's weekly bucket still holds.
func (u *UsageAdapter) Headroom(acct string) (float64, bool) { return u.Env.Headroom(acct) }

// StartFit is usage's start test of the account for agent; a load that cannot be read fits nothing.
func (u *UsageAdapter) StartFit(acct, agent string) string {
	loads, err := u.loads(agent)
	if err != nil {
		return "its load cannot be read: " + err.Error()
	}
	return u.Env.StartFit(acct, agent, loads[acct])
}

// MidTurn is every agent mid-turn, agent left out; nil when the count cannot be read.
func (u *UsageAdapter) MidTurn(q db.Q, agent string) []string {
	by, err := u.Env.ActiveByAccount(q)
	if err != nil {
		return nil
	}
	var out []string
	for _, names := range by {
		for _, a := range names {
			if a != agent {
				out = append(out, a)
			}
		}
	}
	return out
}

// StatusAdapter is the StatusPort: what the daemon knows of an agent's session, its id and context from its status file.
type StatusAdapter struct {
	Env          *usage.Env
	Q            db.Q
	LocalSession func(string) string
}

var _ StatusPort = (*StatusAdapter)(nil)

// ReadForAgent is the agent's session id and context use from its status file.
func (s *StatusAdapter) ReadForAgent(agent, account string) SessionStatus {
	st := s.Env.ReadForAgent(agent, account)
	runner, identified, sameMachine := FilterSessionReading(s.Q, agent, st)
	out := SessionStatus{SessionID: st.SessionID}
	if out.SessionID == "" && !runner && identified && sameMachine && s.LocalSession != nil {
		out.SessionID = s.LocalSession(agent)
	}
	if out.SessionID == "" && !runner && !identified && sameMachine {
		out.SessionID, _ = db.LiveChatSession(s.Q, agent)
	}
	if st.CtxPct != nil {
		out.CtxPct = *st.CtxPct
	}
	return out
}

// FilterSessionReading discards local session data when it cannot describe the current launch.
func FilterSessionReading(q db.Q, agent string, st *usage.AccountStatus) (bool, bool, bool) {
	handle, _ := db.Terminal(q, agent)
	node, _, runner := term.OnRunner(handle)
	session, launchNode, identified, prepared, err := db.CurrentSession(q, agent)
	if err != nil {
		identified = true
		session = ""
	}
	sameMachine := err == nil && (!prepared || node == launchNode)
	if !sameMachine {
		session = ""
	}
	if runner || !sameMachine || (identified && (session == "" || st.SessionID != session)) {
		st.CtxPct, st.CtxUsed, st.CtxSize = nil, nil, 0
		st.Transcript, st.ModelID = "", ""
	}
	if runner || identified || !sameMachine {
		st.SessionID = session
	}
	return runner, identified, sameMachine
}
