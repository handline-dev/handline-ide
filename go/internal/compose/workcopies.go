package compose

import (
	"path/filepath"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/workcopy"
)

// workCopies is the sweep of the copy of tasks' commits on this machine: it pulls the commits of claims running on other machines
// (workcopy.Puller, nothing without runners) and removes the refs of closed tasks.
func (p *Parts) workCopies(cfg Config) func(db.Q, int64) error {
	puller := p.workPull(cfg)
	return func(db.Q, int64) error {
		now := time.Now()
		if cfg.Now != nil {
			now = cfg.Now()
		}
		if err := workcopy.RemoveClosed(p.db, now, cfg.Log); err != nil {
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
		p.workPuller = &workcopy.Puller{DB: p.db, Self: reg.Self, Dir: filepath.Join(cfg.Home, "work-copy"), Call: reg.Call, Link: reg.LinkOf, Now: cfg.Now, Log: cfg.Log,
			Rescues: func() (out []workcopy.Rescue) {
				for _, r := range reg.Rescues() {
					out = append(out, workcopy.Rescue(r))
				}
				return out
			},
			Reach: func(node string) string {
				switch b, _, _ := reg.Heard(node); {
				case reg.LinkOf(node) == nil:
					return "it is offline"
				case !reg.Direct(node):
					return "it is reached over the relay"
				case b.Metered:
					return "it is on phone data"
				}
				return ""
			}}
	})
	return p.workPuller
}
