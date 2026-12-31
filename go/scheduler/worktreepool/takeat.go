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
type PinAt struct{ Ref, SHA, Keep, Edits, EditsRef string }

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
		if folder := w.mine(folders, agent, last); folder != nil && w.exists(folder.Path) {
			pruneEditsMarkers(w, folder.Path, pin.Edits)
		}
		if t, ok := p.reuseEdits(w, agent, pin, last, branch, folders); ok {
			return p.recordAt(w, agent, repo, pin, t)
		}
		if t, ok := p.resetHeld(w, agent, repo, sha, last, branch, folders); ok {
			p.restoreEdits(w, repo, pin, &t)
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
		t = Taken{Path: path, Branch: name, How: "new", Said: said}
		p.restoreEdits(w, repo, pin, &t)
		return p.recordAt(w, agent, repo, pin, t)
	})
}

const editsMarker = "refs/worktree/handline-edits/"

func pruneEditsMarkers(w at, folder, keep string) {
	refs := w.d.Git(folder, gitRead, "for-each-ref", "--format=%(refname)", editsMarker)
	if refs.RC != 0 {
		return
	}
	for _, ref := range strings.Fields(refs.Stdout) {
		if strings.HasPrefix(ref, editsMarker) && ref != editsMarker+keep {
			w.d.Git(folder, gitRead, "update-ref", "-d", ref)
		}
	}
}

// reuseEdits keeps the same dirty desk if a launch was withdrawn after restoring this snapshot.
func (p *Pool) reuseEdits(w at, agent string, pin PinAt, last, branch string, folders []Folder) (Taken, bool) {
	if pin.Edits == "" {
		return Taken{}, false
	}
	folder := w.mine(folders, agent, last)
	if folder == nil || !w.exists(folder.Path) {
		return Taken{}, false
	}
	head := w.d.Git(folder.Path, gitRead, "rev-parse", "--verify", "HEAD^{commit}")
	marker := w.d.Git(folder.Path, gitRead, "rev-parse", "--verify", "--quiet", editsMarker+pin.Edits)
	if head.RC != 0 || strings.TrimSpace(head.Stdout) != pin.SHA || marker.RC != 0 || strings.TrimSpace(marker.Stdout) != pin.SHA {
		return Taken{}, false
	}
	if err := p.holdFolder(agent, folder.Path); err != nil {
		return Taken{}, false
	}
	return Taken{Path: folder.Path, Branch: branch, How: "held"}, true
}

// restoreEdits never holds the task's start: a failed snapshot stays on its source.
func (p *Pool) restoreEdits(w at, repo string, pin PinAt, taken *Taken) {
	if pin.Edits == "" {
		return
	}
	taken.EditsFailed = true
	if !w.clean(taken.Path) {
		return
	}
	if !w.hasCommit(repo, pin.Edits) {
		if p.BringEdits == nil || p.BringEdits(w.d, repo, pin.EditsRef, pin.Edits, pin.SHA) != nil || !w.hasCommit(repo, pin.Edits) {
			return
		}
	}
	if ignoredEditsConflict(w, taken.Path, pin.SHA, pin.Edits) {
		return
	}
	if w.d.Git(taken.Path, gitLimit, "read-tree", "-m", "-u", pin.SHA, pin.Edits).RC != 0 ||
		w.d.Git(taken.Path, gitLimit, "reset", "-q", "--mixed").RC != 0 ||
		w.d.Git(taken.Path, gitRead, "update-ref", editsMarker+pin.Edits, pin.SHA).RC != 0 {
		w.d.Git(taken.Path, gitLimit, "reset", "-q", "--hard", pin.SHA)
		w.d.Git(taken.Path, gitLimit, "clean", "-fdq")
		return
	}
	taken.EditsFailed = false
}

// read-tree may overwrite ignored files, so do not restore across one.
func ignoredEditsConflict(w at, folder, base, edits string) bool {
	changed := w.d.Git(folder, gitLimit, "diff-tree", "--no-commit-id", "--name-only", "--no-renames", "-r", "-z", base, edits)
	ignored := w.d.Git(folder, gitLimit, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	if changed.RC != 0 || ignored.RC != 0 {
		return true
	}
	for _, change := range strings.Split(changed.Stdout, "\x00") {
		if change == "" {
			continue
		}
		for _, name := range strings.Split(ignored.Stdout, "\x00") {
			name = strings.TrimSuffix(name, "/")
			if name != "" && (name == change || strings.HasPrefix(name, change+"/") || strings.HasPrefix(change, name+"/")) {
				return true
			}
		}
	}
	return false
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
