package nodes

import (
	"slices"

	"github.com/handline/handline/go/internal/runner"
)

// Blocker is one thing that stops a machine taking work, beyond its switch and its link: Kind is login, cli, version or push,
// which the app pairs with its fix; Text is the words it shows under the machine's row.
type Blocker struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// The kinds of Blocker.
const (
	BlockLogin   = "login"
	BlockCLI     = "cli"
	BlockVersion = "version"
	BlockPush    = "push"
)

// claudeLogin is whether b names a Claude login.
func claudeLogin(b runner.Beat) bool {
	return slices.ContainsFunc(b.Accounts, func(a runner.BeatAccount) bool { return a.Vendor == "" })
}

// Blockers is what stops node taking work, from its newest heartbeat: no Claude login, an agent CLI of clis missing, another Handline
// version than the master's, a repo its last push to failed. None for this machine, or for a runner not heard from yet.
func (r *Registry) Blockers(node string, clis []string) []Blocker {
	out := []Blocker{}
	b, _, heard := r.Heard(node)
	if node == r.Self || !heard {
		return out
	}
	if !claudeLogin(b) {
		out = append(out, Blocker{BlockLogin, "No Claude login"})
	}
	for _, cli := range clis {
		if !slices.Contains(b.Has.CLIs, cli) {
			out = append(out, Blocker{BlockCLI, cli + " not installed"})
		}
	}
	if r.Version != "" && b.Version != "" && b.Version != r.Version {
		out = append(out, Blocker{BlockVersion, "Other version"})
	}
	for _, f := range b.PushFailed {
		out = append(out, Blocker{BlockPush, "Can't push to " + f.Repo + ": " + f.Reason})
	}
	return out
}
