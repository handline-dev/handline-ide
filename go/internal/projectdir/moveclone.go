package projectdir

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// quietGit runs git in dir with the hooks any config names turned off (a move makes no commit and runs no one's script), and says how it
// failed.
func quietGit(dir string, args ...string) (string, error) {
	r := gitrun.Local{}.Git(dir, checkoutLimit, append([]string{"-c", "core.hooksPath=" + os.DevNull}, args...)...)
	if r.RC != 0 {
		return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(r.Stderr))
	}
	return strings.TrimSpace(r.Stdout), nil
}

// onClone puts the stream's part of folder i on top of the clone made there: the commits its remote lacked, the branches and tags the
// source had, the branch or commit the source's folder was on checked out, and over it the files the source's working tree changed or
// git ignored, with git's config of that folder.
func (u *unpacking) onClone(i int, r Repo) error {
	staged := filepath.Join(u.staged[i], "f")
	info := filepath.Join(staged, moveDir)
	if bundle := filepath.Join(info, "bundle"); fileExists(bundle) {
		if _, err := quietGit(r.Folder, "bundle", "unbundle", bundle); err != nil {
			return err
		}
	}
	head, err := quietGit(r.Folder, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	if _, err := quietGit(r.Folder, "update-ref", "--no-deref", "HEAD", head); err != nil { // the branch it was on may be moved below
		return err
	}
	refs, err := os.ReadFile(filepath.Join(info, "refs"))
	if err != nil {
		return fmt.Errorf("the stream holds no refs: %w", err)
	}
	if err := updateRefs(r.Folder, string(refs)); err != nil {
		return err
	}
	switch {
	case r.Branch != "":
		_, err = quietGit(r.Folder, "checkout", "-q", "-f", r.Branch)
	default:
		_, err = quietGit(r.Folder, "checkout", "-q", "-f", "--detach", r.Head)
	}
	if err != nil {
		return err
	}
	if err := overlay(staged, r.Folder, moveDir); err != nil {
		return err
	}
	if err := removeAll(r.Folder, r.Deleted); err != nil {
		return err
	}
	return stageAll(r.Folder, r.Staged)
}

// updateRefs makes each ref of lines ("<object> <ref>" a line) in repo.
func updateRefs(repo, lines string) error {
	var in strings.Builder
	for _, l := range strings.Split(lines, "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			in.WriteString("update " + f[1] + " " + f[0] + "\n")
		}
	}
	if in.Len() == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkoutLimit)
	defer cancel()
	cmd := gitrun.Command(ctx, "-C", repo, "update-ref", "--stdin")
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git update-ref: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// addWorktree makes worktree w of the repository at w.Of, on its branch or detached at its commit.
func addWorktree(w Worktree) error {
	args := []string{"worktree", "add", "-q"}
	if w.Branch != "" {
		args = append(args, w.Path, w.Branch)
	} else {
		args = append(args, "--detach", w.Path, w.Head)
	}
	_, err := quietGit(w.Of, args...)
	return err
}

func fileExists(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode().IsRegular()
}
