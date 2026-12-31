package gitrun

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// ScratchCommit makes a commit over base using a temporary index; the source index, branch and worktree are unchanged.
// A nil paths slice takes every change, while a non-nil slice takes only those literal paths.
func ScratchCommit(ctx context.Context, folder, base, message string, paths, environ []string) (string, error) {
	index, err := os.CreateTemp("", "handline-index-")
	if err != nil {
		return "", err
	}
	if err := index.Close(); err != nil {
		_ = os.Remove(index.Name())
		return "", err
	}
	defer os.Remove(index.Name())
	if environ == nil {
		environ = append(os.Environ(), NoPrompts([]string{"https", "ssh", "git", "file"})...)
	}
	env := append(environ, "GIT_INDEX_FILE="+index.Name(), "LC_ALL=C")
	run := func(input string, args ...string) (string, error) {
		cmd := Command(ctx, args...)
		cmd.Dir, cmd.Env = folder, env
		if input != "" {
			cmd.Stdin = strings.NewReader(input)
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git snapshot %s: %w", args[0], err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := run("", "read-tree", base); err != nil {
		return "", err
	}
	if paths == nil {
		if _, err := run("", "add", "-A"); err != nil {
			return "", err
		}
	} else if len(paths) != 0 {
		if _, err := run(strings.Join(paths, "\x00")+"\x00", "--literal-pathspecs", "add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return "", err
		}
	}
	tree, err := run("", "write-tree")
	if err != nil {
		return "", err
	}
	if paths != nil {
		baseTree, err := run("", "rev-parse", "--verify", base+"^{tree}")
		if err != nil {
			return "", err
		}
		if tree == baseTree {
			return "", nil
		}
	}
	env = append(env, "GIT_AUTHOR_NAME=handline", "GIT_COMMITTER_NAME=handline", "GIT_AUTHOR_EMAIL=handline@localhost", "GIT_COMMITTER_EMAIL=handline@localhost")
	return run("", "commit-tree", tree, "-p", base, "-m", message)
}
