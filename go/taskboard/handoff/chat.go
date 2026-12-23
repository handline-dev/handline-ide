package handoff

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/textsafe"
)

// ChatTakeover is a person's own Claude Code or Codex chat an agent takes over, as its handoff record names it.
type ChatTakeover struct {
	Tool, ID, Title, Folder string
	// Machine is the node that holds the chat; "" for the daemon's own.
	Machine string
	// Pages is how many pages `hl chats read` has for it, 0 when not known.
	Pages int
	// Note is what was written from the chat in the shape of NoteItems; "" when none could be made, and Why says why.
	Note, Why string
}

// chatNoteHeading heads the note written from the chat; its lines follow, indented by two spaces.
const chatNoteHeading = "written from the chat by Handline:"

// ChatReadCommand is the command that reads the chat again, for what a note leaves out.
func ChatReadCommand(c ChatTakeover) string {
	cmd := "hl chats read " + textsafe.Oneline(c.ID)
	if c.Machine != "" {
		cmd += " --machine " + textsafe.Oneline(c.Machine)
	}
	return cmd
}

// ChatRecord is the record an agent starts from when it takes over a chat: the note, or when none could be made the chat's name and
// the commands to read it, always ending with where the chat is. The chat names the person's own folder, so the record names the
// agent's worktree as the place to work.
func (e *Env) ChatRecord(agent string, c ChatTakeover) (string, error) {
	row, err := db.GetAgentState(e.DB, agent)
	if err != nil {
		return "", err
	}
	worktree := ""
	if row != nil {
		worktree = recordedPath(row.Worktree.String)
	}
	where, gap := worktreeLines(worktree)
	lines := []string{"# handoff · " + agent, capturedPrefix + e.now().Format(capturedLayout),
		fmt.Sprintf("taking over the person's %s chat %s: %q", textsafe.Oneline(c.Tool), textsafe.Oneline(c.ID), textsafe.Cut(textsafe.Oneline(c.Title), 80)),
		"The chat ran in " + textsafe.Oneline(c.Folder) + ", the person's own folder. Work only in your own worktree:"}
	lines = append(lines, where...)
	if gap != "" {
		lines = append(lines, fmt.Sprintf("(could not read %s)", gap))
	}
	if c.Note != "" {
		lines = append(lines, chatNoteHeading)
		for _, l := range textsafe.SplitLines(c.Note) {
			lines = append(lines, "  "+l)
		}
	} else {
		lines = append(lines, "No note could be made from the chat: "+textsafe.Oneline(c.Why)+". Read what you need of it first.")
	}
	where = []string{"the chat: " + textsafe.Oneline(c.Tool) + " " + textsafe.Oneline(c.ID) + " in " + textsafe.Oneline(c.Folder)}
	if c.Pages > 0 {
		where[0] += fmt.Sprintf(", %d page", c.Pages)
		if c.Pages != 1 {
			where[0] += "s"
		}
	}
	where = append(where, "Read what this leaves out with `"+ChatReadCommand(c)+" --page N` (the last page is the newest), or find a detail with `hl chats search <words>`.")
	return strings.Join(append(lines, where...), "\n"), nil
}
