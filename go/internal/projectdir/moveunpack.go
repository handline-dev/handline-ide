package projectdir

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// checkoutLimit bounds the git checkout that makes one worktree's files again.
const checkoutLimit = 10 * time.Minute

// unpacking is the target's side: the pieces written into a pipe, read as a tar into folders staged beside the paths.
type unpacking struct {
	m      Manifest
	w      *io.PipeWriter
	h      hash.Hash
	staged []string // by folder, the staging folder beside it
	ended  chan struct{}
	err    error         // how the read ended, once ended is closed
	made   []string      // what finish put in place, removed again when it fails
	placed *atomic.Int64 // worktrees made again so far, which "status" tells the master
}

func (u *unpacking) stop() {
	u.w.CloseWithError(errors.New("the move was given up"))
	<-u.ended
	u.clean()
}

func (u *unpacking) clean() {
	for _, s := range u.staged {
		os.RemoveAll(s)
	}
}

// startUnpack checks that every path the manifest makes is free on this machine and its folder can be made, stages a folder beside each,
// and starts reading the stream into them.
func startUnpack(id string, m Manifest) error {
	for _, p := range m.Paths() {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return refuse("manifest", "%s is not a clean absolute path", p)
		}
		if r := m.Repo(p); r != nil && r.Cloned { // cloned here for this move: the stream goes on top of it
			if !holdsRepo(p) {
				return refuse("", "%s was to be cloned here and is not", p)
			}
			continue
		}
		if _, err := os.Lstat(p); err == nil {
			return refuse("", "%s is there already: move or remove it there first", p)
		} else if !os.IsNotExist(err) {
			return refuse("", "%s could not be read: %v", p, err)
		}
	}
	for _, w := range m.Worktrees {
		if !filepath.IsAbs(w.Path) || filepath.Clean(w.Path) != w.Path {
			return refuse("manifest", "%s is not a clean absolute path", w.Path)
		}
	}
	u := &unpacking{m: m, h: sha256.New(), ended: make(chan struct{}), placed: new(atomic.Int64)}
	for _, f := range m.Folders {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			u.clean()
			return refuse("", "%s could not be made: %v", filepath.Dir(f), err)
		}
		s, err := os.MkdirTemp(filepath.Dir(f), "."+filepath.Base(f)+".moving-")
		if err != nil {
			u.clean()
			return refuse("", "%v", err)
		}
		u.staged = append(u.staged, s)
	}
	r, w := io.Pipe()
	u.w = w
	if err := addStream(id, &stream{un: u}); err != nil {
		u.clean()
		return err
	}
	go func() {
		err := u.read(io.TeeReader(r, u.h))
		if err == nil {
			_, err = io.Copy(io.Discard, io.TeeReader(r, u.h)) // the tar's end padding counts in the sum too
		}
		r.CloseWithError(err)
		u.err = err
		close(u.ended)
	}()
	return nil
}

// root is where entry name goes: a folder's under its staging folder's f, a worktree's under the first staging folder's w/<j>.
func (u *unpacking) root(name string) (dir, rel string, err error) {
	parts := strings.SplitN(strings.TrimSuffix(name, "/"), "/", 3)
	if len(parts) < 2 {
		return "", "", fmt.Errorf("the stream holds %q, no folder's or worktree's", name)
	}
	n, err := strconv.Atoi(parts[1])
	switch {
	case err != nil:
		return "", "", fmt.Errorf("the stream holds %q, no folder's or worktree's", name)
	case parts[0] == "f" && n >= 0 && n < len(u.staged):
		dir = filepath.Join(u.staged[n], "f")
	case parts[0] == "w" && n >= 0 && n < len(u.m.Worktrees) && !u.m.Worktrees[n].Inside:
		dir = filepath.Join(u.staged[0], "w", parts[1])
	default:
		return "", "", fmt.Errorf("the stream holds %q, no folder's or worktree's", name)
	}
	if len(parts) == 3 {
		rel = path.Clean(parts[2]) // as it is written: x/../link would pass the check of the folders on the way unseen
	}
	if rel == "." {
		rel = ""
	}
	if rel != "" && (filepath.IsAbs(rel) || !filepath.IsLocal(rel)) {
		return "", "", fmt.Errorf("the stream holds %q, outside its folder", name)
	}
	return dir, filepath.FromSlash(rel), nil
}

// read writes each entry of the tar into the staging folders.
func (u *unpacking) read(r io.Reader) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		dir, rel, err := u.root(h.Name)
		if err != nil {
			return err
		}
		if err := realParents(dir, rel); err != nil {
			return err
		}
		path := filepath.Join(dir, rel)
		if path == dir && h.Typeflag != tar.TypeDir { // a file would be put at the folder's path, and a link written through
			return fmt.Errorf("the stream holds %q, a folder's own entry that is no folder", h.Name)
		}
		mode := fs.FileMode(h.Mode) & fs.ModePerm
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, mode|0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := writeFile(path, mode, tr); err != nil {
				return err
			}
			_ = os.Chtimes(path, h.ModTime, h.ModTime) // a time not kept costs git one more read of the file
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(h.Linkname, path); err != nil {
				return err
			}
		}
	}
}

func writeFile(path string, mode fs.FileMode, r io.Reader) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// realParents refuses rel when a folder on its way from dir is a link: what the stream writes stays in dir.
func realParents(dir, rel string) error {
	cur := dir
	parts := strings.Split(rel, string(filepath.Separator))
	for _, p := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, p)
		fi, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return fmt.Errorf("%s is no folder to write into", cur)
		}
	}
	return nil
}

// finish waits for the stream's end, checks it is all of what the source sent (sum), and puts it in place: each folder at its path, then
// each worktree made again from its repository with its changes over it. Anything put in place is removed again when a step fails.
func (u *unpacking) finish(sum string) error {
	u.w.Close()
	<-u.ended
	defer u.clean()
	if err := u.err; err != nil {
		return refuse("", "the copy failed: %v", err)
	}
	if got := hex.EncodeToString(u.h.Sum(nil)); got != sum {
		return refuse("", "the copy arrived damaged (its sha256 is %s, not %s)", got, sum)
	}
	if err := u.place(); err != nil {
		for i := len(u.made) - 1; i >= 0; i-- {
			os.RemoveAll(u.made[i])
		}
		return refuse("", "the copy could not be put in place: %v", err)
	}
	return nil
}

func (u *unpacking) place() error {
	for i, f := range u.m.Folders {
		if r := u.m.Repo(f); r != nil && r.Cloned {
			if err := u.onClone(i, *r); err != nil {
				return fmt.Errorf("%s: %w", f, err)
			}
			continue
		}
		if _, err := os.Lstat(f); !os.IsNotExist(err) {
			return fmt.Errorf("%s was made here while the copy came", f)
		}
		if err := os.Rename(filepath.Join(u.staged[i], "f"), f); err != nil {
			return err
		}
		u.made = append(u.made, f)
	}
	for j, w := range u.m.Worktrees {
		if w.Inside {
			continue
		}
		if err := u.worktree(j, w); err != nil {
			return fmt.Errorf("worktree %s: %w", w.Path, err)
		}
		u.placed.Add(1)
	}
	return nil
}

// worktree makes worktree j again: its folder, from its repository's clone or from its .git file and the files of its index checked out,
// then the files its working tree changed over them, and the ones it removed removed.
func (u *unpacking) worktree(j int, w Worktree) error {
	staged := filepath.Join(u.staged[0], "w", strconv.Itoa(j))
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
		if d.IsDir() {
			return nil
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
