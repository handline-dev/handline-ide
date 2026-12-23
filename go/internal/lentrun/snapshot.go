package lentrun

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// snapshotMessage marks a commit Snapshot made, so the lent Mac can tell it from the agent's own HEAD.
const snapshotMessage = "A run on a lent Mac"

const (
	maxUntrackedBytes = 50_000_000
	maxUntrackedFiles = 5_000
)

// Snapshot returns the worktree as a commit on HEAD and the untracked private filenames it omitted.
func Snapshot(top string) (commit string, omitted []string, err error) {
	head, err := git(top, nil, nil, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", nil, err
	}
	commit, err = withIndex(top, func(env []string, scratch string) (string, error) {
		if err := unstageIntents(top, env, scratch); err != nil {
			return "", err
		}
		files, err := snapshotFiles(top, env)
		if err != nil {
			return "", err
		}
		omitted = files.omitted
		if len(files.paths) == 0 {
			changed, err := git(top, env, nil, "--no-optional-locks", "status", "--porcelain", "--untracked-files=no")
			if err != nil || changed == "" {
				return head, err
			}
		}
		if err := stageSnapshot(top, env, scratch, files.paths); err != nil {
			return "", err
		}
		tree, err := git(top, env, nil, "write-tree")
		if err != nil {
			return "", err
		}
		return git(top, nil, nil, "commit-tree", tree, "-p", head, "-m", snapshotMessage)
	})
	return commit, omitted, err
}

type untrackedFiles struct {
	paths, omitted []string
	bytes          int64
	folders        map[string]int64
}

func snapshotFiles(top string, env []string) (untrackedFiles, error) {
	var output bytes.Buffer
	if _, err := git(top, env, &output, "ls-files", "--others", "--exclude-standard", "-z"); err != nil {
		return untrackedFiles{}, err
	}
	files := untrackedFiles{folders: map[string]int64{}}
	for name := range strings.SplitSeq(output.String(), "\x00") {
		if name == "" {
			continue
		}
		if gitrun.SecretPath(name) {
			files.omitted = append(files.omitted, name)
			continue
		}
		info, err := os.Lstat(filepath.Join(top, name))
		if err != nil {
			return untrackedFiles{}, err
		}
		if info.IsDir() {
			return untrackedFiles{}, fmt.Errorf("untracked repository %q is inside the worktree; ignore or move it", name)
		}
		files.paths = append(files.paths, name)
		files.bytes += info.Size()
		folder, _, nested := strings.Cut(name, "/")
		if !nested {
			folder = "."
		}
		files.folders[folder] += info.Size()
	}
	return files, files.checkSize()
}

func (files untrackedFiles) checkSize() error {
	if files.bytes <= maxUntrackedBytes && len(files.paths) <= maxUntrackedFiles {
		return nil
	}
	var largest string
	var size int64
	for folder, bytes := range files.folders {
		if largest == "" || bytes > size || (bytes == size && folder < largest) {
			largest, size = folder, bytes
		}
	}
	return fmt.Errorf("untracked files exceed 50 MB or 5,000 files; largest folder %q has %.1f MB, ignore or move it",
		largest, float64(size)/1_000_000)
}

func stageSnapshot(top string, env []string, scratch string, paths []string) error {
	if _, err := git(top, env, nil, "add", "-u", "."); err != nil || len(paths) == 0 {
		return err
	}
	pathspec := filepath.Join(scratch, "paths")
	if err := writePathspec(pathspec, paths); err != nil {
		return err
	}
	if _, err := git(top, env, nil, "--literal-pathspecs", "add", "--intent-to-add", "--pathspec-from-file="+pathspec, "--pathspec-file-nul"); err != nil {
		return err
	}
	// A file that became a directory during the scan can expand a pathspec. Refuse before staging any contents.
	added, err := intentPaths(top, env)
	if err != nil {
		return err
	}
	allowed := make(map[string]bool, len(paths))
	for _, name := range paths {
		allowed[name] = true
	}
	for _, name := range added {
		if !allowed[name] {
			return fmt.Errorf("the untracked files changed during the snapshot at %q", name)
		}
	}
	_, err = git(top, env, nil, "--literal-pathspecs", "add", "-u", "--pathspec-from-file="+pathspec, "--pathspec-file-nul")
	return err
}

func writePathspec(file string, paths []string) error {
	return os.WriteFile(file, []byte(strings.Join(paths, "\x00")+"\x00"), 0o600)
}

func intentPaths(top string, env []string) ([]string, error) {
	var output bytes.Buffer
	if _, err := git(top, env, &output, "diff", "--no-renames", "--name-only", "--diff-filter=A", "--ita-invisible-in-index", "-z"); err != nil {
		return nil, err
	}
	if output.Len() == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(output.String(), "\x00"), "\x00"), nil
}

// An intent-only entry stages no contents. Treat it as untracked without changing the caller's index.
func unstageIntents(top string, env []string, scratch string) error {
	paths, err := intentPaths(top, env)
	if err != nil || len(paths) == 0 {
		return err
	}
	pathspec := filepath.Join(scratch, "intents")
	if err := writePathspec(pathspec, paths); err != nil {
		return err
	}
	_, err = git(top, env, nil, "--literal-pathspecs", "rm", "-f", "--cached", "--pathspec-from-file="+pathspec, "--pathspec-file-nul")
	return err
}
