package compose

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/dialogs"
	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/promptrows"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/agentview"
	"github.com/handline/handline/go/internal/heal"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/session"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// titles is the card's title for a need the agent's session or a hook reports, by its kind.
var titles = map[string]string{"permission": "Waiting for your OK", "question": "Asked you a question", "usage": "Usage limit: choose what to do",
	"dialog": "Waiting at a dialog"}

// movedOn is whether the agent's own turn went on past the prompt the wait file names: it asked, reported or
// committed after the prompt was raised, so the prompt was answered. A wait that names no event is left showing rather than guessed at.
func movedOn(q db.Q, agent string, w map[string]any) bool {
	after, ok := hooks.WaitID(w)
	if !ok {
		return false
	}
	last, found, err := db.LastActivityID(q, agent, session.MovedOnKinds)
	return err == nil && found && last > after
}

// localTerminals is this machine's terminals, nil when it could not say (or there is no host): a session is only looked up here.
func (p *Parts) localTerminals() map[string]bool {
	if p.LC == nil || p.LC.term == nil {
		return nil
	}
	return p.LC.term.LocalTerminals()
}

// switchOffer is the card for an agent parked at its wall because no account has room: it goes to the closest one if a person says so, and
// goes on waiting if nobody does. Asked live, so the account offered is one that can take it now.
func (p *Parts) switchOffer(agent string) *agentview.NeedsYou {
	if p.LC == nil || p.LC.Mover == nil {
		return nil
	}
	to, since, err := p.LC.Mover.SwitchOffer(agent)
	if err != nil || to == "" {
		return nil
	}
	return &agentview.NeedsYou{Kind: dialogs.SwitchOffer, Source: "daemon", Since: since, Account: to, Title: "Every account is at its limit",
		Text: p.LC.Mover.OfferWords(to)}
}

// needsYou is where an agent's need of a person comes from, never the screen: its session file saying waiting (terminalSession, the one
// reader of a terminal agent's session) and the PermissionRequest hook's wait file. An agent not there to wait (no row, closed, no live
// session) needs nobody; a live session not waiting is past the prompt whatever the wait file says, as that file goes only when the call
// ran or the turn ended. The wait file counts while the row is running: a session at a prompt sends no Stop. With Config.NotifiedNeedsYou,
// a prompt hooks.Notified reports unanswered counts too. Any of them said before the agent's card was last answered ends with it.
func (p *Parts) needsYou() func(agent string) *agentview.NeedsYou {
	home, q, notified := p.home, p.db, p.notified
	agentVendor := vendors{home: home, roster: team.NewRosterOn(q, home)}.AgentVendor
	return func(agent string) *agentview.NeedsYou {
		row, err := db.GetAgentState(q, agent)
		if err != nil || row == nil {
			return nil
		}
		// The daemon's own record of an agent waiting on a person: a start-up dialog it will not answer, a dialog it cannot get past, an
		// agent it could not heal. One card for the event, and it goes when the dialog closes or the trouble does. A closed agent has it
		// too: its starts for waiting work are what failed.
		if row.StopNeeded() {
			if n := stallNeed(q, row, agentVendor(agent), p.accountLabel); n != nil {
				return n
			}
		}
		if row.ClosedAt.Valid && row.ClosedAt.Int64 != 0 {
			return nil
		}
		if n := captureNeed(q, agent); n != nil {
			return n
		}
		if p.chatSession(agent) {
			return streamNeed(q, agent, row)
		}
		var sess *sessionRec
		if rec, _, found := p.terminalSession(agent, p.localTerminals()); found == sessionFound {
			sess = &rec
		}
		answered := answeredAt(q, agent)
		settled := func(at int64) bool { return at > 0 && at <= answered } // said before a person answered its card
		if sess != nil && sess.Status != "waiting" {
			return nil
		}
		w := hooks.ReadWait(home, agent)
		// Claude Code saying nobody answered comes first; a question is left to its own card.
		if since, ok := hooks.Notified(home, agent); notified && ok && !settled(since) && w["tool"] != "AskUserQuestion" {
			return &agentview.NeedsYou{Kind: "permission", Source: "notification", Since: since, Title: titles["permission"]}
		}
		if since, _ := w["since"].(float64); w != nil && row.State == states.Running && !settled(int64(since)) && !movedOn(q, agent, w) {
			tool, _ := w["tool"].(string)
			command, _ := w["command"].(string)
			kind := "permission"
			if tool == "AskUserQuestion" {
				kind = "question"
			}
			return &agentview.NeedsYou{Kind: kind, Source: "hook", Since: int64(since), Title: titles[kind],
				Text: agentview.AskLine(tool, command, worktreepaths.RecordedPath(row.Worktree.String))}
		}
		if sess != nil && !settled(sess.UpdatedAt/1000) {
			s := peerinbox.Session{Status: sess.Status, WaitingFor: sess.WaitingFor}
			kind := s.NeedsKind()
			return &agentview.NeedsYou{Kind: kind, Source: "session", Since: sess.UpdatedAt / 1000, Title: titles[kind], Text: sess.WaitingFor}
		}
		return nil
	}
}

// atDialog is whether agent's row says it waits on a person at its own prompt: its session or a hook says so, not the daemon's own cards.
func (p *Parts) atDialog(agent string) bool {
	n := p.needsYou()(agent)
	return n != nil && (n.Source == "hook" || n.Source == "session" || n.Source == "notification")
}

// streamNeed is a Chat agent's need of a person: the ask its session made on its stream, while that prompt is open. Its hooks' wait file
// and Notification say the same ask again, so they are not read.
func streamNeed(q db.Q, agent string, row *db.AgentState) *agentview.NeedsYou {
	var kind string
	var since int64
	var title string
	var tool, command sql.NullString
	err := q.QueryRow("SELECT kind, first_seen, title, json_extract(detail, '$.tool'), json_extract(detail, '$.command') FROM prompt_blocks "+
		"WHERE agent = ? AND gone_at IS NULL AND json_extract(detail, '$.source') = 'stream' ORDER BY id DESC LIMIT 1", agent).
		Scan(&kind, &since, &title, &tool, &command)
	if err != nil {
		return nil
	}
	text := title // a question's own words
	if kind != "question" {
		text = agentview.AskLine(tool.String, command.String, worktreepaths.RecordedPath(row.Worktree.String))
	}
	return &agentview.NeedsYou{Kind: kind, Source: "stream", Since: since, Title: titles[kind], Text: text}
}

// captureNeed is an agent's ask to capture an app's window (hl screen), while its prompt is open: its session runs the command that waits,
// so neither its hooks nor its session file say it waits.
func captureNeed(q db.Q, agent string) *agentview.NeedsYou {
	since, title, ok := promptrows.Newest(q, agent, "capture")
	if !ok {
		return nil
	}
	return &agentview.NeedsYou{Kind: "permission", Source: "capture", Since: since, Title: titles["permission"], Text: title}
}

// answeredAt is when a person last answered one of agent's prompts on its card, 0 for never. A wait the hooks or the session file
// reported before then was that prompt, so it ends with the answer and does not outlive the card. A capture ask is none of those waits:
// hl screen waits on it in the background while the agent goes on to others, so its answer ends none of them.
func answeredAt(q db.Q, agent string) int64 {
	var at sql.NullInt64
	// An error reads as never: no wait ends early.
	_ = q.QueryRow("SELECT MAX(answered_at) FROM prompt_blocks WHERE agent = ? AND answer_ok = 1 "+
		"AND json_extract(detail, '$.source') IS NOT ?", agent, prompts.CaptureSource).Scan(&at)
	return at.Int64
}

// stallNeed is the card for a stall the daemon raised itself, one of six kinds: the title and the sentence under it are fixed here, from the
// stalled row's detail, so the two paths that raise a dialog stall (the launch's and the sender's) say the same thing. nil for a stall it has no card for.
func stallNeed(q db.Q, row *db.AgentState, vendor string, label func(acct string) string) *agentview.NeedsYou {
	need := func(kind, title, text string) *agentview.NeedsYou {
		return &agentview.NeedsYou{Kind: kind, Source: "daemon", Since: row.StopSince.Int64, Title: title, Text: text}
	}
	// A start that failed says so in plain words; the launcher's own reason goes beside it, for a Details fold.
	failed := func(kind, title string) *agentview.NeedsYou {
		why := row.StopFactsMap()["why"]
		n := need(kind, title, startFailedText(q, why))
		n.Detail = why
		return n
	}
	facts := row.StopFactsMap()
	tool := "The agent tool"
	account, _ := cli.Lookup(vendor)
	if models, ok := account.(cli.ModelLister); ok {
		tool = models.Title()
	}
	switch verdict.ParseStuckKind(row.StopKind.String) {
	case verdict.StuckTrust:
		folder := facts["folder"]
		if folder == "" {
			folder = "its folder"
		}
		return need("trust", verdict.StuckTrust.Title(), tool+" is asking whether to trust the files in "+folder+". Only you can answer it, in the terminal.")
	case verdict.StuckDialog:
		ask := facts["ask"]
		if ask == "" {
			ask = "a question"
		}
		return need("dialog", verdict.StuckDialog.Title(), tool+" is asking "+ask+". Only you can answer it, in the terminal.")
	case verdict.StuckStuck:
		n := need("stuck", verdict.StuckStuck.Title(), strings.TrimPrefix(heal.CardText, "stuck: "))
		n.Detail = facts["why"]
		return n
	case verdict.StuckStart:
		return failed("start_failed", verdict.StuckStart.Title())
	case verdict.StuckWake:
		return failed("no_session", verdict.StuckWake.Title())
	case verdict.StuckLogin:
		if facts["cause"] == lifecycle.NoAccountCause {
			n := need("credits", verdict.StuckLogin.Title(), "No account can take it now. It starts again by itself once one can.")
			n.Detail = facts["why"]
			return n
		}
		if facts["cause"] != tick.CreditsStall {
			return nil
		}
		n := need("credits", "Its model can't run on any account",
			label(facts["account"])+" has no usage credits for "+facts["model"]+", and no other account can take it.")
		n.Detail = facts["why"]
		return n
	}
	return nil
}

// accountLabel is the account's name as a person sees it, the key when it has none or the lifecycle is not wired.
func (p *Parts) accountLabel(acct string) string {
	if p.LC == nil || p.LC.usage == nil {
		return acct
	}
	return p.LC.usage.NameOf(acct)
}

// onNode finds the runner a launcher's reason names: "node <id> is not linked".
var onNode = regexp.MustCompile(`\bnode ([0-9a-f]{6,})\b`)

// startFailedText is a failed start in a person's words, from the launcher's reason why: its machine offline, its terminal gone; any
// other reason is said as its first line. The reason itself goes in the card's detail too.
func startFailedText(q db.Q, why string) string {
	machine := "its machine"
	if m := onNode.FindStringSubmatch(why); m != nil {
		if n, _ := db.NodeName(q, m[1], sysres.MachineName()); n != "" {
			machine = "its machine (" + n + ")"
		}
	}
	switch {
	case strings.Contains(why, "is not linked to this main computer"):
		return fmt.Sprintf("Could not start: %s is offline.", machine)
	case strings.Contains(why, "no server running"), strings.Contains(why, "is not alive"):
		return "Could not start: its terminal is gone."
	case why == "":
		return "Could not start."
	}
	first, _, _ := strings.Cut(why, "\n") // the lines under it say how to fix it, for the Details fold
	return "Could not start: " + strings.TrimSuffix(first, ".") + "."
}
