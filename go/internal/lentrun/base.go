package lentrun

import (
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// originHead is the ref origin's HEAD is kept in.
const originHead = "refs/remotes/origin/HEAD"

// Base is the branch the caller's repo merges into, as its refs name it now: a run on a lent Mac compares to the same main and
// origin/main it would here.
type Base struct {
	Refs       map[string]string // refs/heads/<branch> and refs/remotes/origin/<branch>, each to its commit, "" where the repo has none
	OriginHead string            // the ref origin/HEAD names, "" when it names none
}

// BaseOf is the Base of the repo the worktree at top is in.
func BaseOf(top string) Base {
	branch := gitrun.DefaultBranch(top)
	b := Base{Refs: map[string]string{}}
	for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/origin/" + branch} {
		b.Refs[ref], _ = git(top, nil, nil, "rev-parse", "-q", "--verify", ref+"^{commit}")
	}
	if head, _ := git(top, nil, nil, "symbolic-ref", "-q", originHead); strings.HasPrefix(head, "refs/remotes/origin/") {
		b.OriginHead = head // one naming a ref outside origin is not sent: SetBase would refuse it
	}
	return b
}

// Commits is the commits b names, each once.
func (b Base) Commits() []string {
	var out []string
	for _, sha := range b.Refs {
		if sha != "" && !slices.Contains(out, sha) {
			out = append(out, sha)
		}
	}
	return out
}

// baseRef is whether ref is one a Base may set: a branch or a branch of origin, by a name git takes.
func baseRef(ref string) bool {
	if !strings.HasPrefix(ref, "refs/heads/") && !strings.HasPrefix(ref, "refs/remotes/origin/") || ref == originHead {
		return false
	}
	_, err := git(".", nil, nil, "check-ref-format", ref)
	return err == nil
}

// objectID is whether s is a full commit id, SHA-1 or SHA-256, and nothing else git would read as a revision or an option.
func objectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	return strings.Trim(s, "0123456789abcdef") == ""
}

// SetBase makes the clone at dir name b's refs as the caller's repo does, each set, moved or removed, origin/HEAD as well. The clone's
// HEAD is detached (Checkout), so no ref moved here is one checked out.
func SetBase(dir string, b Base) error {
	for ref, sha := range b.Refs {
		if !baseRef(ref) {
			return fmt.Errorf("%s is not a branch a run's base names", ref)
		}
		if sha != "" && !objectID(sha) {
			return fmt.Errorf("%s is not a commit id", sha)
		}
		args := []string{"update-ref", ref, sha}
		if sha == "" {
			args = []string{"update-ref", "-d", ref}
		}
		if _, err := git(dir, nil, nil, args...); err != nil {
			return err
		}
	}
	if b.OriginHead == "" {
		if _, err := git(dir, nil, nil, "symbolic-ref", "-q", originHead); err != nil {
			return nil // none to remove
		}
		_, err := git(dir, nil, nil, "symbolic-ref", "--delete", originHead)
		return err
	}
	if !baseRef(b.OriginHead) || !strings.HasPrefix(b.OriginHead, "refs/remotes/origin/") {
		return fmt.Errorf("%s is not a branch of origin", b.OriginHead)
	}
	_, err := git(dir, nil, nil, "symbolic-ref", originHead, b.OriginHead)
	return err
}

// Identity is the email the worktree at top commits as, "" when none is set: the one fact of the caller a run on a lent Mac is sent
// besides its base, so a check there judges commits by the caller's account, not the lent Mac's.
func Identity(top string) string {
	email, _ := git(top, nil, nil, "config", "user.email")
	return email
}
