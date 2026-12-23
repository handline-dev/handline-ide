package session

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// Land is the two kept rules about landing work: who alone may push to a repo's default branch, and the command a push there must pass.
// Empty is no rule.
//
// By is one agent or several, comma-separated: each lands the repository of its own folder (Folders, by agent), so a push is allowed only to
// the lander of the repository it is run in. A repository none of them holds is open to every one of them.
type Land struct {
	By, Check string
	Folders   map[string]string
}

// landersFor are the agents that may push to the default branch of the repository dir is in: the one whose folder is in it, else every
// lander By names.
func (l Land) landersFor(git Git, dir string) []string {
	var all []string
	for _, w := range strings.Split(l.By, ",") {
		if w = strings.TrimSpace(w); w != "" {
			all = append(all, w)
		}
	}
	if len(all) < 2 {
		return all
	}
	common := func(d string) string {
		return strings.TrimSpace(git(d, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	}
	here := common(dir)
	for _, w := range all {
		if f := l.Folders[w]; f != "" && here != "" && common(f) == here {
			return []string{w}
		}
	}
	return all
}

// Git is what LandGuard asks of the repo a push is run in: the output of `git args...` in dir, "" when it fails.
type Git func(dir string, args ...string) string

// Check runs the land_check command in dir, telling it the commit the push sends (PushTipEnv); the tail of its output and false when it
// fails.
type Check func(dir, command, tip string) (string, bool)

// PushTipEnv names, in land_check's environment, the commit the push sends to the default branch; PushTipUnknown when it cannot be told
// (a ref written as a shell variable), which hl land check refuses.
const (
	PushTipEnv     = "HANDLINE_PUSH_TIP"
	PushTipUnknown = "unknown"
)

var (
	segmentRE = regexp.MustCompile(`&&|\|\||[;|\n&]`)
	cdRE      = regexp.MustCompile(`^cd[` + space + `]+(\S+)$`)
)

// push is one `git push` of a command: where it runs and its arguments after "push".
type push struct {
	dir  string
	args []string
}

// pushesOf is the git pushes a Bash command line holds, a `cd DIR &&` before one or a `git -C DIR` moving where it runs.
func pushesOf(command, cwd string) []push {
	var out []push
	dir := cwd
	for _, seg := range segmentRE.Split(command, -1) {
		f := strings.Fields(seg)
		if m := cdRE.FindStringSubmatch(strings.TrimSpace(seg)); m != nil {
			dir = joinDir(dir, m[1])
			continue
		}
		for len(f) > 0 && (f[0] == "env" || f[0] == "command" || f[0] == "sudo" || strings.Contains(f[0], "=")) {
			f = f[1:] // FOO=1 git push, env git push
		}
		if len(f) == 0 || f[0] != "git" {
			continue
		}
		at, here := 1, dir
		for at < len(f) && strings.HasPrefix(f[at], "-") {
			if f[at] == "-C" && at+1 < len(f) {
				here = joinDir(here, f[at+1])
				at++
			} else if f[at] == "-c" {
				at++
			}
			at++
		}
		if at < len(f) && f[at] == "push" {
			out = append(out, push{here, f[at+1:]})
		}
	}
	return out
}

func joinDir(dir, to string) string {
	to = strings.Trim(to, `"'`)
	if strings.HasPrefix(to, "/") || dir == "" {
		return to
	}
	return strings.TrimRight(dir, "/") + "/" + to
}

// PushesToGit is whether a Bash command holds a git push at all: the cheap question asked before the daemon is.
func PushesToGit(tool string, toolInput any) bool {
	in, _ := toolInput.(map[string]any)
	command, _ := in["command"].(string)
	return tool == "Bash" && len(pushesOf(command, "")) > 0
}

// gitrunOf is git as gitrun asks it: "" from git is a failure.
type gitrunOf struct{ git Git }

func (g gitrunOf) Git(dir string, _ time.Duration, args ...string) gitrun.Result {
	if out := g.git(dir, args...); out != "" {
		return gitrun.Result{Stdout: out}
	}
	return gitrun.Result{RC: 1}
}

// onDefault is the default branch (gitrun.DefaultBranchOn, as a launch reads it) if the push updates it, "" if not, and the commit it
// sends there ("" when it cannot be told).
func (p push) onDefault(git Git) (branch, tip string) {
	def := gitrun.DefaultBranchOn(gitrunOf{git}, p.dir)
	var refs []string
	for _, a := range p.args {
		switch {
		case a == "-d" || a == "--delete" || a == "-n" || a == "--dry-run":
			return "", "" // taking a branch off, or trying a push, is not landing on it
		case a == "--all" || a == "--mirror":
			return def, p.commit(git, def)
		case !strings.HasPrefix(a, "-"):
			refs = append(refs, strings.Trim(a, `"'`))
		}
	}
	if len(refs) > 0 {
		refs = refs[1:] // the remote
	}
	current := ""
	if len(refs) == 0 { // `git push`, `git push origin`: the branch checked out
		refs = []string{"HEAD"}
	}
	for _, r := range refs {
		dst := strings.TrimPrefix(r, "+")
		src := dst
		if i := strings.LastIndex(dst, ":"); i >= 0 {
			if i == 0 {
				continue // :main deletes it
			}
			src, dst = dst[:i], dst[i+1:]
		}
		if dst == "HEAD" || dst == "" {
			if current == "" {
				current = strings.TrimSpace(git(p.dir, "rev-parse", "--abbrev-ref", "HEAD"))
			}
			dst = current
		}
		if strings.TrimPrefix(dst, "refs/heads/") == def {
			return def, p.commit(git, src)
		}
	}
	return "", ""
}

// commit is the commit rev names where the push runs, "" when it names none.
func (p push) commit(git Git, rev string) string {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return ""
	}
	return strings.TrimSpace(git(p.dir, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}"))
}

// LandGuard is the reason to refuse a Bash call that pushes to a repo's default branch under the workspace's land rules, "" to let it
// through. agent is who runs it; cwd is where.
func LandGuard(tool string, toolInput any, agent, cwd string, rules Land, git Git, check Check) string {
	in, _ := toolInput.(map[string]any)
	command, _ := in["command"].(string)
	if tool != "Bash" || (rules.By == "" && rules.Check == "") {
		return ""
	}
	checked := map[string]bool{} // a command with two pushes of one commit in one folder runs the check once
	for _, p := range pushesOf(command, cwd) {
		branch, tip := p.onDefault(git)
		if tip == "" {
			tip = PushTipUnknown
		}
		if branch == "" {
			continue
		}
		if landers := rules.landersFor(git, p.dir); rules.By != "" && !slices.Contains(landers, agent) {
			return fmt.Sprintf("Refused: land_by says only %s pushes to %s in this repository. Hand the branch to it with hl task handoff.", strings.Join(landers, " or "), branch)
		}
		if rules.Check != "" && !checked[p.dir+" "+tip] {
			checked[p.dir+" "+tip] = true
			if tail, ok := check(p.dir, rules.Check, tip); !ok {
				return fmt.Sprintf("Refused: land_check `%s` failed, so nothing was pushed to %s. The end of its output:\n%s", rules.Check, branch, tail)
			}
		}
	}
	return ""
}
