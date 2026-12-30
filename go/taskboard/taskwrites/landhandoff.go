package taskwrites

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

// landHandoffMethod is land.handoff: the command hl runs before agent hands task to `to`, the workspace's handoff_check when `to` is the
// task's land_by agent; "" for none. An agent that lands runs none, as it checks itself what it passes on; nor does a screen checker passing
// another's finish on, whose folder does not hold the work.
func landHandoffMethod(c *rpc.Conn, p map[string]any) (any, error) {
	tid, err := taskID(p)
	if err != nil {
		return nil, err
	}
	to, err := text(p, "to")
	if err != nil {
		return nil, err
	}
	agent, err := text(p, "agent")
	if err != nil {
		return nil, err
	}
	if err := c.RequireSelf(agent); err != nil {
		return nil, err
	}
	d := c.Server().DB
	landBy, err := landByOf(d, tid)
	if err != nil {
		return nil, err
	}
	check, err := readCheckStep(d, tid, agent, to)
	if err != nil {
		return nil, err
	}
	command := ""
	if goesToLandBy(d, tid, to) && !team.Lands(landBy, agent) && check.open == nil {
		if command, err = ruleOf(d, tid, team.RuleHandoffCheck); err != nil {
			return nil, err
		}
	}
	return map[string]any{"command": command}, nil
}
