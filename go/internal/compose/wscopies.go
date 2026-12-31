package compose

import (
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/wscopy"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
)

// workspaceCopies is what gives a workspace its own copy on each machine an open task of it is placed on, built at the first ask: nil
// without runners. Placement asks it which machines hold a workspace, and the worktree pool for the folders of a copy.
func (p *Parts) workspaceCopies(cfg Config) *wscopy.Copier {
	p.copiers.Do(func() {
		reg := cfg.Nodes
		if reg == nil {
			return
		}
		p.copier = &wscopy.Copier{DB: p.db, Self: reg.Self, Machine: reg.Project, Name: reg.NodeName, Link: reg.LinkOf, Now: cfg.Now, Log: cfg.Log,
			Local: wscopy.Local{Projects: config.ProjectsFolder.Of(cfg.Home), MachineName: reg.NodeName("")}}
		p.copier.Copied = func(workspace int64, node string) {
			agents, err := team.CopyAgents(p.db, workspace, node)
			if err != nil {
				cfg.Log("workspace copy agents: %v", err)
				return
			}
			p.ActNow(append(agents, p.copier.Askers(workspace, node)...)...)
		}
		if pl, ok := placerOf(cfg); ok {
			pl.Copies = p.copier
		}
	})
	return p.copier
}

// copyRepo is the worktree pool's Repo: the folder of agent's workspace as its machine has it, or the wait for its copy there.
func (p *Parts) copyRepo(cfg Config) func(agent, repo string) (string, string) {
	return func(agent, repo string) (string, string) {
		if p.workspaceCopies(cfg) == nil {
			return repo, ""
		}
		key, err := paths.AgentKeyIn(p.db, agent)
		if err != nil || key == "" {
			return repo, ""
		}
		pl, ok := placerOf(cfg)
		if !ok {
			return repo, ""
		}
		folder, wait, err := team.CopyRepoOf(p.db, key, pl.Machine(key), cfg.Nodes.Self, repo)
		switch {
		case err != nil:
			cfg.Log("compose: the folder of %s's copy could not be read: %v", agent, err)
			return repo, ""
		case wait:
			return repo, hold.Reason{Kind: hold.DeviceUnfit, Cause: "its workspace is being copied to the machine it runs on"}.Text()
		}
		return folder, ""
	}
}
