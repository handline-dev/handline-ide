package gitrun

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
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

// Change is a task's change as its repo holds it: Tip the commit it ends at, Base the merge base of Tip and the default branch, ID the
// patch-id of Base..Tip (git patch-id --verbatim: whitespace and context lines count, line numbers do not, so a rebase that edits a line
// beside a hunk gives a new id; Since tells whether its own lines moved) and Files what it changes. The zero
// Change is none.
type Change struct {
	Tip, Base, ID string
	Files         []ChangedFile
}

// TaskChange is the change of task tid not landed yet: up to the head of the newest local branch that holds the task's newest commit
// not on the default branch's Ref (a commit naming the task, Names); none when there is no such commit.
func TaskChange(repo string, tid int64) (Change, error) {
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
	tip := newest
	for _, l := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		if sha, ref, ok := strings.Cut(l, " "); ok && r.RC == 0 && ref != "refs/heads/"+b.Branch { // the local default branch is not the work
			tip = sha
			break
		}
	}
	return ChangeAt(repo, tip)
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "patch-id", "--verbatim")
	cmd.Dir, cmd.Stdin = repo, strings.NewReader(diff)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git patch-id in %s: %v %s", repo, err, strings.TrimSpace(errb.String()))
	}
	id, _, _ := strings.Cut(strings.TrimSpace(out.String()), " ")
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

// Keeps is whether c is old with only its context moved, as a rebase leaves it: the same files, each with the same status and the same +
// and - lines in the same order (a binary file the same blob). Moving or reordering one of its own lines is no keep.
func (c Change) Keeps(old Change) bool {
	if c.ID == "" || len(c.Files) != len(old.Files) {
		return false
	}
	before := map[string]ChangedFile{}
	for _, f := range old.Files {
		before[f.Path] = f
	}
	for _, f := range c.Files {
		o, had := before[f.Path]
		if !had || o.Status != f.Status || o.Binary != f.Binary || o.blob != f.blob && f.Binary || !slices.Equal(o.lines, f.lines) {
			return false
		}
	}
	return true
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
