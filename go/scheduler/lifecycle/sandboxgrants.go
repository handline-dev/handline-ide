package lifecycle

import (
	"maps"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/scheduler/access"
)

// resumedSession is withSandboxGrants' answer for a launch that resumes the conversation the session had.
const resumedSession = true

// withSandboxGrants is cfg with the sandbox allowances a person answered for the agent beyond its own list: its workspace's always list,
// and the entries allowed once for the session about to start (a fresh session takes one no session has followed yet; a resumed one is
// the session that took it). cfg itself is left as it is.
func (l *Launcher) withSandboxGrants(agent string, cfg team.Config, resuming bool) (team.Config, error) {
	ws, err := access.WorkspaceOf(l.Q, agent)
	if err != nil {
		return nil, err
	}
	var granted []access.SandboxEntry
	if ws != "" {
		if granted, err = access.SandboxAlways(l.Home, ws); err != nil {
			return nil, err
		}
	}
	once, err := access.SandboxOnceForLaunch(l.Q, agent, resuming)
	if err != nil {
		return nil, err
	}
	granted = append(granted, once...)
	if len(granted) == 0 {
		return cfg, nil
	}
	text, _ := cfg["sandbox_allow"].(string)
	for _, g := range granted {
		text, _ = team.WithSandboxEntry(text, g.Kind, g.Value, time.Unix(g.At, 0))
	}
	out := maps.Clone(cfg)
	out["sandbox_allow"] = text
	return out, nil
}
