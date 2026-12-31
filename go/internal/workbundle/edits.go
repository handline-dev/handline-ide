package workbundle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// MaxUntrackedEdit is the largest new file an optional move snapshot carries.
const MaxUntrackedEdit = 10 << 20

// EditSnapshot is an optional commit over the copied head and the paths excluded from it.
type EditSnapshot struct {
	SHA     string
	Skipped []string
}

// CaptureEdits makes a private snapshot without changing the source index, worktree or branch.
func CaptureEdits(ctx context.Context, folder, head string, task, claim int64) (EditSnapshot, error) {
	var out EditSnapshot
	if !ObjectName(head) {
		return out, errors.New("the copied commit is not known")
	}
	run := func(args ...string) ([]byte, error) {
		cmd := gitrun.Command(ctx, args...)
		cmd.Dir = folder
		cmd.Env = append(os.Environ(), append(gitrun.NoPrompts([]string{"https", "ssh", "git", "file"}), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")...)
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("git snapshot %s: %w", args[0], err)
		}
		return out, nil
	}
	current, err := run("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || strings.TrimSpace(string(current)) != head {
		return out, errors.New("the source HEAD changed")
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		path, err := run("rev-parse", "--path-format=absolute", "--git-path", name)
		if err != nil {
			return out, err
		}
		if _, err := os.Lstat(strings.TrimSpace(string(path))); err == nil {
			return out, errors.New("a merge, rebase, cherry-pick or revert is in progress")
		} else if !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
	}
	unmerged, err := run("ls-files", "--unmerged", "-z")
	if err != nil || len(unmerged) != 0 {
		return out, errors.New("the source has unmerged paths")
	}
	paths, skipped, err := editPaths(run, folder, head)
	if err != nil {
		return out, err
	}
	out.Skipped = skipped
	if len(paths) == 0 {
		return out, nil
	}
	out.SHA, err = gitrun.ScratchCommit(ctx, folder, head, fmt.Sprintf("Carry uncommitted edits for task %d claim %d", task, claim), paths, nil)
	if err != nil {
		return EditSnapshot{}, err
	}
	current, err = run("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || strings.TrimSpace(string(current)) != head {
		return EditSnapshot{}, errors.New("the source HEAD changed")
	}
	return out, nil
}

// editPaths filters Git's status names before any changed file is added to the temporary index.
func editPaths(run func(...string) ([]byte, error), folder, head string) ([]string, []string, error) {
	status, err := run("--no-optional-locks", "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all")
	if err != nil {
		return nil, nil, err
	}
	tracked, err := run("ls-tree", "-r", "-z", head)
	if err != nil {
		return nil, nil, err
	}
	staged, err := run("ls-files", "--stage", "-z")
	if err != nil {
		return nil, nil, err
	}
	modules := map[string]bool{}
	basePaths := map[string]bool{}
	for listIndex, list := range [][]byte{tracked, staged} {
		for _, record := range nulRecords(list) {
			meta, name, found := strings.Cut(record, "\t")
			if !found {
				return nil, nil, errors.New("git returned an invalid path")
			}
			if strings.HasPrefix(meta, "160000 ") {
				modules[name] = true
			}
			if listIndex == 0 {
				basePaths[name] = true
			}
		}
	}
	changed, excluded := map[string]bool{}, map[string]bool{}
	for _, entry := range nulRecords(status) {
		if len(entry) < 4 {
			return nil, nil, errors.New("git returned an invalid status")
		}
		name := entry[3:]
		if !filepath.IsLocal(name) {
			return nil, nil, errors.New("git returned a path outside the worktree")
		}
		if gitrun.SecretPath(name) || modules[name] {
			excluded[name] = true
			continue
		}
		if !basePaths[name] {
			info, err := os.Lstat(filepath.Join(folder, name))
			if errors.Is(err, os.ErrNotExist) {
				changed[name] = true
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			if info.IsDir() || info.Mode().IsRegular() && info.Size() > MaxUntrackedEdit {
				excluded[name] = true
				continue
			}
		}
		changed[name] = true
	}
	paths := make([]string, 0, len(changed))
	for name := range changed {
		paths = append(paths, name)
	}
	sort.Strings(paths)
	skipped := make([]string, 0, len(excluded))
	for name := range excluded {
		skipped = append(skipped, name)
	}
	sort.Strings(skipped)
	return paths, skipped, nil
}

func nulRecords(data []byte) []string {
	parts := bytes.Split(data, []byte{0})
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if len(part) != 0 {
			out = append(out, string(part))
		}
	}
	return out
}
