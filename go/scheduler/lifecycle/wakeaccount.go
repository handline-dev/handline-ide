package lifecycle

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

// wakeMove is a move a wake makes, written as moved_account once the launch on its account has happened: a wake that gives up first has
// moved nobody.
type wakeMove struct {
	from, trigger, reason string
	why                   string // WakePromptIn.MoveWhy; "" is the usage limit
}

// landing is where a closed agent's wake starts: to is the account it goes to, "" for its own (chosen at the launch); session is the
// one it resumes there, "" for a fresh start; move is the move this wake makes, if it makes one.
type landing struct {
	to, session string
	move        *wakeMove
}

// wakeAccount is the account a closed agent's wake lands on: its own when it can take it, else where Place, or at the wall MovePlan,
// sends it, starting fresh from its handoff (the prompt cache is per account). Why it left its own is the move's reason, not a path of its own. A wait sentence, and no landing, when
// it stays waiting. A fresh start (no session) has nothing to carry: the launch places it.
func (m *Manager) wakeAccount(agent string, row *db.AgentState, session string, s start, o WakeOpts) (landing, string) {
	own := row.Account.String
	if o.MovedTo != "" {
		if session != "" && o.MovedTo != own {
			m.recordUnlessKept(agent, session, "moved with no handoff")
			check(sessionstate.ForgetConversation(m.Q, agent))
			session = ""
		}
		return landing{to: o.MovedTo, session: session}, ""
	}
	if owed := m.moveOwed(agent, row); owed != nil {
		// A person moved it while it was closed: it starts on the new account from the handoff record.
		to, _ := owed["to"].(string)
		by, _ := owed["by"].(string)
		trigger, promptWhy, byWords := "forced", "You were moved", " (moved by "+agentName(m.Q, by)+")"
		if owed["trigger"] == "login" { // the daemon's own recovery off a blocked login, not a person's move
			trigger, promptWhy, byWords = "login", "Your login expired", ""
		}
		if v := m.Launch.CanChoose(agent, to); !v.OK {
			return landing{}, fmt.Sprintf("%s %s - waiting to start %s there%s", m.name(to), v.Why, agentName(m.Q, agent), byWords)
		}
		if session != "" {
			m.recordUnlessKept(agent, session, "moved with no handoff")
		}
		check(sessionstate.ForgetConversation(m.Q, agent)) // another account's prompt cache holds nothing of it: it starts from the handoff
		return landing{to, "", &wakeMove{own, trigger, m.moveReason(trigger, own), promptWhy}}, ""
	}
	if session == "" {
		if w := m.Launch.WakeWait(m.Q, agent, row); w != nil {
			return landing{}, m.Launch.DescribeWakeWait(w)
		}
		return landing{}, ""
	}
	// Past its cache's life the agent is on no account: it goes where the pick puts it, its own included, when that account's week gap is
	// a clear gain over its own's, else it stays. An agent held to its account (a pin, account_split manual) is placed there, so it stays.
	if !s.Warm && m.cachePast(agent, session, m.now()) {
		if to, _ := m.Launch.Place(agent, nil, ForTheDaemon); to != "" && to != own && m.Launch.WorthRepick(agent, own, to) {
			if kept, moved := m.moveElsewhere(agent, session, to, "its prompt cache has expired"); moved {
				return landing{to, kept, &wakeMove{own, "pinned", m.repickReason(agent, own, to), "Your prompt cache had expired"}}, ""
			}
		}
	}
	wait := m.Launch.WakeWait(m.Q, agent, row)
	switch {
	case wait == nil:
		return m.ownOrPlace(agent, own, session, o), ""
	case o.Person:
		// A person's start on a paused or walled account goes where there is room now.
		to, why := m.Launch.Place(agent, waitedOn(wait), ForAPerson)
		if to != "" {
			if l, ok := m.moveOff(agent, session, to, wait, "started by a person, "+wait.Account+" has no room", "Your account had no room"); ok {
				return l, ""
			}
			why = "its handoff could not be read whole"
		}
		return landing{}, m.Launch.DescribeWakeWait(wait) + "; not moved: " + why
	case wait.Slot:
		// Its account is paused or its workspace full. When that ends cannot be told, so it is never within the prompt cache's life: it
		// moves to an account that can take it, a warm restart too. With nowhere to go it waits.
		if to, _ := m.Launch.Place(agent, waitedOn(wait), ForTheDaemon); to != "" {
			if l, ok := m.moveOff(agent, session, to, wait, fmt.Sprintf("%s cannot take it", wait.Account), "Your account was paused or full"); ok {
				return l, ""
			}
		}
		return landing{}, m.Launch.DescribeWakeWait(wait)
	}
	return m.offTheWall(agent, session, wait)
}

// offTheWall is a resume whose account is at the wall: it moves where MovePlan, the gate an open agent at the wall passes too, sends it
// (unless the wall resets within the prompt cache's life), taking the session along. The handoff is the record the close took while
// the session was live; one missing a fact keeps the id, since the session is the only complete copy of the context.
func (m *Manager) offTheWall(agent, session string, wait *WakeWait) (landing, string) {
	kind := "usage"
	if wait.IsLong {
		kind = "usage_7d"
	}
	elsewhere, planWhy := "", ""
	if !wait.Assumed && !m.Handoff.BackingOff(m.Q, agent) {
		const starting = true // a wake asks, so the work waiting counts
		elsewhere, planWhy = m.Handoff.MovePlan(m.Q, agent, kind, starting)
	}
	if elsewhere != "" {
		why := fmt.Sprintf("pinned to %s at %d%% (%s)", wait.Account, wait.Pct, wait.Window)
		if l, ok := m.moveOff(agent, session, elsewhere, wait, why, ""); ok {
			m.noteSwitch(agent, kind, wait.Account, elsewhere, db.SwitchStarting)
			return l, ""
		}
	}
	// Returned, not logged: this is reached on every retry for as long as the window lasts, and each caller says it in its own place. The
	// reason it did not move rides along, so the wait does not read as if nothing had looked elsewhere.
	msg := m.Launch.DescribeWakeWait(wait)
	if planWhy != "" {
		msg += "; not moved: " + planWhy
	}
	return landing{}, msg
}

// ownOrPlace is a resume whose account is neither walled nor paused: it stays unless its own account cannot run it at all (CanChoose:
// another vendor's, left out, logged out, or not the account it is pinned to), and then goes where Place sends it. How much room its own
// has is the wall's and the pick's question, never a reason to leave a live cache here. With nowhere to go it stays, and the launch is
// what refuses it.
func (m *Manager) ownOrPlace(agent, own, session string, o WakeOpts) landing {
	stay := landing{session: session}
	if own == "" {
		return stay
	}
	v := m.Launch.CanChoose(agent, own)
	if v.OK {
		return stay
	}
	asker := ForTheDaemon
	if o.Person {
		asker = ForAPerson
	}
	to, _ := m.Launch.Place(agent, map[string]string{own: v.Why}, asker)
	if to == "" || to == own {
		return stay
	}
	said := m.name(own) + " " + v.Why
	kept, moved := m.moveElsewhere(agent, session, to, said)
	if !moved {
		return stay
	}
	return landing{to, kept, &wakeMove{own, "pinned", said + ".", "Your account could not take you"}}
}

// moveOff moves the resume off the account wait holds it on, to to: the move's reason is that wait.
func (m *Manager) moveOff(agent, session, to string, wait *WakeWait, logWhy, promptWhy string) (landing, bool) {
	kept, moved := m.moveElsewhere(agent, session, to, logWhy)
	if !moved {
		return landing{}, false
	}
	reason := waitReason(wait)
	if !wait.Slot {
		reason += m.landedWords(agent, to)
	}
	return landing{to, kept, &wakeMove{wait.Account, "pinned", reason, promptWhy}}, true
}
