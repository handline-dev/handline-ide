package landok

import (
	"testing"

	"github.com/handline/handline/go/kit/gitrun"
)

// An OK'd branch with a commit beneath its own, another task's or its own first one, holds once that commit lands under a new sha, main
// edits the file it added and a context line of the branch's hunk, and the branch is rebased: the OK'd change is read less that commit,
// so the landed file is not read as deleted, at the handoff, at the push check and after the push. A fix after an automatic OK over that
// rebase is read over the owner's OK the same way, and is judged by its own screen lines alone.
func TestAnOKHoldsOverARebaseThatDropsALandedCommitBeneathIt(t *testing.T) {
	for _, beneath := range []string{"another task's (T1)", "the task's own (T2)"} {
		t.Run(beneath, func(t *testing.T) {
			e := newRepoEnv(t)
			e.write("apps/web/src/a.tsx", "1\n2\n3\n4\n5\n6\n")
			e.commit("longer")
			e.git("checkout", "-q", "-b", "menu")
			e.write("apps/web/src/town/CityMenu.tsx", "menu\n")
			menu := e.commit("the city menu, " + beneath)
			e.git("checkout", "-q", "-b", "work")
			e.write("apps/web/src/a.tsx", "1\nTWO\n3\n4\n5\n6\n")
			e.ok(2, menu, e.commit("the badge (T2)"))
			e.git("checkout", "-q", "main")
			e.write("go/a.go", "package a\n\nvar x = 1\n")
			e.commit("other work")
			e.git("cherry-pick", menu)
			e.write("apps/web/src/town/CityMenu.tsx", "MENU\n")
			e.write("apps/web/src/a.tsx", "1\n2\n3\n4\nFIVE\n6\n") // a context line of the badge's hunk: its change gets a new id
			main := e.commit("the menu grows")
			e.git("checkout", "-q", "work")
			e.git("rebase", "-q", "main")
			tip := e.git("rev-parse", "HEAD")
			if got := e.git("log", "--format=%s", main+"..HEAD"); got != "the badge" {
				t.Fatalf("the rebased branch holds %q, want the badge alone", got)
			}
			ch, err := gitrun.ChangeBetween(e.repo, main, tip)
			if err != nil {
				t.Fatal(err)
			}
			if h, err := Holds(e.d, e.repo, 2, ch); err != nil || !h.Holds || !h.Rebased || h.Why != "" {
				t.Fatalf("Holds = %+v, %v; want the OK to hold as rebased", h, err)
			}
			if got := e.find(main, tip); len(got) != 0 {
				t.Fatalf("push check found %v, want nothing", got)
			}
			e.git("branch", "-f", "main", tip)
			if got := e.find(main, tip); len(got) != 0 {
				t.Fatalf("after the push found %v, want nothing", got)
			}
			e.git("branch", "-f", "main", main)
			e.autoOK(2, main, tip)
			e.write("apps/web/src/a.tsx", "1\nTWO\nTHREE\n4\nFIVE\n6\n")
			ch, err = gitrun.ChangeBetween(e.repo, main, e.commit("the badge again (T2)"))
			if err != nil {
				t.Fatal(err)
			}
			h, err := Holds(e.d, e.repo, 2, ch)
			if err != nil || !h.Holds || !h.Fix || !h.Owner || len(h.Screen) != 1 || h.Screen[0].Path != "apps/web/src/a.tsx" {
				t.Fatalf("Holds = %+v, %v; want the edit of a.tsx alone, a fix over the owner's OK", h, err)
			}
		})
	}
}

// An OK'd branch stacked on another task's commit that has not landed holds when that commit is amended and the branch rebased onto it:
// the OK'd change is read less the commit another task's change records.
func TestAnOKHoldsOverARebaseOntoAnotherTasksAmendedCommit(t *testing.T) {
	e := newRepoEnv(t)
	e.write("apps/web/src/a.tsx", "1\n2\n3\n4\n5\n6\n")
	e.commit("longer")
	e.git("checkout", "-q", "-b", "menu")
	e.write("apps/web/src/town/CityMenu.tsx", "menu\n")
	e.commit("the city menu (T1)")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/a.tsx", "1\nTWO\n3\n4\n5\n6\n")
	tip := e.commit("the badge (T2)")
	e.ok(2, e.git("rev-parse", "menu"), tip)
	e.git("checkout", "-q", "menu")
	e.write("apps/web/src/town/CityMenu.tsx", "MENU\n")
	e.write("apps/web/src/a.tsx", "1\n2\n3\n4\nFIVE\n6\n")
	e.git("commit", "-q", "--amend", "--no-edit")
	menu := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "work")
	e.git("rebase", "-q", "--onto", menu, tip+"^")
	ch, err := gitrun.ChangeBetween(e.repo, menu, e.git("rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	if h, err := Holds(e.d, e.repo, 2, ch); err != nil || !h.Holds || !h.Rebased || h.Why != "" {
		t.Fatalf("Holds = %+v, %v; want the OK to hold as rebased", h, err)
	}
}
