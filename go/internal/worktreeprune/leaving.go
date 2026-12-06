package worktreeprune

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
)

// Leave is one worktree a deleted agent leaves, and how it goes: "" removed (with its branch when that is merged), or Save or Force.
type Leave struct {
	Wt   Worktree
	Repo string // the repository's own checkout, where its branch is deleted
	How  string
}

// Leaving is how each of agent's worktrees mine goes when it is deleted, decided before anything changes: an agent is deleted only once
// its worktrees are gone, so none is left behind. One that is gone already, the repository's own checkout and one another agent also
// works in are not touched; a locked one is never removed, force or not. One on no branch is judged by its HEAD. refused says, in plain
// words, why one cannot go; then nothing is done. choice is the answer for a worktree that holds work (Save or Force); with none such a
// worktree refuses the retire.
func Leaving(q db.Q, agent string, mine []string, choice string) (plans []Leave, refused string, err error) {
	if len(mine) == 0 {
		return nil, "", nil
	}
	others, err := AgentWorktrees(q, agent)
	if err != nil {
		return nil, "", err
	}
	for _, path := range mine {
		all := List(path)
		wt, found := Find(all, path)
		if !found || Real(all[0].Path) == Real(path) {
			continue
		}
		why := WhyKept(wt, others, "")
		if why == OnNoBranch {
			why = DetachedWork(path)
		}
		switch {
		case why == "":
			plans = append(plans, Leave{wt, all[0].Path, ""})
		case why == "not a checkout" || why == "an agent works in it":
		case HoldsWork(why) && (choice == Force || choice == Save):
			plans = append(plans, Leave{wt, all[0].Path, choice})
		case HoldsWork(why):
			return nil, fmt.Sprintf("%s holds work (%s), so %s is not deleted; answer save or force for it.", path, why, addr.Ref(agent)), nil
		case why == "locked":
			return nil, fmt.Sprintf("%s cannot be removed (locked), so %s is not deleted; unlock it first.", path, addr.Ref(agent)), nil
		case choice == Force:
			plans = append(plans, Leave{wt, all[0].Path, choice})
		default:
			return nil, fmt.Sprintf("%s cannot be removed (%s), so %s is not deleted; force removes it.", path, why, addr.Ref(agent)), nil
		}
	}
	return plans, "", nil
}

// Asks is what a retire of agent asks before it runs, read as the default answer Save would go: held is a plain sentence for each
// worktree that holds work (the answer Save or Force decides how it goes), refused why the retire would be refused even so ("" when it
// would not).
func Asks(q db.Q, agent string) (held []string, refused string, err error) {
	mine, err := Of(q, agent)
	if err != nil {
		return nil, "", err
	}
	plans, refused, err := Leaving(q, agent, mine, Save)
	if err != nil || refused != "" {
		return nil, refused, err
	}
	for _, l := range plans {
		if l.How != Save {
			continue
		}
		_, files, commits := Unsaved(l.Wt.Path)
		var what []string
		if files > 0 {
			what = append(what, count(files, "changed file"))
		}
		if commits > 0 {
			what = append(what, count(commits, "commit")+" not on "+gitrun.DefaultBranch(l.Wt.Path))
		}
		if len(what) == 0 {
			what = append(what, "a branch not merged into "+gitrun.DefaultBranch(l.Wt.Path))
		}
		held = append(held, l.Wt.Path+" holds work: "+strings.Join(what, " and ")+".")
	}
	return held, "", nil
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
