package housekeeping

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/gitrun"
)

// originLimit is how long one git run that reaches origin may take.
const originLimit = 60 * time.Second

// run is the git side of w's pass: what it removed of each task branch, the rescue branches' removal being only logged.
func (w repoWork) run(s *TaskBranches, now int64) []removal {
	if !gitrun.IsDir(w.repo) {
		return nil
	}
	wts := worktreeprune.List(w.repo)
	if wts == nil {
		return nil
	}
	out := map[string]bool{}
	for _, wt := range wts {
		out[wt.Branch] = true
	}
	p := pass{repoWork: w, s: s, base: gitrun.BaseOf(w.repo), out: out}
	p.reachable = gitrun.HasOrigin(w.repo) && !gitrun.Elsewhere(w.repo)
	removed := p.pick()
	if p.reachable {
		groups := map[string][]int{}
		for i, x := range p.picked {
			groups[x.c.env.who] = append(groups[x.c.env.who], i)
		}
		for _, idx := range groups {
			p.origin(idx)
		}
	}
	removed = append(removed, p.remove()...)
	if w.rescue {
		p.rescueSweep(now)
	}
	if p.localGone+p.originGone+p.rescueLocal+p.rescueOrigin > 0 {
		s.Log(fmt.Sprintf("task branches: removed in %s %d task branches here and %d on origin, %d rescue branches here and %d on origin",
			w.repo, p.localGone, p.originGone, p.rescueLocal, p.rescueOrigin))
	}
	return removed
}

// pass is one folder's git side of a pass, as it goes.
type pass struct {
	repoWork
	s                         *TaskBranches
	base                      gitrun.Base
	out                       map[string]bool         // the branches checked out in a worktree
	reachable                 bool                    // origin is there and reached from here
	goes                      []gitrun.AuthoredCommit // the recorded commits of removable tasks: closed before the keep, or landed
	picked                    []picked1
	localGone, originGone     int
	rescueLocal, rescueOrigin int
}

// picked1 is a task branch a pass removes, with what it read of it.
type picked1 struct {
	c             candidate
	local         string // the local tip, "" when there is no local branch
	originRead    bool   // origin's branches were read
	originTip     string // origin's tip, "" when origin has no such branch
	originDeleted bool
}

// pick chooses the branches the pass removes; the default branch's rows are marked gone, as it is never a task's to remove.
func (p *pass) pick() []removal {
	var removed []removal
	tasks := p.landedTasks()
	for _, c := range p.branches {
		b := c.b
		switch {
		case b.Branch == p.base.Branch:
			removed = append(removed, removal{b: b, gone: true})
			continue
		case p.out[b.Branch]:
			p.s.holdOnce(p.repo, b.Branch, "it is checked out in a worktree")
			continue
		case !c.due && !tasks[b.Task]:
			continue
		}
		x := picked1{c: c, local: localTip(p.repo, b.Branch)}
		if x.local != "" && !p.removable(x.local) {
			p.s.holdOnce(p.repo, b.Branch, "it holds a commit of an open task, one not landed yet or one no task recorded")
			continue
		}
		p.picked = append(p.picked, x)
	}
	return removed
}

// landedTasks are the tasks done within the keep whose every recorded commit is on the default branch (gitrun.Find), their commits with
// those of tasks closed before the keep in p.goes; none when the folder has no default branch.
func (p *pass) landedTasks() map[int64]bool {
	p.goes = append([]gitrun.AuthoredCommit{}, p.closed.Old...)
	tasks := map[int64]bool{}
	var all []gitrun.AuthoredCommit
	var taskOf []int64
	for tid, cs := range p.closed.Recent {
		for _, c := range cs {
			all, taskOf = append(all, c), append(taskOf, tid)
		}
	}
	if p.base.FullRef() == "" || len(all) == 0 {
		return tasks
	}
	found, err := gitrun.Find(p.repo, all, p.base.FullRef())
	if err != nil {
		p.s.Log(fmt.Sprintf("task branches: what landed in %s not read: %v", p.repo, err))
		return tasks
	}
	on := make([]bool, len(all))
	for _, c := range found {
		for _, r := range c.Of {
			on[r] = true
		}
	}
	missing := map[int64]bool{}
	for r, tid := range taskOf {
		missing[tid] = missing[tid] || !on[r]
	}
	for tid, cs := range p.closed.Recent {
		if !missing[tid] {
			tasks[tid] = true
			p.goes = append(p.goes, cs...)
		}
	}
	return tasks
}

// removable is whether every commit of tip off the default branch is a removable task's (gitrun.Matched): one closed before the keep,
// or one done and landed. A folder with no default branch has nothing to measure against, so nothing is.
func (p *pass) removable(tip string) bool {
	if p.base.Ref() == "" {
		return false
	}
	cs, err := gitrun.Unlanded(p.repo, tip)
	if err != nil {
		return false
	}
	for _, of := range gitrun.Matched(p.goes, cs) {
		if len(of) == 0 {
			return false
		}
	}
	return true
}

// origin removes, as one person, the origin copies of the picked branches at idx: each only as it was read just now, and only when it
// holds nothing but removable tasks' commits.
func (p *pass) origin(idx []int) {
	as := p.picked[idx[0]].c.env
	if !as.ok {
		return
	}
	tips, err := remoteHeads(p.repo, as.env, "refs/heads/")
	if err != nil {
		p.s.Log(fmt.Sprintf("task branches: origin of %s not read as %s: %v", p.repo, as.who, err))
		return
	}
	lease := map[string]string{}
	for _, i := range idx {
		x := &p.picked[i]
		x.originRead, x.originTip = true, tips[x.c.b.Branch]
		if x.originTip == "" {
			continue
		}
		if x.originTip != x.local && !hasCommit(p.repo, x.originTip) {
			if _, err := gitEnv(p.repo, as.env, gitrun.WithoutAutoMaintenance("fetch", "-q", "--no-tags", "origin", "refs/heads/"+x.c.b.Branch)...); err != nil {
				p.s.Log(fmt.Sprintf("task branches: %s of %s not fetched: %v", x.c.b.Branch, p.repo, err))
				continue
			}
		}
		if !p.removable(x.originTip) {
			p.s.holdOnce(p.repo, "origin "+x.c.b.Branch, "it holds a commit of an open task, one not landed yet or one no task recorded")
			continue
		}
		lease[x.c.b.Branch] = x.originTip
	}
	went := p.deleteOnOrigin(as.env, lease)
	for _, i := range idx {
		p.picked[i].originDeleted = went[p.picked[i].c.b.Branch]
	}
}

// remove deletes the picked branches here, and says what each pass removed of them.
func (p *pass) remove() []removal {
	var removed []removal
	hasOrigin := gitrun.HasOrigin(p.repo)
	took := map[string]removal{} // a branch two tasks recorded is removed once, for both
	for _, x := range p.picked {
		if was, ok := took[x.c.b.Branch]; ok {
			was.b = x.c.b
			removed = append(removed, was)
			continue
		}
		r := removal{b: x.c.b}
		localGone := x.local == ""
		if !localGone {
			if g := gitrun.Run(p.repo, "branch", "-D", "--", x.c.b.Branch); g.RC == 0 {
				localGone, r.tip = true, x.local
				p.localGone++
			} else {
				p.s.Log(fmt.Sprintf("task branches: %s in %s not removed: %s", x.c.b.Branch, p.repo, strings.TrimSpace(g.Stderr)))
			}
		}
		if x.originDeleted {
			p.originGone++
			if r.tip == "" {
				r.tip = x.originTip
			}
		}
		originGone := !hasOrigin || p.reachable && x.originRead && (x.originTip == "" || x.originDeleted)
		r.gone = localGone && originGone
		took[x.c.b.Branch] = r
		if r.tip != "" || r.gone {
			removed = append(removed, r)
		}
	}
	return removed
}

// localTip is the commit branch names in repo, "" when there is no such branch.
func localTip(repo, branch string) string {
	return strings.TrimSpace(gitrun.Run(repo, "rev-parse", "--verify", "-q", "refs/heads/"+branch+"^{commit}").Stdout)
}

func hasCommit(repo, sha string) bool {
	return gitrun.Run(repo, "cat-file", "-e", sha+"^{commit}").RC == 0
}

// remoteHeads are origin's branches under prefix, by name without refs/heads/, each with its tip, as git ls-remote reads them now.
func remoteHeads(repo string, env []string, prefix string) (map[string]string, error) {
	out, err := gitEnv(repo, env, "ls-remote", "--heads", "origin")
	if err != nil {
		return nil, err
	}
	tips := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		sha, ref, ok := strings.Cut(strings.TrimSpace(l), "\t")
		if ok && strings.HasPrefix(ref, prefix) {
			tips[strings.TrimPrefix(ref, "refs/heads/")] = sha
		}
	}
	return tips, nil
}

// deleteOnOrigin deletes each branch of lease on origin while its tip is still the one given, in one push: the branches it deleted.
// A push that deleted none is logged.
func (p *pass) deleteOnOrigin(env []string, lease map[string]string) map[string]bool {
	went, err := deleteOnOrigin(p.repo, env, lease)
	if err != nil && len(went) == 0 {
		p.s.Log(fmt.Sprintf("task branches: nothing deleted on origin of %s: %v", p.repo, err))
	}
	return went
}

// deleteOnOrigin is pass.deleteOnOrigin, with the push's error: a ref refused fails the push, while the others still went.
func deleteOnOrigin(repo string, env []string, lease map[string]string) (map[string]bool, error) {
	went := map[string]bool{}
	if len(lease) == 0 {
		return went, nil
	}
	args := []string{"push", "--porcelain", "--no-verify"}
	var refs []string
	for b, tip := range lease {
		args = append(args, "--force-with-lease=refs/heads/"+b+":"+tip)
		refs = append(refs, ":refs/heads/"+b)
	}
	out, err := gitEnv(repo, env, append(append(args, "origin"), refs...)...)
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\t")
		if len(f) >= 2 && f[0] == "-" {
			went[strings.TrimPrefix(f[1], ":refs/heads/")] = true
		}
	}
	return went, err
}

// gitEnv runs git in repo, here, with env, for at most originLimit: what it wrote out, and an error with what it said when it failed.
func gitEnv(repo string, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), originLimit)
	defer cancel()
	cmd := gitrun.Command(ctx, args...)
	cmd.Dir, cmd.Env = repo, env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// rescueDate reads the date in a rescue branch's name: rescue/<member>-YYYY-MM-DD[-n] (a retire's Save) or rescue/<agent>-YYYYMMDD-HHMMSS
// (a runner's).
var rescueDate = regexp.MustCompile(`^rescue/.+-(?:(\d{4}-\d{2}-\d{2})(?:-\d+)?|(\d{8})-\d{6})$`)

// rescueOld is whether branch is a rescue branch whose date is RescueKeep or more before now.
func rescueOld(branch string, now int64) bool {
	m := rescueDate.FindStringSubmatch(branch)
	if m == nil {
		return false
	}
	layout, text := "2006-01-02", m[1]
	if text == "" {
		layout, text = "20060102", m[2]
	}
	at, err := time.ParseInLocation(layout, text, time.Local)
	return err == nil && now-at.Unix() >= RescueKeep
}

// rescueSweep removes the folder's rescue branches older than RescueKeep, those here (but one checked out) and on origin as the
// machine's person.
func (p *pass) rescueSweep(now int64) {
	r := gitrun.Run(p.repo, "for-each-ref", "--format=%(refname:short)", "refs/heads/rescue/")
	for _, b := range strings.Fields(r.Stdout) {
		if !rescueOld(b, now) || p.out[b] {
			continue
		}
		if g := gitrun.Run(p.repo, "branch", "-D", "--", b); g.RC != 0 {
			p.s.holdOnce(p.repo, b, strings.TrimSpace(g.Stderr))
			continue
		}
		p.rescueLocal++
	}
	if !p.reachable || !p.rescueAs.ok {
		return
	}
	tips, err := remoteHeads(p.repo, p.rescueAs.env, "refs/heads/rescue/")
	if err != nil {
		p.s.Log(fmt.Sprintf("task branches: origin's rescue branches of %s not read: %v", p.repo, err))
		return
	}
	lease := map[string]string{}
	for b, tip := range tips {
		if rescueOld(b, now) {
			lease[b] = tip
		}
	}
	p.rescueOrigin = len(p.deleteOnOrigin(p.rescueAs.env, lease))
}
