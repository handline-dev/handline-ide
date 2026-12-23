package projectdir

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// Unpushed is how many local branches of folder's repo are only here: the tip of each is looked for among what origin held when it
// was last fetched, and a branch whose tip is on none of its refs (no counterpart there, or commits it lacks) counts. A branch an agent
// works in a worktree counts like any other: it is work that exists nowhere else until it is pushed. It reads the refs and runs no
// network call. read is false when git could not say; a folder that is no repo reads 0, one git cannot enter (gone, not owned) is not read.
func Unpushed(ctx context.Context, folder string) (n int, read bool) {
	heads, err := gitrun.Command(ctx, "-C", folder, "for-each-ref", "--format=%(objectname)", "refs/heads").Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 128 && ctx.Err() == nil && strings.Contains(string(exit.Stderr), "not a git repository") {
		return 0, true
	}
	if err != nil {
		return 0, false
	}
	// Nothing of origin was ever fetched: every branch is only here, and no walk of the whole history is needed to say so.
	if remotes, err := gitrun.Command(ctx, "-C", folder, "for-each-ref", "--count=1", "--format=x", "refs/remotes/origin").Output(); err != nil {
		return 0, false
	} else if len(strings.TrimSpace(string(remotes))) == 0 {
		return len(strings.Fields(string(heads))), true
	}
	// The commits some branch reaches that no ref of origin does: a branch's tip is among them exactly when it is only here.
	ahead, err := gitrun.Command(ctx, "-C", folder, "rev-list", "--branches", "--not", "--remotes=origin").Output()
	if err != nil {
		return 0, false
	}
	only := map[string]bool{}
	for _, c := range strings.Fields(string(ahead)) {
		only[c] = true
	}
	for _, tip := range strings.Fields(string(heads)) {
		if only[tip] {
			n++
		}
	}
	return n, true
}

// UnpushedOf is Unpushed of each folder, by folder, read within 5 seconds in all: a folder not read is left out, so whoever keeps them
// keeps what it had for it.
func UnpushedOf(folders []string) map[string]int { return readFolders(folders, Unpushed) }
