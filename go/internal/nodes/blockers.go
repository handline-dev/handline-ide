package nodes

import "slices"

// Blocker is one thing that stops a machine taking work, beyond its switch and its link: Kind is login, project, cli, version or push,
// which the app pairs with its fix; Text is the words it shows under the machine's row.
type Blocker struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// The kinds of Blocker.
const (
	BlockLogin   = "login"
	BlockProject = "project"
	BlockCLI     = "cli"
	BlockVersion = "version"
	BlockPush    = "push"
)

// Blockers is what stops node taking work, from its newest heartbeat: no Claude login, an agent CLI of clis missing, another Handline
// version than the master's, a repo its last push to failed. Failed is the names of the workspaces whose repo could not be cloned
// there. None for this machine, or for a runner not heard from yet.
func (r *Registry) Blockers(node string, clis, failed []string) []Blocker {
	out := []Blocker{}
	b, _, heard := r.Heard(node)
	if node == r.Self || !heard {
		return out
	}
	if len(b.Accounts) == 0 {
		out = append(out, Blocker{BlockLogin, "No Claude login"})
	}
	for _, ws := range failed {
		out = append(out, Blocker{BlockProject, ws + " not cloned"})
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
