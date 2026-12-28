package compose

import (
	"context"
	"strings"

	"github.com/handline/handline/go/internal/workhook"
	"github.com/handline/handline/go/kit/gitrun"
)

// hookWorktree is lifecycle.Launcher.HookWorktree for this machine: the hooks written for the hl the session runs, then given to its
// worktree when it is a linked one.
func hookWorktree(home string) func(cwd, hl string) error {
	return func(cwd, hl string) error {
		if hl == "" || cwd == "" {
			return nil
		}
		if err := workhook.WriteHooks(home, hl); err != nil {
			return err
		}
		git := func(args ...string) (string, error) {
			out, err := gitrun.Command(context.Background(), args...).CombinedOutput()
			return strings.TrimSpace(string(out)), err
		}
		return workhook.HookUp(git, cwd, workhook.HooksDir(home))
	}
}
