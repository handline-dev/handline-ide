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
)

// checkoutLimit bounds the git checkout that makes one worktree's files again.
const checkoutLimit = 10 * time.Minute

// unpacking is the target's side: the pieces written into a pipe, read as a tar into folders staged beside the paths.
type unpacking struct {
	m      Manifest
	w      *io.PipeWriter
	h      hash.Hash
	staged []string // by folder, the staging folder beside it
	// wstaged is, by worktree (those outside the folders), the staging folder beside the path the worktree is made at: on its own volume,
	// so putting it in place is a rename.
	wstaged   map[int]string
	finishing atomic.Bool // finish has begun: an abort now stops the placing, and finish takes the staging away itself
	placement *placement  // set when finish begins, so a placing can be asked to stop and be counted
	ended     chan struct{}
	err       error    // how the read ended, once ended is closed
	made      []string // what finish put in place, removed again when it fails
}

func (u *unpacking) stop() {
	if u.finishing.Load() {
		return
	}
	u.w.CloseWithError(errors.New("the move was given up"))
	<-u.ended
	u.clean()
}

func (u *unpacking) clean() {
	for _, s := range u.staged {
		os.RemoveAll(s)
	}
	for _, s := range u.wstaged {
		os.RemoveAll(s)
	}
}

// given up is whether the master asked the placing to stop.
func (u *unpacking) givenUp() bool { return u.placement != nil && u.placement.cancelled.Load() }

var errGivenUp = errors.New("the move was given up")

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
	u := &unpacking{m: m, h: sha256.New(), ended: make(chan struct{})}
	for _, f := range m.Folders {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			u.clean()
			return refuse("", "%s could not be made: %v", filepath.Dir(f), err)
		}
		s, err := os.MkdirTemp(filepath.Dir(f), tempName("."+filepath.Base(f), stagedMark))
		if err != nil {
			u.clean()
			return refuse("", "%v", err)
		}
		u.staged = append(u.staged, s)
	}
	u.wstaged = map[int]string{}
	for j, w := range m.Worktrees {
		if w.Inside {
			continue
		}
		s, err := os.MkdirTemp(existingAbove(w.Path), tempName("."+filepath.Base(w.Path), stagedMark))
		if err != nil {
			u.clean()
			return refuse("", "%v", err)
		}
		u.wstaged[j] = s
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

// root is where entry name goes: a folder's under its staging folder's f, a worktree's under its own staging folder.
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
		dir = u.wstaged[n]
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
		if u.givenUp() {
			return errGivenUp
		}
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
		if u.givenUp() {
			return errGivenUp
		}
		if err := u.worktree(j, w); err != nil {
			return fmt.Errorf("worktree %s: %w", w.Path, err)
		}
		u.placement.made.Add(1)
	}
	return nil
}
