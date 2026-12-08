package gitrun

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Pushed is the remote branch that holds task tid's newest commit (a commit naming the task, Names), with that branch's head, as repo
// last fetched its remote: what of the task's work went beyond the machine it was made on. A commit on no branch but the default one
// names that branch (work that landed). Both "" when no remote branch holds one.
func Pushed(repo string, tid int64) (branch, head string, err error) {
	b := BaseOf(repo)
	if b.Ref() == "" {
		return "", "", nil
	}
	newest, err := newestNaming(repo, tid, "--remotes", "--not", b.full(b.Ref()))
	if err != nil || newest == "" {
		if err == nil {
			newest, err = newestNaming(repo, tid, b.full(b.Ref()))
		}
		if err != nil || newest == "" {
			return "", "", err
		}
		return b.Branch, newest, nil
	}
	r := Run(repo, "for-each-ref", "--contains", newest, "--sort=-committerdate", "--format=%(objectname) %(refname:lstrip=3)", "refs/remotes")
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

// newestNaming is the newest commit of the log of revs that names task tid, "" for none.
func newestNaming(repo string, tid int64, revs ...string) (string, error) {
	args := append([]string{"--no-optional-locks", "log"}, revs...)
	r := RunTimeout(repo, 20*time.Second, append(args, "--no-merges", "-F", "--grep=T"+strconv.FormatInt(tid, 10), "--format=%H%x1f%s")...)
	if r.RC != 0 {
		return "", fmt.Errorf("git log in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	for _, l := range strings.Split(r.Stdout, "\n") {
		if sha, subject, ok := strings.Cut(l, "\x1f"); ok && Names(subject, tid) {
			return sha, nil
		}
	}
	return "", nil
}
