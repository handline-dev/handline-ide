package compose

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/workcopy"
)

func (p *Parts) BringFinish(cfg Config, ctx context.Context, agent, node, repo string, task, claim int64, sha string) (string, error) {
	puller := p.workPull(cfg)
	if puller == nil {
		return "", fmt.Errorf("the runner cannot be reached")
	}
	return puller.BringFinish(ctx, agent, node, repo, task, claim, sha)
}

// workCopies is the sweep of the copy of tasks' commits on this machine: it pulls the commits of claims running on other machines
// (workcopy.Puller, nothing without runners) and removes the refs of closed tasks.
func (p *Parts) workCopies(cfg Config) func(db.Q, int64) error {
	puller := p.workPull(cfg)
	return func(db.Q, int64) error {
		now := time.Now()
		if cfg.Now != nil {
			now = cfg.Now()
		}
		if err := workcopy.RemoveClosed(p.db, cfg.Home, now, cfg.Log); err != nil {
			return err
		}
		if puller == nil {
			return nil
		}
		return puller.Sweep()
	}
}

func (p *Parts) workPull(cfg Config) *workcopy.Puller {
	p.workPullOnce.Do(func() {
		reg := cfg.Nodes
		if reg == nil {
			return
		}
		p.workPuller = &workcopy.Puller{DB: p.db, Self: reg.Self, Home: cfg.Home, Dir: filepath.Join(cfg.Home, "work-copy"), Call: reg.Call, Link: reg.LinkOf, Now: cfg.Now, Log: cfg.Log,
			Rescues: func() (out []workcopy.Rescue) {
				for _, r := range reg.Rescues() {
					out = append(out, workcopy.Rescue(r))
				}
				return out
			},
			Reach: reg.PullReach}
	})
	return p.workPuller
}
