package landok

import (
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
)

// adapted is why ch is old rebased onto a moved base with its own lines changed only to fit main; "" and false when it is not. The
// residual, what ch's tip holds beyond git merge-tree of old's tip onto ch's base, must be made of these kinds alone: a conflict block
// resolved to main's side, the OK'd side, both, or a union of their lines (fitter.conflictFits); a hunk that changes only whitespace,
// makes main's own substitutions, or, beside a moved file, changes only digits in a file main changed (fitter.hunkFits); a file moved
// with its content as it was; a generated file (linguist-generated in main's attributes at ch's base). Lines in test files pass only
// when every other line does. Anything else is a change of the agent's own, which the OK was not given for.
func adapted(repo string, old, ch gitrun.Change) (string, bool) {
	if ch.ID == "" || ch.Tip == "" || old.Tip == "" || old.Base == "" || ch.Base == "" || old.Base == ch.Base || !ancestor(repo, old.Base, ch.Base) {
		return "", false
	}
	tree, conflicted, ok := mergeTree(repo, old.Tip, ch.Base)
	if !ok {
		return "", false
	}
	entries, ok := rawDiff(repo, tree, ch.Tip)
	if !ok || len(entries) == 0 {
		return "", false
	}
	hunks, ok1 := diffHunks(repo, tree, ch.Tip)
	main, ok2 := diffHunks(repo, old.Base, ch.Base)
	generated, ok3 := generatedAt(repo, ch.Base, entries)
	if !ok1 || !ok2 || !ok3 {
		return "", false
	}
	moved := movedAsItWas(entries)
	f := &fitter{main: main, renumber: len(moved) > 0}
	var kinds []string
	tests := false
	for _, e := range entries {
		var got []string
		ok := true
		switch {
		case db.TestPath(e.path):
			tests = true
			continue
		case generated[e.path]:
			got = []string{"generated files"}
		case moved[e.path]:
			got = []string{"a file moved as it was"}
		case e.status != 'M' || e.from == e.to:
			ok = false
		case conflicted[e.path]:
			merged, ok1 := blob(repo, e.from)
			tip, ok2 := blob(repo, e.to)
			got, ok = f.conflictFits(e.path, merged, tip)
			ok = ok && ok1 && ok2
		case len(hunks[e.path]) == 0:
			ok = false
		default:
			for _, h := range hunks[e.path] {
				k, fits := f.hunkFits(e.path, h)
				got, ok = append(got, k...), ok && fits
			}
		}
		if !ok {
			return "", false
		}
		kinds = addKinds(kinds, got...)
	}
	if tests {
		kinds = addKinds(kinds, "test files")
	}
	if len(kinds) == 0 {
		return "", false
	}
	return strings.Join(kinds, ", "), true
}

func addKinds(kinds []string, more ...string) []string {
	for _, k := range more {
		if k != "" && !slices.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// mergeTree is git merge-tree of ours onto base: the tree it writes, conflict markers in it where it could not merge, and the paths of
// its conflicts.
func mergeTree(repo, ours, base string) (string, map[string]bool, bool) {
	m := gitrun.RunTimeout(repo, 30*time.Second, "--no-optional-locks", "-c", "merge.conflictStyle=merge", "merge-tree", "--write-tree",
		"-z", "--name-only", "--no-messages", ours, base)
	lines := strings.Split(m.Stdout, "\x00")
	if m.RC != 0 && m.RC != 1 || lines[0] == "" {
		return "", nil, false
	}
	conflicted := map[string]bool{}
	for _, p := range lines[1:] {
		if p == "" {
			break
		}
		conflicted[p] = true
	}
	return lines[0], conflicted, true
}

// entry is one file of a git diff --raw: its status and the blobs it goes from and to.
type entry struct {
	path     string
	status   byte
	from, to string
}

func rawDiff(repo, from, to string) ([]entry, bool) {
	r := gitrun.RunTimeout(repo, 30*time.Second, "--no-optional-locks", "diff", "--raw", "-z", "--no-renames", "--no-abbrev", from, to)
	if r.RC != 0 {
		return nil, false
	}
	parts := strings.Split(strings.TrimSuffix(r.Stdout, "\x00"), "\x00")
	var out []entry
	for i := 0; i+1 < len(parts); i += 2 {
		f := strings.Fields(parts[i])
		if len(f) != 5 || f[4] == "" {
			return nil, false
		}
		out = append(out, entry{path: parts[i+1], status: f[4][0], from: f[2], to: f[3]})
	}
	return out, true
}

// diffHunks is git diff -U0 from..to: each file's hunks, by path.
func diffHunks(repo, from, to string) (map[string][]hunk, bool) {
	r := gitrun.RunTimeout(repo, 30*time.Second, "--no-optional-locks", "-c", "core.quotePath=false", "diff", "-U0", "--no-renames", "--no-color",
		"--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", from, to)
	if r.RC != 0 {
		return nil, false
	}
	out := map[string][]hunk{}
	path, inHunk := "", false
	var h *hunk
	for _, l := range strings.Split(r.Stdout, "\n") {
		if rest, ok := strings.CutPrefix(l, "diff --git "); ok {
			path, inHunk, h = "", false, nil
			if len(rest) >= 5 {
				path = rest[2 : 2+(len(rest)-5)/2]
			}
			continue
		}
		switch {
		case strings.HasPrefix(l, "@@"):
			out[path] = append(out[path], hunk{})
			h, inHunk = &out[path][len(out[path])-1], true
		case !inHunk:
		case strings.HasPrefix(l, "-"):
			h.minus = append(h.minus, l[1:])
		case strings.HasPrefix(l, "+"):
			h.plus = append(h.plus, l[1:])
		}
	}
	return out, true
}

// generatedAt is which of entries' files the attributes main holds at base mark linguist-generated: never the change's own, nor a
// person's global attributes file.
func generatedAt(repo, base string, entries []entry) (map[string]bool, bool) {
	args := []string{"--no-optional-locks", "-c", "core.attributesFile=/dev/null", "check-attr", "-z", "--source", base, "linguist-generated", "--"}
	for _, e := range entries {
		args = append(args, e.path)
	}
	r := gitrun.RunTimeout(repo, 20*time.Second, args...)
	if r.RC != 0 {
		return nil, false
	}
	out := map[string]bool{}
	parts := strings.Split(r.Stdout, "\x00")
	for i := 0; i+2 < len(parts); i += 3 {
		if parts[i+2] == "set" || parts[i+2] == "true" {
			out[parts[i]] = true
		}
	}
	return out, true
}

// movedAsItWas is the files of entries deleted from one path and added at another with the same content, both paths.
func movedAsItWas(entries []entry) map[string]bool {
	added := map[string][]string{}
	for _, e := range entries {
		if e.status == 'A' {
			added[e.to] = append(added[e.to], e.path)
		}
	}
	out := map[string]bool{}
	for _, e := range entries {
		if to := added[e.from]; e.status == 'D' && len(to) > 0 {
			out[e.path], out[to[0]] = true, true
			added[e.from] = to[1:]
		}
	}
	return out
}

func blob(repo, sha string) (string, bool) {
	r := gitrun.RunTimeout(repo, 20*time.Second, "--no-optional-locks", "cat-file", "blob", sha)
	return r.Stdout, r.RC == 0
}
