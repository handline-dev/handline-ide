package lifecycle

import (
	"fmt"
	"strings"

	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/chatcarry"
	"github.com/handline/handline/go/kit/paths"
)

const claudeVendor = "claude"

// A new workspace's lead that carries chats on from the person's own Claude Code starts with them as its handoff: the paths of their
// copies, named as a previous session is named, and what its first turn does with them. This is the product wording of that turn.
const (
	carryHeading = "The person made this workspace to carry on from their own Claude Code chats. Their files are copies under your account's\n" +
		"config; the originals are untouched. Each is a JSONL transcript with every tool result in it."
	carryGrep = "Grep them for what you need - do not read one whole."
	// carryTeamTurn is the first turn of a lead whose person asked for a team: %[1]s is the lead's workspace.
	carryTeamTurn = "Your first turn: work out from the chats what this work needs, then propose each member it needs, one\n" +
		"`hl propose add %[1]s/<name> --why \"<why>\"` apiece, every one with the same --why (a plain sentence on what the team is for),\n" +
		"so the person gets them as one new team. Then say in one line, `hl say human \"<line>\"`, what you picked up. Start no work."
	// carryAloneTurn is the first turn of a lead whose person asked for no team.
	carryAloneTurn = "Your first turn: say in one line, `hl say human \"<line>\"`, what you picked up from the chats, and ask whether to carry on.\n" +
		"Propose no member and start no work until they answer."
)

// carryChats gives the lead agent its carry at a fresh launch on acct: each chat's file is copied from the person's own Claude Code config
// into acct's, at the same place under it, and the lead's handoff names them. A carry whose first turn has ended is no more; so is a launch
// that resumes (its own conversation holds what it read), runs on another machine or is not a Claude Code one. The originals are never
// changed; a chat that cannot be copied is told to the person at the terminal and left out.
func (l *Launcher) carryChats(site *Site, drv cli.Agent, agent, acct string, resuming bool) error {
	if resuming || site.Node != "" || drv.Name() != claudeVendor {
		return nil
	}
	key := paths.AgentKey(l.Home, agent)
	carry, found, err := db.CarryOf(l.Q, key)
	if err != nil || !found {
		return err
	}
	to, err := team.AccountConfigDir(l.Home, acct)
	if err != nil {
		return err
	}
	from := paths.UserHome()
	lines := []string{carryHeading}
	for _, id := range carry.Chats {
		src := chatcarry.Find(from, id)
		if src == "" {
			site.warn("warning: the chat %s was carried on from is gone, so it is left out", id)
			continue
		}
		dest, err := placeSession(chatcarry.Config(from), src, to, id)
		if dest == "" {
			site.warn("warning: the chat %s could not be copied to %s, so it is left out: %v", id, acct, err)
			continue
		}
		if err != nil {
			site.warn("warning: the files of the chat %s could not all be copied to %s: %v", id, acct, err)
		}
		lines = append(lines, fmt.Sprintf("previous session: %s, recorded at %s", id, dest))
	}
	if len(lines) == 1 {
		return nil
	}
	turn := carryAloneTurn
	if carry.Team {
		ws, _, err := paths.AgentNamed(l.Q, key)
		if err != nil {
			return err
		}
		turn = fmt.Sprintf(carryTeamTurn, ws)
	}
	return db.SetHandoff(l.Q, agent, strings.Join(append(lines, carryGrep, "", turn), "\n"))
}
