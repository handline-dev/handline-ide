package gitrun

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ChangedFile is one file of a change: git's status for it (A, M or D; a rename is a delete and an add), and the lines it adds and
// removes. Binary is a file git counts no lines of.
type ChangedFile struct {
	Path           string
	Status         byte
	Added, Removed int
	Binary         bool
	lines          []string // its + and - lines, which tell one version of the file's change from another wherever the hunks sit
	blob           string   // the blob it ends at, which tells binary versions apart
}

// Lines is how many lines the file's change adds and removes.
func (f ChangedFile) Lines() int { return f.Added + f.Removed }

// Change is a task's change as its repo holds it: Branch the local branch it was read from ("" when none was), Tip the commit it ends
// at, Base the merge base of Tip and the default branch, ID the patch-id of Base..Tip (git patch-id --verbatim: whitespace and context
// lines count, line numbers do not, so a rebase that edits a line beside a hunk gives a new id; Since tells whether its own lines moved)
// and Files what it changes. The zero Change is none.
type Change struct {
	Branch        string
	Tip, Base, ID string
	Files         []ChangedFile
}

// TaskChange is the change of task tid not landed yet: up to the head of the newest local branch that holds the task's newest commit
// not on the default branch's Ref (a commit naming the task, Names) and is not another task's stacked on it (stackedOn), else up to that
// commit; none when there is no such commit.
func TaskChange(repo string, tid int64) (Change, error) {
	if err := Reach(repo); err != nil {
		return Change{}, err
	}
	b := BaseOf(repo)
	if b.Ref() == "" {
		return Change{}, nil
	}
	r := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "log", "--branches", "--not", b.full(b.Ref()), "--no-merges", "-F",
		"--grep=T"+strconv.FormatInt(tid, 10), "--format=%H%x1f%s")
	if r.RC != 0 {
		return Change{}, fmt.Errorf("git log in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	newest := ""
	for _, l := range strings.Split(r.Stdout, "\n") {
		if sha, subject, ok := strings.Cut(l, "\x1f"); ok && Names(subject, tid) {
			newest = sha
			break
		}
	}
	if newest == "" {
		return Change{}, nil
	}
	r = Run(repo, "for-each-ref", "--contains", newest, "--sort=-committerdate", "--format=%(objectname) %(refname)", "refs/heads")
	if r.RC != 0 {
		return Change{}, fmt.Errorf("git for-each-ref in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	tip, branch := newest, ""
	for _, l := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		sha, ref, ok := strings.Cut(l, " ")
		if !ok || ref == "refs/heads/"+b.Branch {
			continue
		}
		stacked, err := stackedOn(repo, b.full(b.Ref()), newest, sha)
		if err != nil {
			return Change{}, err
		}
		if !stacked {
			tip, branch = sha, strings.TrimPrefix(ref, "refs/heads/")
			break
		}
	}
	c, err := ChangeAt(repo, tip)
	if err != nil {
		return Change{}, err
	}
	c.Branch = branch
	return c, nil
}

// Pushed is the remote branch that holds task tid's newest commit not on the default branch (a commit naming the task, Names), with
// that branch's head, as repo last fetched its remote: what of the task's work went beyond the machine it was made on. Both "" when no
// remote branch holds one.
func Pushed(repo string, tid int64) (branch, head string, err error) {
	b := BaseOf(repo)
	if b.Ref() == "" {
		return "", "", nil
	}
	r := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "log", "--remotes", "--not", b.full(b.Ref()), "--no-merges", "-F",
		"--grep=T"+strconv.FormatInt(tid, 10), "--format=%H%x1f%s")
	if r.RC != 0 {
		return "", "", fmt.Errorf("git log in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	newest := ""
	for _, l := range strings.Split(r.Stdout, "\n") {
		if sha, subject, ok := strings.Cut(l, "\x1f"); ok && Names(subject, tid) {
			newest = sha
			break
		}
	}
	if newest == "" {
		return "", "", nil
	}
	r = Run(repo, "for-each-ref", "--contains", newest, "--sort=-committerdate", "--format=%(objectname) %(refname:lstrip=3)", "refs/remotes")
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

// stackedOn is whether the branch at head is another task's work stacked on the task whose newest commit is newest: a commit after it
// and not on main names a task. One naming the same task would have been newest.
func stackedOn(repo, main, newest, head string) (bool, error) {
	if head == newest {
		return false, nil
	}
	r := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "log", "--no-merges", "--format=%s", newest+".."+head, "--not", main)
	if r.RC != 0 {
		return false, fmt.Errorf("git log %s..%s in %s: %s", short(newest), short(head), repo, strings.TrimSpace(r.Stderr))
	}
	for _, s := range strings.Split(r.Stdout, "\n") {
		if len(NamedTasks(s)) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// ChangeAt is the change tip makes over its merge base with the default branch's Ref.
func ChangeAt(repo, tip string) (Change, error) {
	b := BaseOf(repo)
	if b.Ref() == "" {
		return Change{}, fmt.Errorf("%s has no %s branch", repo, b.Branch)
	}
	mb := Run(repo, "merge-base", tip, b.full(b.Ref()))
	if mb.RC != 0 {
		return Change{}, fmt.Errorf("git merge-base %s in %s: %s", tip, repo, strings.TrimSpace(mb.Stderr))
	}
	return ChangeBetween(repo, strings.TrimSpace(mb.Stdout), tip)
}

// ChangeBetween is the change tip makes over base.
func ChangeBetween(repo, base, tip string) (Change, error) {
	c := Change{Tip: strings.TrimSpace(Run(repo, "rev-parse", "--verify", "--quiet", tip+"^{commit}").Stdout), Base: base}
	d := RunTimeout(repo, 30*time.Second, "--no-optional-locks", "-c", "core.quotePath=false", "diff", "--no-renames", "--no-color", "--no-ext-diff",
		"--src-prefix=a/", "--dst-prefix=b/", c.Base, c.Tip)
	if d.RC != 0 || c.Tip == "" {
		return Change{}, fmt.Errorf("git diff %s in %s: %s", tip, repo, strings.TrimSpace(d.Stderr))
	}
	if d.Stdout == "" {
		return c, nil
	}
	id, err := patchID(repo, d.Stdout)
	if err != nil {
		return Change{}, err
	}
	c.ID, c.Files = id, parseDiff(d.Stdout)
	return c, nil
}

// Commit is one commit of a range, by its sha and subject; Merge whether it has more than one parent.
type Commit struct {
	SHA, Subject string
	Merge        bool
}

// Commits are the commits base..tip, oldest first: those on tip's first-parent line, or with all every one a merge brings in.
func Commits(repo, base, tip string, all bool) ([]Commit, error) {
	line := "--first-parent"
	if all {
		line = "--topo-order"
	}
	r := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "log", line, "--reverse", "--format=%H%x1f%P%x1f%s", base+".."+tip)
	if r.RC != 0 {
		return nil, fmt.Errorf("git log %s..%s in %s: %s", short(base), short(tip), repo, strings.TrimSpace(r.Stderr))
	}
	var out []Commit
	for _, l := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		if f := strings.SplitN(l, "\x1f", 3); len(f) == 3 {
			out = append(out, Commit{SHA: f[0], Subject: f[2], Merge: len(strings.Fields(f[1])) > 1})
		}
	}
	return out, nil
}

// FullRef is Ref by its whole name, which no tag or other ref of the same short name can stand in for; "" when there is none.
func (b Base) FullRef() string {
	if b.Ref() == "" {
		return ""
	}
	return b.full(b.Ref())
}

func short(sha string) string { return sha[:min(len(sha), 12)] }

// patchID is git patch-id --verbatim of the diff.
func patchID(repo, diff string) (string, error) {
	out, err := PatchID(diff, "--verbatim")
	if err != nil {
		return "", fmt.Errorf("in %s: %w", repo, err)
	}
	id, _, _ := strings.Cut(strings.TrimSpace(out), " ")
	return id, nil
}

// parseDiff is the files of a git diff, each with its status, counts and + and - lines.
func parseDiff(diff string) []ChangedFile {
	var out []ChangedFile
	var f *ChangedFile
	inHunk := false
	for _, l := range strings.Split(diff, "\n") {
		if rest, ok := strings.CutPrefix(l, "diff --git "); ok {
			out = append(out, ChangedFile{Path: headerPath(rest), Status: 'M'})
			f, inHunk = &out[len(out)-1], false
			continue
		}
		switch {
		case f == nil:
		case !inHunk && strings.HasPrefix(l, "new file mode"):
			f.Status = 'A'
		case !inHunk && strings.HasPrefix(l, "deleted file mode"):
			f.Status = 'D'
		case !inHunk && strings.HasPrefix(l, "index "):
			_, after, _ := strings.Cut(strings.TrimPrefix(l, "index "), "..")
			f.blob, _, _ = strings.Cut(after, " ")
		case !inHunk && (strings.HasPrefix(l, "Binary files ") || l == "GIT binary patch"):
			f.Binary = true
		case strings.HasPrefix(l, "@@"):
			inHunk = true
		case inHunk && strings.HasPrefix(l, "+"):
			f.Added++
			f.lines = append(f.lines, l)
		case inHunk && strings.HasPrefix(l, "-"):
			f.Removed++
			f.lines = append(f.lines, l)
		}
	}
	return out
}

// headerPath is the path of a "diff --git a/<p> b/<p>" header, whose two halves are the same path without renames.
func headerPath(rest string) string {
	rest = strings.ReplaceAll(rest, `"`, "")
	if len(rest) < 5 {
		return rest
	}
	return strings.TrimPrefix(rest[:(len(rest)-5)/2+2], "a/")
}

// Since is what c changes over old, an earlier version of the same work, as files: each file whose + and - lines differ between the two,
// counted as the lines one has and the other does not. A file of both is an edit (M) unless c deletes it; a file of old alone is put back
// as it was before old (M for an edit old made, else D for a file old added, A for one it deleted). A rebase that moves no line of the
// work changes nothing here, while a moved base under it may.
func (c Change) Since(old Change) []ChangedFile {
	before := map[string]ChangedFile{}
	for _, f := range old.Files {
		before[f.Path] = f
	}
	var out []ChangedFile
	for _, f := range c.Files {
		o, had := before[f.Path]
		delete(before, f.Path)
		switch {
		case !had:
			out = append(out, f)
		case o.Binary || f.Binary:
			if o.blob != f.blob || o.Status != f.Status {
				out = append(out, ChangedFile{Path: f.Path, Status: editOr(f.Status), Binary: true})
			}
		default:
			added, removed := apart(o.lines, f.lines)
			if added+removed > 0 || o.Status != f.Status && f.Status == 'D' {
				out = append(out, ChangedFile{Path: f.Path, Status: editOr(f.Status), Added: added, Removed: removed})
			}
		}
	}
	for _, o := range old.Files {
		if _, left := before[o.Path]; !left {
			continue
		}
		back := ChangedFile{Path: o.Path, Status: 'M', Added: o.Removed, Removed: o.Added, Binary: o.Binary}
		switch o.Status {
		case 'A':
			back.Status = 'D'
		case 'D':
			back.Status = 'A'
		}
		out = append(out, back)
	}
	return out
}

// RebaseOf is whether c is old cleanly rebased onto c's base: git merge-tree of old's tip and c's base merges with no conflict into c's
// tip's tree, old's content plus main's and nothing else. So a base that already holds part of old, landed by another path, keeps it.
func (c Change) RebaseOf(repo string, old Change) bool {
	if c.ID == "" || c.Base == "" || old.Tip == "" {
		return false
	}
	m := RunTimeout(repo, 30*time.Second, "--no-optional-locks", "merge-tree", "--write-tree", "--no-messages", old.Tip, c.Base)
	tree, _, _ := strings.Cut(m.Stdout, "\n")
	return m.RC == 0 && tree != "" && tree == strings.TrimSpace(Run(repo, "rev-parse", "--verify", "--quiet", c.Tip+"^{tree}").Stdout)
}

// KeptFrom is whether c is old rebased with none of its own lines changed: cleanly (RebaseOf), or with a conflict fix that only brings in,
// or keeps its own line over, what main changed between their bases (KeepsBesides); false when main's change cannot be read.
func (c Change) KeptFrom(repo string, old Change) bool {
	if c.RebaseOf(repo, old) {
		return true
	}
	if old.Base == "" || c.Base == "" || old.Base == c.Base {
		return false
	}
	main, err := ChangeBetween(repo, old.Base, c.Base)
	return err == nil && c.KeepsBesides(old, main)
}

// KeepsBesides is whether c is old rebased onto a moved base, its own lines as they were but for lines main, the change between the two
// bases, added or removed. Each + or - line c has and old not is, by its text without the sign, a line main added; each old has and c not,
// one main removed; each of main's lines taken once by the change's + lines and once by its - lines, from the same file first, and from
// another only when it has a letter or digit. The lines both share keep their order. So a conflict fix that brings in main's line, or
// keeps its own over main's, holds; a line main did not touch, a reorder, a binary file that differs, a file one deletes or a file of c's
// own with no line does not.
func (c Change) KeepsBesides(old, main Change) bool {
	if c.ID == "" {
		return false
	}
	added, removed := linePool{}, linePool{}
	for _, f := range main.Files {
		for _, l := range f.lines {
			to := added
			if l[0] == '-' {
				to = removed
			}
			to.put('+', l[1:], f.Path)
			to.put('-', l[1:], f.Path)
		}
	}
	before := map[string]ChangedFile{}
	for _, f := range old.Files {
		before[f.Path] = f
	}
	for _, f := range c.Files {
		o, had := before[f.Path]
		delete(before, f.Path)
		switch {
		case f.Binary || o.Binary || (f.Status == 'D') != (had && o.Status == 'D'):
			if !had || o.Binary != f.Binary || o.blob != f.blob || o.Status != f.Status {
				return false
			}
		case !had && (f.Status != 'M' || len(f.lines) == 0):
			return false
		default:
			inC, inOld := onlyIn(o.lines, f.lines), onlyIn(f.lines, o.lines)
			if !added.take(inC, f.Path) || !removed.take(inOld, f.Path) || !slices.Equal(without(f.lines, inC), without(o.lines, inOld)) {
				return false
			}
		}
	}
	for _, o := range old.Files {
		if _, left := before[o.Path]; left && (o.Binary || o.Status != 'M' || !removed.take(o.lines, o.Path)) {
			return false
		}
	}
	return true
}

// linePool is main's lines by the sign of the change's line that may take one, its text and the file it is in: how many are left.
type linePool map[byte]map[string]map[string]int

func (p linePool) put(sign byte, text, path string) {
	if p[sign] == nil {
		p[sign] = map[string]map[string]int{}
	}
	if p[sign][text] == nil {
		p[sign][text] = map[string]int{}
	}
	p[sign][text][path]++
}

// take takes a line of the pool for each of lines, in path: from path first, else from another file when the text is more than
// punctuation and space; false when one is missing.
func (p linePool) take(lines []string, path string) bool {
	for _, l := range lines {
		in := p[l[0]][l[1:]]
		switch {
		case in[path] > 0:
			in[path]--
		case !strings.ContainsFunc(l[1:], func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }):
			return false
		default:
			found := false
			for other, n := range in {
				if n > 0 {
					in[other]--
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// onlyIn is the lines of b not in a, each counted as often as b has it more than a: its last such occurrences.
func onlyIn(a, b []string) []string {
	n := map[string]int{}
	for _, l := range a {
		n[l]++
	}
	var out []string
	for _, l := range b {
		if n[l] > 0 {
			n[l]--
		} else {
			out = append(out, l)
		}
	}
	return out
}

// without is lines with drop's lines taken out, each as often as drop has it, from the end as onlyIn picks them.
func without(lines, drop []string) []string {
	n := map[string]int{}
	for _, l := range drop {
		n[l]++
	}
	out := make([]string, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		if n[lines[i]] > 0 {
			n[lines[i]]--
			continue
		}
		out = append(out, lines[i])
	}
	slices.Reverse(out)
	return out
}

func editOr(status byte) byte {
	if status == 'D' {
		return 'D'
	}
	return 'M'
}

// apart is how many lines of b are not in a, and of a not in b, each line counted as often as it appears.
func apart(a, b []string) (inB, inA int) {
	n := map[string]int{}
	for _, l := range a {
		n[l]++
	}
	for _, l := range b {
		n[l]--
	}
	for _, v := range n {
		if v > 0 {
			inA += v
		} else {
			inB -= v
		}
	}
	return inB, inA
}
