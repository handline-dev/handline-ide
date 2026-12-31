package taskwrites

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// landNoteFiles is how many of a change's files a landNote lists by name.
const landNoteFiles = 15

// noteSha is a word of a note that may be a commit: 7 to 40 hex digits; one counts when it has a letter and a digit, so a number or a word like "defaced" is not one.
var noteSha = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)

// landNote is what the land_by agent is told of task tid's change as the daemon read it at the handoff, after the note: its branch, tip,
// commits, files and lines; a line for each sha the note names that is neither the tip nor one of its commits; or that no change was found, so it
// asks the author rather than guesses. "" when the repo was not read.
func landNote(s screenRead, tid int64, note string) string {
	if !s.read {
		return ""
	}
	if s.unread {
		return "\n\nThe daemon could not read this change: " + strings.TrimPrefix(s.why, "its change could not be read: ") + ". Ask its author which branch and tip to land."
	}
	ch := s.change
	switch {
	case ch.ID == "" && ch.Tip != "":
		return fmt.Sprintf("\n\nThe daemon read %s: its commits of T%d up to %s change nothing over the default branch. Ask its author which branch and tip to land.", s.found.what(), tid, ch.Tip)
	case ch.ID == "":
		return fmt.Sprintf("\n\nThe daemon read %s: it holds no commits of T%d off the default branch. Ask its author which branch and tip to land.", s.found.what(), tid)
	}
	added, removed := 0, 0
	for _, f := range ch.Files {
		added, removed = added+f.Added, removed+f.Removed
	}
	branch := ch.Branch
	if branch == "" {
		branch = "none but the default"
	}
	commits, land := "", ch.Tip
	if s.picks > 0 {
		commits = fmt.Sprintf("%d commits", s.picks)
		if s.picks == 1 {
			commits = "1 commit"
		}
		land = fmt.Sprintf("%s..%s (%s)", ch.Base[:min(len(ch.Base), 12)], ch.Tip, commits)
		commits += ", "
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nThe change the daemon read: branch %s, tip %s, %s%d files, +%d -%d", branch, ch.Tip, commits, len(ch.Files), added, removed)
	for i, f := range ch.Files {
		if i == landNoteFiles {
			fmt.Fprintf(&b, "\n  and %d more", len(ch.Files)-i)
			break
		}
		if f.Binary {
			fmt.Fprintf(&b, "\n  %c %s (binary)", f.Status, f.Path)
		} else {
			fmt.Fprintf(&b, "\n  %c %s +%d -%d", f.Status, f.Path, f.Added, f.Removed)
		}
	}
	if gitrun.PlainBranch(ch.Branch) && s.found.dir != "" {
		result := gitrun.Run(s.found.dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+ch.Branch+"^{commit}")
		branchTip := strings.TrimSpace(result.Stdout)
		if result.RC == 0 && branchTip != "" && branchTip != ch.Tip {
			where := "not at this tip"
			if gitrun.IsAncestor(s.found.dir, ch.Tip, branchTip) {
				where = "past this task's last commit"
			}
			fmt.Fprintf(&b, "\nBranch %s is at %s, %s: land %s by its commits, not the branch.", ch.Branch, branchTip, where, land)
		}
	}
	if s.commits == nil {
		return b.String() // its commits could not be listed: no sha the note names is judged
	}
	for _, w := range strayShas(note, s) {
		what := "is not its tip or one of its commits"
		if strings.HasPrefix(ch.ID, w) {
			what = "is its content id, not a commit"
		}
		fmt.Fprintf(&b, "\nThe note names %s, which %s: land %s.", w, what, land)
	}
	return b.String()
}

// strayShas are the shas note names, once each, that are neither the change's tip, one of its commits nor its base.
func strayShas(note string, s screenRead) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range noteSha.FindAllString(note, -1) {
		if seen[w] || !strings.ContainsAny(w, "abcdef") || !strings.ContainsAny(w, "0123456789") {
			continue
		}
		seen[w] = true
		ok := strings.HasPrefix(s.change.Tip, w) || strings.HasPrefix(s.change.Base, w)
		for _, c := range s.commits {
			ok = ok || strings.HasPrefix(c, w)
		}
		if !ok {
			out = append(out, w)
		}
	}
	return out
}
