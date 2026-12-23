package chatwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// Runner is the terminal host's side of a person's `!` message (termchan.Env): RunBeside readies its window, and SettleRuns ends the runs
// whose windows are done, before the person's next message carries them.
type Runner interface {
	RunBeside(agent string) (open func(q db.Q, command string, block cmdruns.Block) (string, func(), error), err error)
	SettleRuns() error
}

// maxCommand is the longest command a `!` message runs, as shell.open's.
const maxCommand = 4000

// sendCommand is a person's `!` message (the composer's bash mode): kept as a message but never delivered, its command run at once in a
// window beside agent in its worktree, whatever the agent is doing. Its end rides on the person's next message (cmdruns.Carry). A refusal
// keeps nothing.
func (w *writes) sendCommand(c *rpc.Conn, p map[string]any, agent, body string) (any, error) {
	for _, k := range []string{"attachments", "refs", "quote", "parent", "parent_item"} {
		if p[k] != nil {
			return nil, rpc.BadParam("a ! command is sent alone, with no "+k, k)
		}
	}
	if len(attachments.Refs(body)) > 0 {
		return nil, rpc.BadParam("a ! command names no image", "attachments")
	}
	command := strings.TrimSpace(strings.TrimPrefix(body, "!"))
	if command == "" || len(command) > maxCommand {
		return nil, rpc.BadParam(fmt.Sprintf("a ! command is 1 to %d characters after the !", maxCommand), "body")
	}
	if w.runs == nil {
		return nil, rpc.Refused("this daemon cannot run commands (no terminal host)", "unsupported", "")
	}
	open, err := w.runs.RunBeside(agent)
	if err != nil {
		return nil, err
	}
	var undo func()
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		rid, err := db.AddRequest(tx, db.NewRequest{Requester: c.Caller.Actor(), Target: agent, Body: body, Kind: "say", State: "done"})
		if err == nil {
			err = db.MarkLanded(tx, rid)
		}
		if err != nil {
			return nil, err
		}
		var handle string
		if handle, undo, err = open(tx, command, cmdruns.BangBlock(rid)); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "request": rid, "terminal": handle,
			"said": fmt.Sprintf("runs in window %s beside %s", handle, addr.Ref(agent))}, nil
	})
	if err != nil && undo != nil {
		undo()
	}
	return out, err
}
