package projectdir

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// The move scenario matrix: each row is one project (a base plus one change that has gone wrong before) carried over a fault in one
// call of the move. Both machines share this disk, so the target is a recorder, as in the other replay tests. A carried row must
// arrive with the same git state, files and empty folders; a failed row must leave the source as it was, nothing of the move behind
// and the target told to drop what it made. A row that fails today is listed in knownFailing with its root cause (C1 git state a
// cloned folder does not keep, C4 a relative worktree link); a listed row that passes fails the test, so the list cannot go stale.
// Not here: faults that need two daemons (a restart, a cancel, a second move).

// baseKinds are the two ways a folder goes: whole, and cloned from a remote the target can reach.
var baseKinds = []struct {
	name  string
	build func(t *testing.T) (repo, wt, remote string)
}{
	{"whole", func(t *testing.T) (string, string, string) { repo, wt := project(t); return repo, wt, "" }},
	{"cloned", withRemote},
}

// changes are what a project holds besides the base's own changes.
var changes = []struct {
	name  string
	apply func(t *testing.T, repo, wt string)
}{
	{"plain", func(*testing.T, string, string) {}},
	{"stash", func(t *testing.T, repo, _ string) {
		write(t, map[string]string{filepath.Join(repo, "b.txt"): "stashed\n"})
		git(t, repo, "stash", "push", "-q", "-m", "set aside", "b.txt")
	}},
	{"detached", func(t *testing.T, _, wt string) { git(t, wt, "checkout", "-q", "--detach") }},
	{"empty-folders", func(t *testing.T, repo, wt string) {
		for _, d := range []string{filepath.Join(repo, "empty", "inner"), filepath.Join(wt, "empty-in-desk")} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}},
	{"submodule", func(t *testing.T, repo, _ string) {
		sub := filepath.Join(filepath.Dir(repo), "sub-src")
		write(t, map[string]string{filepath.Join(sub, "s.txt"): "s\n"})
		git(t, sub, "init", "-q", "-b", "main")
		git(t, sub, "add", "-A")
		git(t, sub, "commit", "-q", "-m", "sub")
		git(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "sub")
		git(t, repo, "commit", "-q", "-m", "add the submodule")
	}},
	{"added-then-removed", func(t *testing.T, _, wt string) {
		write(t, map[string]string{filepath.Join(wt, "ad.txt"): "ad\n"})
		git(t, wt, "add", "ad.txt")
		if err := os.Remove(filepath.Join(wt, "ad.txt")); err != nil {
			t.Fatal(err)
		}
	}},
	{"relative-worktree", func(t *testing.T, repo, _ string) {
		git(t, repo, "worktree", "add", "-q", "--relative-paths", "-b", "rel", filepath.Join(repo+".worktrees.noindex", "rel-1"))
	}},
}

// fault is one failure of one call: op is the call (plan, clone, have, pack, unpack, read, write, unpacked), side the machine it
// reaches, how what goes wrong: "fail" the call is refused, "lose" it ran and its answer never came (a link that dropped; a hang the
// master gives up on reads the same), nth which call of that op (1 first).
type fault struct {
	side, op, how string
	nth           int
}

func (f fault) String() string {
	if f.op == "" {
		return "no-fault"
	}
	return fmt.Sprintf("%s-%s-%s-%d", f.side, f.op, f.how, f.nth)
}

// faults are every fault on the plain project; the other projects take faultsOfChange, which reach the same stages the change can
// alter (what is packed, written and put in place).
var faults = []fault{
	{},
	{"source", "plan", "fail", 1},
	{"target", "clone", "fail", 1},
	{"target", "clone", "lose", 1},
	{"target", "have", "fail", 1},
	{"source", "pack", "fail", 1},
	{"target", "unpack", "fail", 1},
	{"source", "read", "fail", 1},
	{"target", "write", "fail", 1},
	{"target", "write", "lose", 2},
	{"target", "unpacked", "fail", 1},
	{"target", "unpacked", "lose", 1},
}

var faultsOfChange = []fault{{}, {"target", "write", "fail", 1}, {"target", "unpacked", "lose", 1}}

// reaches is whether f can fire on a base: a folder with no remote is never cloned.
func reaches(base string, f fault) bool {
	return base == "cloned" || (f.op != "clone" && f.op != "have")
}

// knownFailing are the rows that fail today, by "base/change/fault", with the root cause of each.
var knownFailing = map[string]string{
	"whole/empty-folders/no-fault":       "C1: an empty folder of a desk is not carried",
	"cloned/empty-folders/no-fault":      "C1: empty folders are not carried",
	"cloned/submodule/no-fault":          "C1: the submodule's checkout is not carried",
	"cloned/added-then-removed/no-fault": "C1: a file added and then removed fails the whole move",
	"whole/relative-worktree/no-fault":   "C4: a worktree with a relative link is not found, so its desk is lost",
	"cloned/relative-worktree/no-fault":  "C4: a worktree with a relative link is not found, so its desk is lost",
}

// call is one call a move made, kept for what the rows check of it.
type call struct {
	side, op string
	paths    []string
}

// faulty is a Remote that goes wrong on the call f names, and keeps every call.
type faulty struct {
	Remote
	side  string
	f     fault
	seen  int
	fired *bool
	calls *[]call
}

func (r *faulty) Project(op string, p map[string]any, wait time.Duration) (map[string]any, error) {
	c := call{side: r.side, op: op}
	if list, ok := p["paths"].([]string); ok {
		c.paths = list
	}
	*r.calls = append(*r.calls, c)
	if r.f.op == op && r.f.side == r.side {
		if r.seen++; r.seen == r.f.nth {
			*r.fired = true
			if r.f.how == "fail" {
				return nil, errors.New("injected: the call failed")
			}
			_, _ = r.Remote.Project(op, p, wait)
			return nil, errors.New("injected: the answer never came")
		}
	}
	return r.Remote.Project(op, p, wait)
}

// gitState is what a project holds that a move must keep, as text: for the main folder and each worktree it lists its commit and
// branch, status and changes, the content of its untracked files, its empty folders; for the repository its refs, stash and submodules.
func gitState(t *testing.T, repo string) string {
	t.Helper()
	var b strings.Builder
	trees := []string{repo}
	for _, l := range strings.Split(git(t, repo, "worktree", "list", "--porcelain"), "\n") {
		if p, ok := strings.CutPrefix(l, "worktree "); ok && p != repo {
			trees = append(trees, p)
		}
	}
	sort.Strings(trees[1:])
	for _, dir := range trees {
		if _, err := os.Stat(dir); err != nil {
			fmt.Fprintf(&b, "== %s is missing\n", dir)
			continue
		}
		fmt.Fprintf(&b, "== %s\nhead %s", dir, git(t, dir, "rev-parse", "HEAD"))
		fmt.Fprintf(&b, "branch %s", git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"))
		fmt.Fprintf(&b, "status\n%s", git(t, dir, "status", "--porcelain=v1", "--untracked-files=all"))
		fmt.Fprintf(&b, "diff %x\n", sha256.Sum256([]byte(git(t, dir, "diff", "HEAD", "--binary"))))
		fmt.Fprintf(&b, "index %s", git(t, dir, "ls-files", "--stage"))
		for _, f := range strings.Fields(git(t, dir, "ls-files", "-o", "--exclude-standard")) {
			data, _ := os.ReadFile(filepath.Join(dir, f))
			fmt.Fprintf(&b, "untracked %s %x\n", f, sha256.Sum256(data))
		}
		var empty []string
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if d.Name() == ".git" || strings.Contains(p, "/node_modules") || strings.Contains(p, "/weights") {
				return filepath.SkipDir
			}
			if entries, _ := os.ReadDir(p); len(entries) == 0 {
				empty = append(empty, strings.TrimPrefix(p, dir))
			}
			return nil
		})
		fmt.Fprintf(&b, "empty folders %v\n", empty)
	}
	for _, l := range strings.SplitAfter(git(t, repo, "for-each-ref"), "\n") { // origin/HEAD is the clone's own pointer, whoever made it
		if !strings.HasSuffix(strings.TrimSpace(l), "refs/remotes/origin/HEAD") {
			fmt.Fprintf(&b, "ref %s", l)
		}
	}
	fmt.Fprintf(&b, "stash\n%s", git(t, repo, "stash", "list"))
	fmt.Fprintf(&b, "submodules\n%s", git(t, repo, "submodule", "status"))
	return b.String()
}

// leftovers are the names a move leaves in the folders' parent or the temp folder when it ends: staging, clones in the making, bundles.
func leftovers(repo string) []string {
	var out []string
	for dir, marks := range map[string][]string{filepath.Dir(repo): {".moving-", ".clone-"}, os.TempDir(): {"handline-move-"}} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(e.Name(), m) }) {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	return out
}

// settled is leftovers and the move streams still held, waited on for a moment: the source removes its bundle as its stream ends.
func settled(repo string) (left []string) {
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		streamsMu.Lock()
		held := len(streams)
		streamsMu.Unlock()
		left = leftovers(repo)
		if held > 0 {
			left = append(left, fmt.Sprintf("%d move stream(s) still held", held))
		}
		if len(left) == 0 || time.Now().After(deadline) {
			return left
		}
	}
}

// runRow carries one project over one fault and returns what is wrong after, "" when nothing is.
func runRow(t *testing.T, base, change int, f fault) string {
	t.Setenv("TMPDIR", t.TempDir()) // bundles go here, so a leftover is this row's
	repo, wt, remote := baseKinds[base].build(t)
	changes[change].apply(t, repo, wt)
	before := gitState(t, repo)
	var calls []call
	var fired bool
	target := &cloneRec{remote: remote}
	from := &faulty{Remote: Here{Label: "Mac mini"}, side: "source", f: f, fired: &fired, calls: &calls}
	to := &faulty{Remote: target, side: "target", f: f, fired: &fired, calls: &calls}
	man, err := Carry(from, to, []string{repo})
	if f.op != "" && fired && err == nil {
		return "the fault fired and the move still answered done"
	}
	if f.op != "" && !fired && err != nil {
		return "the move failed with no fault fired: " + err.Error()
	}
	if err != nil {
		if after := gitState(t, repo); after != before {
			return "the source changed:\n" + diffText(before, after)
		}
		if left := settled(repo); len(left) > 0 {
			return fmt.Sprintf("left behind: %v", left)
		}
		for _, c := range target.cloned {
			if !slices.ContainsFunc(calls, func(k call) bool { return k.op == "remove" && slices.Contains(k.paths, c) }) {
				return "the clone at " + c + " was not removed"
			}
		}
		return ""
	}
	// Carried: the source is another machine, its folders go, and the target puts the copy at the same paths.
	os.RemoveAll(repo)
	os.RemoveAll(repo + ".worktrees.noindex")
	for _, w := range man.Worktrees {
		os.RemoveAll(w.Path)
	}
	if len(target.cloned) > 0 {
		git(t, filepath.Dir(repo), "clone", "-q", remote, repo)
	}
	if err := target.replay(); err != nil {
		return "the target could not put the copy in place: " + err.Error()
	}
	if after := gitState(t, repo); after != before {
		return "the project did not arrive as it left:\n" + diffText(before, after)
	}
	if left := settled(repo); len(left) > 0 {
		return fmt.Sprintf("left behind: %v", left)
	}
	return ""
}

// diffText is the lines that differ between a and b, as - and + lines.
func diffText(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out []string
	for _, l := range la {
		if !slices.Contains(lb, l) {
			out = append(out, "- "+l)
		}
	}
	for _, l := range lb {
		if !slices.Contains(la, l) {
			out = append(out, "+ "+l)
		}
	}
	return strings.Join(out, "\n")
}

func TestTheMoveScenarioMatrix(t *testing.T) {
	counts := map[string]int{}
	for base := range baseKinds {
		for change := range changes {
			set := faultsOfChange
			if change == 0 {
				set = faults
			}
			for _, f := range set {
				if !reaches(baseKinds[base].name, f) {
					continue
				}
				key := baseKinds[base].name + "/" + changes[change].name + "/" + f.String()
				t.Run(key, func(t *testing.T) {
					if why := runRow(t, base, change, f); why != "" {
						if tag, ok := knownFailing[key]; ok {
							counts["known failing "+tag]++
							t.Logf("known failing (%s): %s", tag, why)
							return
						}
						counts["failing"]++
						t.Error(why)
						return
					}
					if tag, ok := knownFailing[key]; ok {
						counts["failing"]++
						t.Errorf("listed as known failing (%s) but it passes: take it off the list", tag)
						return
					}
					counts["passing"]++
				})
			}
		}
	}
	t.Logf("rows by verdict: %v", counts)
}
