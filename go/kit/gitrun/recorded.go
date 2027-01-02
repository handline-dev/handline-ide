package gitrun

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A task's change is the commits the daemon recorded at its finish. A commit rewritten after that (a rebase, an amend, a conflict fix, a
// fixup folded into it) gets a new sha but keeps its author date, email and subject, so those find it again (Matched).

// AuthorKey is what finds a recorded commit again after a rewrite: its author date, in unix seconds, and author email.
type AuthorKey struct {
	Date  int64
	Email string
}

// AuthoredCommit is a commit with what a task's change records of it.
type AuthoredCommit struct {
	SHA     string
	Parents []string
	Key     AuthorKey
	Subject string
	Notes   []ReleaseNote
}

// ReleaseNote is what a commit changes for the person who uses the product, from a trailer `Release-note: <kind>: <sentence>`.
type ReleaseNote struct{ Kind, Sentence string }

// ParseReleaseNote reads a Release-note trailer's value; false for `none` and for a text of another shape.
func ParseReleaseNote(value string) (ReleaseNote, bool) {
	kind, sentence, _ := strings.Cut(value, ":")
	n := ReleaseNote{strings.TrimSpace(kind), strings.TrimSpace(sentence)}
	return n, n.Sentence != "" && slices.Contains([]string{"new", "faster", "improved", "fixed"}, n.Kind)
}

// authoredFormat is the git log format parseAuthored reads.
const authoredFormat = "--format=%H%x1f%P%x1f%at%x1f%ae%x1f%s%x1f%(trailers:key=Release-note,valueonly,unfold,separator=%x1e)"

func parseAuthored(out string) []AuthoredCommit {
	var cs []AuthoredCommit
	for _, l := range strings.Split(out, "\n") {
		f := strings.SplitN(l, "\x1f", 6)
		if len(f) != 6 {
			continue
		}
		at, _ := strconv.ParseInt(f[2], 10, 64)
		c := AuthoredCommit{SHA: f[0], Parents: strings.Fields(f[1]), Key: AuthorKey{at, f[3]}, Subject: f[4]}
		for _, value := range strings.Split(f[5], "\x1e") {
			if n, ok := ParseReleaseNote(value); ok {
				c.Notes = append(c.Notes, n)
			}
		}
		cs = append(cs, c)
	}
	return cs
}

// Unlanded are the commits of rev that the default branch's Ref does not reach, oldest first, merges left out; none when the repo has
// no default branch. A folder on a machine that cannot be reached now is the error.
func Unlanded(repo, rev string) ([]AuthoredCommit, error) {
	if err := Reach(repo); err != nil {
		return nil, err
	}
	b := BaseOf(repo)
	if b.Ref() == "" {
		return nil, nil
	}
	r := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "log", "--no-merges", "--topo-order", "--reverse", authoredFormat, rev, "--not", b.full(b.Ref()))
	if r.RC != 0 {
		return nil, fmt.Errorf("git log %s in %s: %s", rev, repo, strings.TrimSpace(r.Stderr))
	}
	return parseAuthored(r.Stdout), nil
}

// ChangeOfOwn is the change of the commits of head's (all, oldest first, as Unlanded or Between list them) that own keeps: up to head
// when no commit after its newest is left out, else up to its newest; from `from` (the merge base with the default branch when "") when
// no commit before its oldest is left out, else from that commit's parent, so the work of another task it is stacked on is not in it.
// The zero Change when own keeps none.
func ChangeOfOwn(repo, head, from string, all []AuthoredCommit, own func(AuthoredCommit) bool) (Change, []AuthoredCommit, error) {
	var kept []AuthoredCommit
	first, last := -1, -1
	for i, c := range all {
		if own(c) {
			kept = append(kept, c)
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if len(kept) == 0 {
		return Change{}, nil, nil
	}
	tip := head
	if last < len(all)-1 {
		tip = all[last].SHA
	}
	var c Change
	var err error
	switch {
	case first > 0 && len(all[first].Parents) > 0:
		c, err = ChangeBetween(repo, all[first].Parents[0], tip)
	case from != "":
		c, err = ChangeBetween(repo, from, tip)
	default:
		c, err = ChangeAt(repo, tip)
	}
	return c, kept, err
}

// sinceOf is the git log --since argument that reaches every one of keys: a day before the oldest author date, as a commit's committer
// date, which --since reads, is not before its author date but by a clock's skew.
func sinceOf(keys []AuthorKey) string {
	oldest := keys[0].Date
	for _, k := range keys {
		oldest = min(oldest, k.Date)
	}
	return "--since=" + strconv.FormatInt(oldest-86400, 10)
}

// Matched are, for each commit of log, the indexes into recorded of the recorded commits it is: the commit of a recorded sha, or, when no
// commit of log has that sha (a rebase, an amend, a conflict fix or a folded fixup gave it a new one), each commit with its author key
// and subject, its copies. The key alone tells no commits apart: every agent of a clone commits under its one email, so commits of
// different tasks made in the same second share it; a rewrite that also changed the subject (a reword) is not found again.
func Matched(recorded, log []AuthoredCommit) [][]int {
	out := make([][]int, len(log))
	at, byKey := map[string]int{}, map[AuthorKey][]int{}
	for i, c := range log {
		at[c.SHA] = i
		byKey[c.Key] = append(byKey[c.Key], i)
	}
	for r, rc := range recorded {
		if i, ok := at[rc.SHA]; ok {
			out[i] = append(out[i], r)
			continue
		}
		for _, i := range byKey[rc.Key] {
			if log[i].Subject == rc.Subject {
				out[i] = append(out[i], r)
			}
		}
	}
	return out
}

// TasksOfMatched are the tasks of each of commits, by its sha: those of the recorded commits it is (Matched), tasks[i] being the task
// recorded[i] was recorded for, lowest first; a commit that is none is left out.
func TasksOfMatched(recorded []AuthoredCommit, tasks []int64, commits []AuthoredCommit) map[string][]int64 {
	out := map[string][]int64{}
	for i, of := range Matched(recorded, commits) {
		for _, r := range of {
			if sha := commits[i].SHA; !slices.Contains(out[sha], tasks[r]) {
				out[sha] = append(out[sha], tasks[r])
			}
		}
	}
	for _, ts := range out {
		slices.Sort(ts)
	}
	return out
}

// Authored are cs as the commits a recorded change is matched against.
func Authored(cs []Commit) []AuthoredCommit {
	out := make([]AuthoredCommit, len(cs))
	for i, c := range cs {
		out[i] = AuthoredCommit{SHA: c.SHA, Key: c.Key, Subject: c.Subject}
	}
	return out
}

// Found is a commit of a log with the indexes into the recorded commits it was found for of those it is.
type Found struct {
	AuthoredCommit
	Of []int
}

// Find are the commits of the log of revs that are recorded commits (Matched), newest first, merges left out; none for none recorded.
func Find(repo string, recorded []AuthoredCommit, revs ...string) ([]Found, error) {
	if len(recorded) == 0 {
		return nil, nil
	}
	keys := make([]AuthorKey, len(recorded))
	want := map[AuthorKey]bool{}
	for i, c := range recorded {
		keys[i], want[c.Key] = c.Key, true
	}
	args := append([]string{"--no-optional-locks", "log", "--no-merges", authoredFormat, sinceOf(keys)}, revs...)
	r := RunTimeout(repo, 20*time.Second, args...)
	if r.RC != 0 {
		return nil, fmt.Errorf("git log in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	var log []AuthoredCommit
	for _, c := range parseAuthored(r.Stdout) {
		if want[c.Key] {
			log = append(log, c)
		}
	}
	var out []Found
	for i, of := range Matched(recorded, log) {
		if len(of) > 0 {
			out = append(out, Found{log[i], of})
		}
	}
	return out, nil
}

// PushedBefore is what the clone's origin copy of the default branch was before this clone's push that brought it rev: the newest
// value its reflog kept that does not reach rev, when the entry after it is a push; "" when rev came by a fetch, no such value is kept
// (a clone's first push: its reflog keeps no entry for the copy the clone made) among its newest 50, or the branch has no origin copy.
func PushedBefore(repo, rev string) string {
	b := BaseOf(repo)
	if len(b.Refs) == 0 || b.Ref() == b.Branch {
		return ""
	}
	r := Run(repo, "reflog", "show", "-n", "50", "--format=%H%x1f%gs", b.full(b.Ref())) // a push long ago is not looked for
	if r.RC != 0 {
		return ""
	}
	came := ""
	for _, l := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		sha, how, _ := strings.Cut(l, "\x1f")
		if Run(repo, "merge-base", "--is-ancestor", rev, sha).RC != 0 {
			if !strings.HasPrefix(came, "update by push") {
				return ""
			}
			return sha
		}
		came = how
	}
	return ""
}

// Between are the commits of tip that from does not reach, oldest first, merges left out.
func Between(repo, from, tip string) ([]AuthoredCommit, error) {
	r := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "log", "--no-merges", "--topo-order", "--reverse", authoredFormat, tip, "--not", from)
	if r.RC != 0 {
		return nil, fmt.Errorf("git log %s..%s in %s: %s", short(from), short(tip), repo, strings.TrimSpace(r.Stderr))
	}
	return parseAuthored(r.Stdout), nil
}

// NamedCommits are the commits of the default branch's Ref and of every local branch whose subject names a task (NamedTasks), newest
// first: what a task's change was found by before the daemon recorded it.
func NamedCommits(repo string) ([]AuthoredCommit, error) {
	b := BaseOf(repo)
	if b.Ref() == "" {
		return nil, nil
	}
	r := RunTimeout(repo, 60*time.Second, "--no-optional-locks", "log", "--no-merges", authoredFormat, b.full(b.Ref()), "--branches")
	if r.RC != 0 {
		return nil, fmt.Errorf("git log in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	var out []AuthoredCommit
	for _, c := range parseAuthored(r.Stdout) {
		if len(NamedTasks(c.Subject)) > 0 {
			out = append(out, c)
		}
	}
	return out, nil
}
