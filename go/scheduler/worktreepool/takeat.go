package worktreepool

import (
	"fmt"
	"strings"
)

// hasCommit is whether repo holds the commit sha.
func (w at) hasCommit(repo, sha string) bool {
	return w.d.Git(repo, gitRead, "cat-file", "-e", sha+"^{commit}").RC == 0
}

// clean is whether desk has no change to a tracked file and no file git does not know of: nothing a reset would lose.
func (w at) clean(desk string) bool {
	r := w.d.Git(desk, gitRead, "status", "--porcelain", "--untracked-files=all")
	return r.RC == 0 && strings.TrimSpace(r.Stdout) == ""
}

// PinAt is the commit a moved task starts at: sha, held by the claim ref Ref (which Bring reads it from), and the ref of the claim that
// starts, Keep, which this machine points at sha when it is the main computer, so the copy it keeps is the commit the work starts from.
type PinAt struct{ Ref, SHA, Keep string }

// TakeAt is TakeFrom for a task that moved here: the desk it gives is at sha, the commit its work was copied at, and never at the
// repo's default branch. The agent's own desk is taken when it holds nothing unsaved and is put on its branch at sha; a desk with edits,
// or one whose branch another folder has, is left as it is and a new desk is made from sha on a new branch. A sha the repo does not have is brought first (Bring); when it still is not here, why says so and no
// desk is taken: a wait when the why is one (a machine to reach), a failed start otherwise. A plain folder has no commits to start at and
// is taken as it is.
func (p *Pool) TakeAt(agent, repo string, pin PinAt) (Taken, string, error) {
	sha := pin.SHA
	return p.in(agent, repo, func(w at, repo string, folders []Folder) (t Taken, why string, err error) {
		if w.plain(repo) {
			return Taken{Path: repo, How: "plain folder", Repo: repo, Node: w.d.Node()}, "", nil
		}
		if why, err := p.bringPin(w, repo, pin); why != "" || err != nil {
			return t, why, err
		}
		last, branch, err := p.agentRow(agent)
		if err != nil {
			return t, "", err
		}
		if branch == "" {
			branch = agentBranch(p, agent)
		}
		if t, ok := p.resetHeld(w, agent, repo, sha, last, branch, folders); ok {
			return p.recordAt(w, agent, repo, pin, t)
		}
		if err := w.err(); err != nil {
			return t, "", err
		}
		path, err := p.newPath(w, agent, repo)
		if err != nil {
			return t, "", err
		}
		said, why, err := p.add(w, agent, repo, sha, "the commit its work was copied at", path)
		if err != nil || why != "" {
			return t, why, err
		}
		path = w.canonical(path)
		// its own branch name is the one its other folder has: this desk gets a name that is free
		name := w.freeName(repo, branch+"-"+sha[:min(len(sha), 7)], agent)
		if r := w.d.Git(path, gitLimit, "checkout", "-q", "-b", name, sha); r.RC != 0 {
			p.unmake(w, repo, Taken{Path: path, How: "new"})
			return t, fmt.Sprintf("could not start %s from %s in %s: %s", name, sha, path, strings.TrimSpace(r.Stderr)), nil
		}
		if err := p.addFolder(path, repo); err != nil {
			return t, "", err
		}
		if err := p.holdFolder(agent, path); err != nil {
			return t, "", err
		}
		return p.recordAt(w, agent, repo, pin, Taken{Path: path, Branch: name, How: "new", Said: said})
	})
}

func (p *Pool) bringPin(w at, repo string, pin PinAt) (string, error) {
	if w.hasCommit(repo, pin.SHA) {
		return "", nil
	}
	if pin.Ref == "" {
		return "the claim that holds the commit its work was copied at is not known", nil
	}
	if p.Bring != nil {
		if why, err := p.Bring(w.d, repo, pin.Ref, pin.SHA); err != nil || why != "" {
			return why, err
		}
	}
	if err := w.err(); err != nil {
		return "", err
	}
	if !w.hasCommit(repo, pin.SHA) {
		return fmt.Sprintf("the commit %s its work was copied at is not in %s", pin.SHA[:min(len(pin.SHA), 12)], repo), nil
	}
	return "", nil
}

// resetHeld puts the desk agent holds on branch at sha when it holds one that is there and clean, and says so; ok is false when it
// holds none, or its desk has edits, or git would not move the branch there (another folder has it).
func (p *Pool) resetHeld(w at, agent, repo, sha, last, branch string, folders []Folder) (Taken, bool) {
	f := w.mine(folders, agent, last)
	if f == nil || !w.exists(f.Path) || !w.clean(f.Path) {
		return Taken{}, false
	}
	// commits only its branch holds stay on it: the reset is for a branch the pin carries on from
	if tip := w.d.Git(repo, gitRead, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}"); tip.RC == 0 &&
		w.d.Git(repo, gitRead, "merge-base", "--is-ancestor", strings.TrimSpace(tip.Stdout), sha).RC != 0 {
		return Taken{}, false
	}
	if r := w.d.Git(f.Path, gitLimit, "checkout", "-q", "--no-overwrite-ignore", "-B", branch, sha); r.RC != 0 {
		return Taken{}, false
	}
	if err := p.holdFolder(agent, f.Path); err != nil {
		return Taken{}, false
	}
	return Taken{Path: f.Path, Branch: branch, How: "held", Said: []string{fmt.Sprintf("put %s at %s", f.Path, sha[:min(len(sha), 12)])}}, true
}

// recordAt is t as the agent's desk, with the repository and machine it is on.
func (p *Pool) recordAt(w at, agent, repo string, pin PinAt, t Taken) (Taken, string, error) {
	t.Repo, t.Node = repo, w.d.Node()
	if t.Node == "" && pin.Keep != "" {
		if r := w.d.Git(repo, gitRead, "update-ref", pin.Keep, pin.SHA); r.RC != 0 {
			return t, "", fmt.Errorf("git update-ref %s: %s", pin.Keep, strings.TrimSpace(r.Stderr))
		}
	}
	return t, "", p.setAgent(agent, t.Path, t.Branch)
}
