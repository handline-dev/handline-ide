package workhook

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// HooksDir is the hooks folder of every linked worktree an agent works in under home.
func HooksDir(home string) string { return filepath.Join(home, "runner-hooks") }

// hookNames are the hooks the runner's folder holds: core.hooksPath takes the place of the project's own, so each runs the project's
// first. A hook git runs on every ref or index write is left out, as running it would cost each of those a shell.
var hookNames = []string{"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit", "pre-merge-commit", "prepare-commit-msg",
	"commit-msg", "post-commit", "pre-rebase", "post-checkout", "post-merge", "pre-push", "post-rewrite", "pre-auto-gc",
	"push-to-checkout", "sendemail-validate"}

// hookScript runs the project's own hook of its name (its hooks folder read without the worktree's own config, which points here),
// and after a commit tells the daemon or runner it works for, which keeps a copy of the commit. Telling never fails the commit.
const hookScript = `#!/bin/sh
name=$(basename "$0")
d=$(git config --local --get core.hooksPath || git config --global --get core.hooksPath || git config --system --get core.hooksPath)
case $d in
'') d="$(git rev-parse --git-common-dir)/hooks" ;;
"~/"*) d="$HOME/${d#"~/"}" ;;
/*) ;;
*) d="$(git rev-parse --show-toplevel)/$d" ;;
esac
rc=0
if [ -x "$d/$name" ] && ! [ "$d/$name" -ef "$0" ]; then
	"$d/$name" "$@"
	rc=$?
fi
case $name in post-commit|post-rewrite|post-merge)
	%s hook git-commit </dev/null >/dev/null 2>&1 ;;
esac
exit $rc
`

// WriteHooks writes the hooks folder, calling hl at hl; each hook is executable before it is in place.
func WriteHooks(home, hl string) error {
	dir := HooksDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	script := []byte(fmt.Sprintf(hookScript, ShellQuote(hl)))
	for _, name := range hookNames {
		tmp, err := os.CreateTemp(dir, "."+name+"-")
		if err != nil {
			return err
		}
		_, werr := tmp.Write(script)
		cerr := tmp.Close()
		if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), 0o755)); err != nil {
			os.Remove(tmp.Name())
			return err
		}
		if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
			os.Remove(tmp.Name())
			return err
		}
	}
	return nil
}

// ShellQuote is s as one word of a shell command.
func ShellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// HookUp gives the linked worktree folder the hooks in hooks, so each commit there is told to the daemon or runner: by the worktree's own config
// (extensions.worktreeConfig), never the project's main checkout, where a person's own commits are theirs to push. A folder that is no
// git checkout is left as it is. git runs a git command and returns what it said.
func HookUp(git func(args ...string) (string, error), folder, hooks string) error {
	gitDir, err := git("-C", folder, "rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return nil
	}
	common, err := git("-C", folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || gitDir == common {
		return nil
	}
	if out, err := git("-C", folder, "config", "extensions.worktreeConfig", "true"); err != nil {
		return fmt.Errorf("git config extensions.worktreeConfig: %w: %s", err, out)
	}
	if out, err := git("-C", folder, "config", "--worktree", "core.hooksPath", hooks); err != nil {
		return fmt.Errorf("git config core.hooksPath: %w: %s", err, out)
	}
	return nil
}
