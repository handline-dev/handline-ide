package projectdir

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// existingAbove is the nearest folder that exists at or above the parent of path, where the move makes the first of the folders it needs.
func existingAbove(path string) string {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() || dir == filepath.Dir(dir) {
			return dir
		}
	}
}

// worktree makes worktree j again: its folder, from its repository's clone or from its .git file and the files of its index checked out,
// then the files its working tree changed over them, and the ones it removed removed.
func (u *unpacking) worktree(j int, w Worktree) error {
	staged := u.wstaged[j]
	top := w.Path
	for {
		up := filepath.Dir(top)
		if _, err := os.Lstat(up); err == nil || up == top {
			break
		}
		top = up
	}
	if _, err := os.Lstat(w.Path); !os.IsNotExist(err) {
		return fmt.Errorf("%s was made here while the copy came", w.Path)
	}
	u.made = append(u.made, top)
	if err := u.makeCheckout(w, staged); err != nil {
		return err
	}
	if err := overlay(staged, w.Path, ""); err != nil {
		return err
	}
	if err := removeAll(w.Path, w.Deleted); err != nil {
		return err
	}
	if r := u.m.Repo(w.Of); r != nil && r.Cloned { // a copied .git carries its own index
		return stageAll(w.Path, w.Staged)
	}
	return nil
}

// makeCheckout makes worktree w's folder: from its repository's clone when it was cloned, else from its .git file and its index.
func (u *unpacking) makeCheckout(w Worktree, staged string) error {
	if r := u.m.Repo(w.Of); r != nil && r.Cloned {
		return addWorktree(w)
	}
	if err := os.MkdirAll(w.Path, 0o755); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(staged, ".git"), filepath.Join(w.Path, ".git")); err != nil {
		return err
	}
	if r := (gitrun.Local{}).Git(w.Path, checkoutLimit, "checkout-index", "--all", "--force"); r.RC != 0 {
		return fmt.Errorf("git checkout-index: %s", strings.TrimSpace(r.Stderr))
	}
	return nil
}

// removeAll removes each of files, relative to dir, that is there; one behind a link is not in dir, and stays.
func removeAll(dir string, files []string) error {
	for _, rel := range files {
		rel = filepath.Clean(rel)
		if !filepath.IsLocal(rel) || realParents(dir, rel) != nil {
			continue
		}
		if err := os.Remove(filepath.Join(dir, rel)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// overlay moves each file under staged to the same place under dest, over what is there, but those under the folder skip of staged.
// A staged folder that was never made is one with nothing to carry (a clean cloned worktree sends no file).
func overlay(staged, dest, skip string) error {
	if _, err := os.Lstat(staged); os.IsNotExist(err) {
		return nil
	}
	return filepath.WalkDir(staged, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(staged, path)
		if err != nil {
			return err
		}
		if skip != "" && rel == skip {
			return fs.SkipDir
		}
		if d.IsDir() { // an empty folder of the working tree is carried too: git keeps none
			return realDirs(dest, rel)
		}
		to := filepath.Join(dest, rel)
		if err := realDirs(dest, filepath.Dir(rel)); err != nil {
			return err
		}
		if fi, err := os.Lstat(to); err == nil && fi.IsDir() { // the checkout made a folder where the working tree has a file
			if err := os.RemoveAll(to); err != nil {
				return err
			}
		} else if err == nil {
			if err := os.Remove(to); err != nil {
				return err
			}
		}
		return os.Rename(path, to)
	})
}

// realDirs makes rel a folder under root, each step a real folder: a link or a file the checkout put where the working tree has a
// folder is replaced, so nothing is written through a link outside the worktree.
func realDirs(root, rel string) error {
	if rel == "." {
		return nil
	}
	cur := root
	for _, p := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, p)
		fi, err := os.Lstat(cur)
		if err == nil && fi.IsDir() {
			continue
		}
		if err == nil {
			if err := os.Remove(cur); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.Mkdir(cur, 0o755); err != nil {
			return err
		}
	}
	return nil
}
