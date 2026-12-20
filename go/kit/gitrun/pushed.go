package gitrun

import (
	"fmt"
	"strings"
)

// Pushed is the remote branch that holds the newest of a task's recorded commits (found by keys, their AuthorKey), with that branch's
// head, as repo last fetched its remote: what of the task's work went beyond the machine it was made on. A commit on no branch but the
// default one names that branch (work that landed). Both "" when no remote branch holds one.
func Pushed(repo string, keys []AuthorKey) (branch, head string, err error) {
	b := BaseOf(repo)
	if b.Ref() == "" || len(keys) == 0 {
		return "", "", nil
	}
	found, err := Find(repo, keys, "--remotes", "--not", b.full(b.Ref()))
	if err != nil {
		return "", "", err
	}
	if len(found) == 0 {
		if found, err = Find(repo, keys, b.full(b.Ref())); err != nil || len(found) == 0 {
			return "", "", err
		}
		return b.Branch, found[0].SHA, nil
	}
	r := Run(repo, "for-each-ref", "--contains", found[0].SHA, "--sort=-committerdate", "--format=%(objectname) %(refname:lstrip=3)", "refs/remotes")
	if r.RC != 0 {
		return "", "", fmt.Errorf("git for-each-ref in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	for _, l := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		if sha, name, ok := strings.Cut(l, " "); ok && name != "HEAD" && name != b.Branch {
			return name, sha, nil
		}
	}
	return "", "", nil
}
