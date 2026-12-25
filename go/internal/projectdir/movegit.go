package projectdir

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// bundleLimit bounds the git bundle of the commits a remote lacks.
const bundleLimit = 10 * time.Minute

// maxHave is how many of the commits the target's clone holds are named to the bundle as the ones it need not carry: past it the
// bundle carries a little more than it must.
const maxHave = 2000

// gitList is the entries of git run in dir with args and -z, as git gives them.
func gitList(dir string, args ...string) ([]string, error) {
	r := gitrun.Local{}.Git(dir, gitRead, append([]string{args[0], "-z"}, args[1:]...)...)
	if r.RC != 0 {
		return nil, refuse("", "git %s in %s failed: %s", args[0], dir, strings.TrimSpace(r.Stderr))
	}
	var out []string
	for _, f := range strings.Split(r.Stdout, "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out, nil
}

// factsOf is the branch a checkout is on ("" detached) and the commit it is at ("" when it has none yet).
func factsOf(dir string) (branch, head string) {
	if r := (gitrun.Local{}).Git(dir, gitRead, "rev-parse", "--verify", "-q", "HEAD"); r.RC == 0 {
		head = strings.TrimSpace(r.Stdout)
	}
	if r := (gitrun.Local{}).Git(dir, gitRead, "symbolic-ref", "-q", "--short", "HEAD"); r.RC == 0 {
		branch = strings.TrimSpace(r.Stdout)
	}
	return branch, head
}

// deletedIn are the files git tracks (in its index or in HEAD) that the working tree at dir lacks.
func deletedIn(dir string) ([]string, error) {
	gone, err := gitList(dir, "ls-files", "-d")
	if err != nil {
		return nil, err
	}
	staged, err := gitList(dir, "diff", "--cached", "--name-only", "--no-renames", "--diff-filter=D", "HEAD")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range append(gone, staged...) {
		if _, err := os.Lstat(filepath.Join(dir, f)); os.IsNotExist(err) && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out, nil
}

// stagedIn are the files whose change dir's index holds over HEAD, a staged removal included.
func stagedIn(dir string) ([]string, error) {
	return gitList(dir, "diff", "--cached", "--name-only", "--no-renames", "HEAD")
}

// stageAll stages each of files in dir again, as the source's index had them: what a move put there on top of a checkout is plain files.
func stageAll(dir string, files []string) error {
	for len(files) > 0 {
		n := min(len(files), 200)
		if _, err := quietGit(dir, append([]string{"add", "-A", "--"}, files[:n]...)...); err != nil {
			return err
		}
		files = files[n:]
	}
	return nil
}

// changedIn are the files of the working tree at dir that differ from HEAD: modified, staged, or new and not ignored. A folder (a
// nested repository) is left out.
func changedIn(dir string) ([]string, error) {
	files, err := lsFiles(dir, "-m", "-o", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	staged, err := gitList(dir, "diff", "--cached", "--name-only", "--no-renames", "--diff-filter=ACMRT", "HEAD")
	if err != nil {
		return nil, err
	}
	for _, f := range staged {
		if !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	return files, nil
}

// ignored is what git ignores in a folder: the files, the folders to carry, and the folders over IgnoredFolderLimit (or holding a
// repository of their own) that stay where they are.
type ignored struct {
	files, carry, kept []string
}

// ignoredIn reads what git ignores in dir, relative to it.
func ignoredIn(dir string) (ignored, error) {
	var out ignored
	list, err := gitList(dir, "ls-files", "-o", "-i", "--exclude-standard", "--directory")
	if err != nil {
		return out, err
	}
	for _, e := range list {
		rel := strings.TrimSuffix(e, "/")
		switch {
		case rel == e:
			out.files = append(out.files, e)
		case holdsRepo(filepath.Join(dir, rel)) || over(filepath.Join(dir, rel), IgnoredFolderLimit):
			out.kept = append(out.kept, rel)
		default:
			out.carry = append(out.carry, rel)
		}
	}
	return out, nil
}

func holdsRepo(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

// over is whether the files under dir hold more than limit bytes; it stops counting once they do.
func over(dir string, limit int64) bool {
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
			if n > limit {
				return fs.SkipAll
			}
		}
		return nil
	})
	return err == nil && n > limit
}

// haveOf are, by path, the objects the repository there holds at its refs: what a clone has, which the source need not send.
func haveOf(paths []string) map[string][]string {
	out := map[string][]string{}
	for _, p := range paths {
		r := gitrun.Local{}.Git(p, gitRead, "for-each-ref", "--format=%(objectname)")
		if r.RC != 0 {
			continue
		}
		out[p] = strings.Fields(r.Stdout)
	}
	return out
}

// known are the ones of shas that repo holds as objects.
func known(repo string, shas []string) []string {
	if len(shas) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitRead)
	defer cancel()
	cmd := gitrun.Command(ctx, "-C", repo, "cat-file", "--batch-check")
	cmd.Stdin = strings.NewReader(strings.Join(shas, "\n") + "\n")
	b, err := cmd.Output()
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[1] != "missing" {
			out = append(out, f[0])
		}
	}
	return out
}

// bundleOf writes to file the commits of repo's branches and tags that the ones in have do not reach, and answers whether there
// were any; the refs those branches and tags are at are written to refs, one "<object> <ref>" a line.
func bundleOf(repo, file, refs string, have []string) (bool, error) {
	listed := gitrun.Local{}.Git(repo, gitRead, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags")
	if listed.RC != 0 {
		return false, refuse("", "git for-each-ref in %s failed: %s", repo, strings.TrimSpace(listed.Stderr))
	}
	if err := os.WriteFile(refs, []byte(strings.TrimSpace(listed.Stdout)+"\n"), 0o600); err != nil {
		return false, err
	}
	have = known(repo, have)
	if len(have) > maxHave {
		have = have[:maxHave]
	}
	args := []string{"bundle", "create", file, "--branches", "--tags"}
	if len(have) > 0 {
		args = append(args, "--not")
		args = append(args, have...)
	}
	r := gitrun.Local{}.Git(repo, bundleLimit, args...)
	if r.RC != 0 {
		if strings.Contains(r.Stderr, "empty bundle") {
			return false, nil
		}
		return false, refuse("", "git bundle in %s failed: %s", repo, strings.TrimSpace(r.Stderr))
	}
	return true, nil
}

// repoOf is what a move knows of the checkout at folder, and what git ignores in it.
func repoOf(folder string) (Repo, ignored, error) {
	r := Repo{Folder: folder}
	r.Branch, r.Head = factsOf(folder)
	ign, err := ignoredIn(folder)
	if err != nil {
		return r, ign, err
	}
	for _, rel := range ign.kept {
		r.Kept = append(r.Kept, filepath.Join(folder, rel))
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitRead)
	defer cancel()
	if url, read := Origin(ctx, folder); read && r.Head != "" && r.Branch != "" && keepsOnlyFiles(folder) {
		r.Origin = url
	}
	if r.Origin != "" {
		if r.Deleted, err = deletedIn(folder); err != nil {
			return r, ign, err
		}
		if r.Staged, err = stagedIn(folder); err != nil {
			return r, ign, err
		}
		if heldIn(folder, r.Staged) {
			r.Origin, r.Deleted, r.Staged = "", nil, nil // its index holds what its working tree lacks: only a copy of its .git has it
		}
	}
	return r, ign, nil
}

// heldIn is whether dir's index holds a file that its working tree lacks: staged, then removed. A clone made again stages the files
// it finds, so that content (in no commit) would be lost.
func heldIn(dir string, staged []string) bool {
	for _, f := range staged {
		if _, err := os.Lstat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			continue
		}
		if in, err := gitList(dir, "ls-files", "--", f); err == nil && len(in) > 0 {
			return true
		}
	}
	return false
}

// keepsOnlyFiles is whether folder's repository holds nothing the clone path would lose: no stash, and no repository of its own
// inside it that git neither tracks nor ignores (neither the remote nor the stream would have it).
func keepsOnlyFiles(folder string) bool {
	if r := (gitrun.Local{}).Git(folder, gitRead, "rev-parse", "--verify", "-q", "refs/stash"); r.RC == 0 {
		return false
	}
	// State a fresh clone and a short carry list would lose: submodules and their repositories, large files kept apart, a merge, a
	// cherry-pick or a rebase under way.
	for _, rel := range []string{".gitmodules", ".git/modules", ".git/lfs", ".git/MERGE_HEAD", ".git/CHERRY_PICK_HEAD", ".git/REVERT_HEAD",
		".git/rebase-merge", ".git/rebase-apply"} {
		if _, err := os.Lstat(filepath.Join(folder, rel)); err == nil {
			return false
		}
	}
	list, err := gitList(folder, "ls-files", "-o", "--exclude-standard")
	return err == nil && !slices.ContainsFunc(list, func(e string) bool { return strings.HasSuffix(e, "/") && holdsRepo(filepath.Join(folder, e)) })
}

// WorktreeCount is how many worktrees the repositories at folders keep on this machine, those no longer there left out; a folder that
// is no repository, or cannot be read, counts none.
func WorktreeCount(folders []string) int {
	n := 0
	for _, f := range folders {
		wts, _ := worktreesOf(f)
		n += len(wts)
	}
	return n
}
