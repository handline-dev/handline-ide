package worktreeprune

import (
	"regexp"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
)

// Landings is what the task board knows of branches that landed under other commits: the lander folds a branch's commits into new
// ones, so git cherry cannot see that it landed. A folder's HEAD counts as landed when it is the tip a discarded task recorded, or is that
// tip of a done task, or lies below it, when the done's evidence names a commit on the default branch (the landing): the work under a
// recorded tip landed with it, whatever the lander made of its commits.
type Landings struct {
	tips map[string][]team.ClosedTip
	// landed memoizes whether a done task's evidence names a commit on the base, by base and task.
	landed map[landedKey]bool
}

type landedKey struct {
	base string
	task int64
}

// LoadLandings reads the tips closed tasks recorded.
func LoadLandings(q db.Q) (*Landings, error) {
	tips, err := team.ClosedTaskTips(q)
	if err != nil {
		return nil, err
	}
	return &Landings{tips: tips, landed: map[landedKey]bool{}}, nil
}

// tipsPerCall is how many tips one git call is given, as a command line has a limit.
const tipsPerCall = 500

// Has is whether the work at head landed on base, as a task recorded it; false for a nil Landings.
func (l *Landings) Has(base gitrun.Base, path, head string) bool {
	if l == nil || head == "" {
		return false
	}
	for _, c := range l.tips[head] {
		if !c.Done {
			return true
		}
	}
	var done []string
	for tip, cs := range l.tips {
		for _, c := range cs {
			if c.Done {
				done = append(done, tip)
				break
			}
		}
	}
	if !below(path, head, done) {
		return false
	}
	for _, tip := range done {
		if !gitrun.IsAncestor(path, head, tip) {
			continue
		}
		for _, c := range l.tips[tip] {
			if c.Done && l.landedOn(base, path, c) {
				return true
			}
		}
	}
	return false
}

// below is whether head is one of tips or lies below one, a tip the clone does not have left out.
func below(path, head string, tips []string) bool {
	for len(tips) > 0 {
		n := min(len(tips), tipsPerCall)
		args := append([]string{"rev-list", "--ignore-missing", "-n1", head, "--not"}, tips[:n]...)
		if r := gitrun.Run(path, args...); r.RC == 0 && strings.TrimSpace(r.Stdout) == "" {
			return true
		}
		tips = tips[n:]
	}
	return false
}

var shaWord = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)

// landedOn is whether done task c's evidence names a commit that base has.
func (l *Landings) landedOn(base gitrun.Base, path string, c team.ClosedTip) bool {
	key := landedKey{base.FullRef(), c.Task}
	if ok, known := l.landed[key]; known {
		return ok
	}
	ok := false
	if key.base != "" {
		for _, sha := range shaWord.FindAllString(c.Evidence, -1) {
			if on, _ := base.Reaches(path, sha); on {
				ok = true
				break
			}
		}
	}
	l.landed[key] = ok
	return ok
}

func headOf(path string) string {
	r := gitrun.Run(path, "rev-parse", "HEAD")
	if r.RC != 0 {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}
