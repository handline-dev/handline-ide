package landok

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// Register adds land.check: whether what agent would push, its commit tip over the default branch, lands only screen work an OK holds
// for, and holds no task's commits that redo each other where fold_required is kept (Check). The commits are read in the folder the roster keeps for agent, never one the caller names.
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
		ok, why, err := Check(d, home, agent, tip)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": ok, "why": why}, nil
	}})
}

// Next is the refusal's last line, unless each stretch is part of an OK'd change: the step that gets the change an OK, from its author's handoff, never an ask to the founder.
// base is where landed work is (gitrun.Base.Ref).
func Next(base string) string {
	return "hand the task back to its author to rebase onto " + base + " and hand off again: a rebase that keeps its own lines goes on " +
		"with an automatic OK, anything else is Ready for the owner"
}

// Gated is whether a workspace with rules holds the land gate: its land_check runs Command.
func Gated(rules []team.KeptRule) bool {
	for _, r := range rules {
		if v, _ := r.Value.(string); r.Key == team.RuleLandCheck && strings.Contains(v, Command) {
			return true
		}
	}
	return false
}

// Check is whether agent may push tip to the default branch, and why. A refusal names each stretch of tip over the default branch's Ref
// that lands screen work with no OK, one per line, where the workspace holds the land gate, and each task whose commits redo each other
// (gitrun.Redos), where it keeps fold_required; what cannot be read is a refusal too. A workspace with neither passes unread.
func Check(d *sql.DB, home, agent, tip string) (bool, string, error) {
	rules, ws, err := team.AgentRules(d, agent)
	if err != nil {
		return false, "its workspace's rules could not be read: " + err.Error(), nil
	}
	gated, folds := Gated(rules), Folds(rules)
	if !gated && !folds {
		if ws == "" {
			return true, fmt.Sprintf("%s is in no workspace, so it has no land gate", agent), nil
		}
		return true, fmt.Sprintf("%s has no land gate: its land_check does not run %s, so no push there waits for an OK", ws, Command), nil
	}
	r := team.NewRoster(home)
	cfg, err := r.Read(agent)
	repo, _ := cfg["repo"].(string)
	if err != nil || repo == "" {
		return false, fmt.Sprintf("%s has no repo in the roster, so what it pushes cannot be read", agent), nil
	}
	repo = pushedIn(r.Repos(agent), tip)
	if err := gitrun.Reach(repo); err != nil {
		return false, fmt.Sprintf("%s cannot be read now: %v", repo, err), nil
	}
	b := gitrun.BaseOf(repo)
	if b.Ref() == "" {
		return false, fmt.Sprintf("%s has no %s branch to measure the push against", repo, b.Branch), nil
	}
	mb := gitrun.Run(repo, "merge-base", tip, b.FullRef())
	if mb.RC != 0 {
		return false, fmt.Sprintf("commit %s is not in %s's repo: %s", tip, agent, strings.TrimSpace(mb.Stderr)), nil
	}
	base := strings.TrimSpace(mb.Stdout)
	var lines []string
	if folds {
		redos, err := gitrun.Redos(repo, base, tip, func(commits []gitrun.AuthoredCommit) (map[string][]int64, error) {
			return db.TasksOfCommits(d, commits)
		})
		if err != nil {
			return false, "its commits could not be read: " + err.Error(), nil
		}
		if lines, err = foldLines(d, agent, redos); err != nil {
			return false, "", err
		}
	}
	if !gated {
		if len(lines) == 0 {
			return true, "no task's commits in it redo each other", nil
		}
		return false, strings.Join(lines, "\n"), nil
	}
	found, err := Find(d, repo, base, tip)
	if err != nil {
		return false, "its commits could not be read: " + err.Error(), nil
	}
	whole := false
	for _, u := range found {
		lines = append(lines, u.Line())
		whole = whole || u.Part == nil
	}
	if whole {
		lines = append(lines, Next(b.Ref()))
	}
	return len(lines) == 0, strings.Join(lines, "\n"), nil
}

// pushedIn is the first of repos (the agent's own folder first, then the other folders of its workspace) that holds commit tip; the
// first one when none does, whose refusal then says so.
func pushedIn(repos []string, tip string) string {
	for _, r := range repos {
		if gitrun.Run(r, "cat-file", "-e", tip+"^{commit}").RC == 0 {
			return r
		}
	}
	return repos[0]
}
