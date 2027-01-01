package lifecycle

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/addr"
)

// startupScreens is the relaunch's gate before the wake prompt: a no-op when nothing is showing, else a decision. It runs ahead of
// typeable_now, which refuses these screens as dialogs and would leave them unanswered. The session has just started, so any dialog is a
// start-up one. The deliver paths only check typeable_now, so they wait and the blocked sweep reports it.
func (m *Manager) startupScreens(agent, handle string) (bool, string) {
	defer m.Term.DriverScope()()
	if m.Term.TrustPromptShowing(handle) {
		// The launch marked the worktree trusted in the account's config (Spawns.Trust), so this screen means that write did not happen.
		shown := m.Term.TrustPromptFolder(handle)
		m.Log("  %s: the folder-trust dialog showed for %s although the launch marks its worktree trusted", agent, shown)
		recorded := ""
		if row := must(db.GetAgentState(m.Q, agent)); row != nil {
			recorded = m.Spawn.WorktreePath(row.Worktree.String)
		}
		return m.raiseTrustPrompt(agent, shown, recorded)
	}
	handled, why := m.handleStartupDialog(agent, handle)
	if !handled {
		return true, "clear"
	}
	return false, why
}

// handleStartupDialog is any other dialog a launch stops at - the vendor's screens change, and each one that was not named left the
// wake failing until it read FATAL with no word of what was on screen. handled is false when there is none. Nothing is pressed: a dialog
// the daemon is not given to answer is a person's, shown in its own words.
func (m *Manager) handleStartupDialog(agent, handle string) (handled bool, why string) {
	seen := m.Term.ScreenBlocker(handle)
	if seen == nil || seen.Kind != term.Modal {
		return false, ""
	}
	return true, m.raiseDialogStall(agent, seen)
}

// dialogUntyped ends the fixed words of a start-up dialog stall's detail; what the screen showed follows it.
const dialogUntyped = " - nothing was typed into it. "

// dialogAsk is what the dialog on the screen asks, as the screen showed it, "" when it showed nothing.
func dialogAsk(seen *term.Blocker) string {
	return strings.TrimRight(strings.TrimSpace(seen.Detail), ".")
}

// raiseDialogStall: STALLED until the dialog is gone, which the sweep lifts when the screen is read clear. No task is made: the agent's
// view says it waits on the founder (needs_you, kind dialog) for as long as the stall lasts, once however often it is met.
func (m *Manager) raiseDialogStall(agent string, seen *term.Blocker) string {
	if row := must(db.GetAgentState(m.Q, agent)); row != nil && stalledAs(row, verdict.StuckDialog) {
		return row.Detail.String
	}
	why := fmt.Sprintf("%s's terminal is showing a %s only a person answers%s%s", agent, DialogStall, dialogUntyped, seen.Reason())
	m.stop(agent, sessionstate.Cause{Kind: verdict.StuckDialog, What: clip300(why), Facts: map[string]string{"ask": dialogAsk(seen)}})
	m.Log("  %s: %s", agent, why)
	return why
}

// raiseTrustPrompt: the agent's vendor is sitting at its folder-trust screen - nothing is typed, since typed text is not a choice there,
// it is a coin flip landing on whatever the vendor's own default is (claude's: "No, exit"). STALLED and raised to the founder rather
// than retried: the screen does not resolve itself.
func (m *Manager) raiseTrustPrompt(agent, shown, recorded string) (bool, string) {
	// Already raised: a later wake - the next tick, an ask, a key on the bridge - meets the same screen and would raise the same request again.
	if row := must(db.GetAgentState(m.Q, agent)); row != nil && stalledAs(row, verdict.StuckTrust) {
		return false, row.Detail.String
	}
	acct := m.Agents.CurrentAccount(m.Q, agent)
	if acct == "" {
		acct = "none"
	} else {
		acct = m.name(acct)
	}
	if shown == "" {
		shown = "an unreadable folder"
	}
	if recorded == "" {
		recorded = "unknown"
	}
	why := fmt.Sprintf("%s's terminal is showing %s's %s for %s (account %s, recorded worktree %s) - nothing was typed into it",
		addr.Ref(agent), m.Agents.VendorName(agent), TrustStall, shown, acct, recorded)
	check(m.Agents.RaiseDecision(m.Q, agent, TrustDecision+" "+why, why))
	m.stop(agent, sessionstate.Cause{Kind: verdict.StuckTrust, What: clip300(why), Facts: map[string]string{"folder": shown}})
	m.Log("  %s: %s", agent, why)
	return false, why
}
