package landok

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// Register adds land.check: whether what agent would push, its commit tip over the default branch, lands only screen work an OK holds
// for. The commits are read in the folder the roster keeps for agent, never one the caller names.
func Register(s *rpc.Server, d *sql.DB, home string) {
	s.Register("land.check", rpc.Method{Read: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		agent, _ := p["agent"].(string)
		tip, _ := p["tip"].(string)
		if agent == "" {
			return nil, rpc.BadRequestError("agent is a name", "agent", rpc.InvalidParams)
		}
		if tip == "" || strings.HasPrefix(tip, "-") {
			return nil, rpc.BadRequestError("tip is a commit", "tip", rpc.InvalidParams)
		}
		if err := c.RequireSelf(agent); err != nil {
			return nil, err
		}
		why, err := Check(d, home, agent, tip)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": why == "", "why": why}, nil
	}})
}

// Next is the refusal's last line: an OK is only ever given on a Ready, so the task goes back to the agent that made it.
const Next = "an OK is pressed on a Ready: hand the task back to the agent who made it, to hand off again"

// Check is why agent may not push tip to the default branch, "" when it may: each stretch of tip over the default branch's Ref that lands
// screen work with no OK, one per line. What cannot be read is a refusal too.
func Check(d *sql.DB, home, agent, tip string) (string, error) {
	cfg, err := team.NewRoster(home).Read(agent)
	repo, _ := cfg["repo"].(string)
	if err != nil || repo == "" {
		return fmt.Sprintf("%s has no repo in the roster, so what it pushes cannot be matched to an OK", agent), nil
	}
	b := gitrun.BaseOf(repo)
	if b.Ref() == "" {
		return fmt.Sprintf("%s has no %s branch to measure the push against", repo, b.Branch), nil
	}
	mb := gitrun.Run(repo, "merge-base", tip, b.FullRef())
	if mb.RC != 0 {
		return fmt.Sprintf("commit %s is not in %s's repo: %s", tip, agent, strings.TrimSpace(mb.Stderr)), nil
	}
	found, err := Find(d, repo, strings.TrimSpace(mb.Stdout), tip)
	if err != nil {
		return "its commits could not be read: " + err.Error(), nil
	}
	if len(found) == 0 {
		return "", nil
	}
	lines := make([]string, len(found))
	for i, u := range found {
		lines[i] = u.Line()
	}
	return strings.Join(append(lines, Next), "\n"), nil
}
