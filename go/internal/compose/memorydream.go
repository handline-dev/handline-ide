package compose

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/sessiontoken"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/taskboard/memorydream"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

func (p *Parts) memoryDream(cfg Config, folds *rulesfold.Daily) *memorydream.Daily {
	return &memorydream.Daily{
		DB: p.db, Home: p.home, Now: nowOf(cfg.Now), Log: cfg.Log, Model: folds.Model,
		Context: p.memoryContext,
		Idle: func(agent string) (func(), error) {
			return p.idleMemory(agent, cfg.Nodes)
		},
	}
}

func (p *Parts) holdMemory(agent string) (func(), error) {
	learner, err := paths.LearnsAs(p.db, agent)
	if err != nil {
		return nil, err
	}
	return p.memoryLocks.Lock(learner), nil
}

func (p *Parts) idleMemory(agent string, registry *nodes.Registry) (func(), error) {
	release, err := p.holdMemory(agent)
	if err != nil {
		return nil, err
	}
	if idle, err := p.memoryUnused(agent, registry); err != nil || !idle {
		release()
		return nil, err
	}
	return release, nil
}

func (p *Parts) memoryUnused(agent string, registry *nodes.Registry) (bool, error) {
	keys, err := team.AgentAndSeats(p.db, agent)
	if err != nil {
		return false, err
	}
	tokens := sessiontoken.New(p.home)
	if err := tokens.SessionsReadable(); err != nil {
		return false, err
	}
	for _, key := range keys {
		learner, err := paths.LearnsAs(p.db, key)
		if err != nil {
			return false, err
		}
		if learner != agent {
			continue
		}
		row, err := db.GetAgentState(p.db, key)
		if err != nil {
			return false, err
		}
		if tokens.Live(key) || row != nil && row.Terminal.String != "" && !row.ClosedAt.Valid {
			return false, nil
		}
		if registry != nil {
			if registry.SessionOpening(key) {
				return false, nil
			}
			node, err := registry.SessionNode(key)
			if err != nil || node != "" {
				return false, err
			}
		}
	}
	return len(keys) != 0, nil
}

func (p *Parts) memoryContext(agent string) (role, canon string, err error) {
	knows, err := paths.KnowsAs(p.db, agent)
	if err != nil {
		return "", "", err
	}
	role, err = db.InstructionText(p.db, knows, db.PartRole)
	if err != nil {
		return "", "", err
	}
	workspace, err := db.InstructionOwner(p.db, agent, db.PartRules)
	if err != nil {
		return "", "", err
	}
	rules, err := team.RulesText(p.db, workspace)
	if err != nil {
		return "", "", err
	}
	kept, _, err := team.AgentRules(p.db, agent)
	if err != nil {
		return "", "", err
	}
	project, err := p.memoryProjectRules(agent)
	return role, strings.Join([]string{rules, team.RulesBlock(kept), project}, "\n\n"), err
}

func (p *Parts) memoryProjectRules(agent string) (string, error) {
	folder, err := team.AgentWorkspaceFolder(p.db, agent)
	if err != nil {
		return "", err
	}
	row, err := db.GetAgentState(p.db, agent)
	if err != nil {
		return "", err
	}
	if row != nil {
		if worktree := worktreepaths.RecordedPath(row.Worktree.String); worktree != "" {
			rules, err := readProjectRules(worktree)
			if !errors.Is(err, fs.ErrNotExist) {
				return rules, err
			}
		}
	}
	if !filepath.IsAbs(folder) {
		return "", nil
	}
	rules, err := readProjectRules(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return rules, err
}

func readProjectRules(folder string) (string, error) {
	root, err := fileon.Open(folder)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat("AGENTS.md")
	if err != nil {
		return "", err
	}
	if !info.Mode.IsRegular() {
		return "", errors.New("AGENTS.md is not a regular file")
	}
	const maxRules = 48 << 10
	text, _, err := root.Read("AGENTS.md", maxRules+1)
	if len(text) > maxRules {
		return string(text[:maxRules]) + "\n[Remaining project rules exceeded the model input budget.]\n", err
	}
	return string(text), err
}
