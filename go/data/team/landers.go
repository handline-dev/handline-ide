package team

import (
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// The land_by rule names one agent, or several separated by commas: each lands the repository of its own folder, so a push to a
// repository's default branch is one agent's, whichever repository the workspace works in.

// Landers are the agents a land_by value names, in order; none for an empty value.
func Landers(value string) []string {
	var out []string
	for _, w := range strings.Split(value, ",") {
		if w = strings.TrimSpace(w); w != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// Lands is whether agent is one of the landers a land_by value names.
func Lands(value, agent string) bool { return agent != "" && slices.Contains(Landers(value), agent) }

// SameRepo is whether folders a and b are in one git repository (a checkout or any worktree of it); false when either is not in one.
func SameRepo(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ca, cb := gitrun.CommonDir(a), gitrun.CommonDir(b)
	return ca != "" && ca == cb
}

// LanderFolders is the folder each lander of a land_by value works in: its own, else its workspace's. A lander with none is left out.
func (r *Roster) LanderFolders(value string) map[string]string {
	out := map[string]string{}
	for _, who := range Landers(value) {
		if f := r.RepoOf(who); f != "" {
			out[who] = f
		}
	}
	return out
}

// LanderFor is the lander of a land_by value that lands the repository repo (a folder of it, or a worktree) is in: the agent whose own
// folder is in that repository. "" when none is, and for a value of one lander, which lands every repository there is: the finish keeps
// the agent it was handed to.
func (r *Roster) LanderFor(value, repo string) string {
	landers := Landers(value)
	if len(landers) < 2 {
		return ""
	}
	folders := r.LanderFolders(value)
	for _, who := range landers {
		if SameRepo(folders[who], repo) {
			return who
		}
	}
	return ""
}
