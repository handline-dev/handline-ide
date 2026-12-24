package projectdir

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// gitRead bounds one git read of a move.
const gitRead = 2 * time.Minute

// packing is the source's side: a tar of the manifest's files written into a pipe the reads take from.
type packing struct {
	r  *io.PipeReader
	mu sync.Mutex
	h  hash.Hash
}

func (p *packing) stop() { p.r.CloseWithError(fmt.Errorf("the move was given up")) }

// sum is the sha256 of the stream, once it has all been read.
func (p *packing) sum() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return hex.EncodeToString(p.h.Sum(nil))
}

// startPack plans the move and starts the stream, answering the manifest and the bytes the stream will hold.
func startPack(id string, folders []string, machine string) (Manifest, int64, error) {
	m, err := plan(folders, machine)
	if err != nil {
		return m, 0, err
	}
	var size int64
	if err := writeAll(nil, m, &size); err != nil {
		return m, 0, err
	}
	r, w := io.Pipe()
	p := &packing{r: r, h: sha256.New()}
	if err := addStream(id, &stream{pack: p}); err != nil {
		return m, 0, err
	}
	go func() {
		hw := &hashing{w: w, p: p}
		tw := tar.NewWriter(hw)
		err := writeAll(tw, m, nil)
		if err == nil {
			err = tw.Close()
		}
		w.CloseWithError(err)
	}()
	return m, size, nil
}

type hashing struct {
	w io.Writer
	p *packing
}

func (h *hashing) Write(b []byte) (int, error) {
	n, err := h.w.Write(b)
	h.p.mu.Lock()
	h.p.h.Write(b[:n])
	h.p.mu.Unlock()
	return n, err
}

// plan is what a move of folders carries: each folder, and each worktree its repository keeps whose folder is there, parents before the
// worktrees inside them. A folder whose .git is a file (another repository's worktree or submodule) is refused: its repository would
// stay behind.
func plan(folders []string, machine string) (Manifest, error) {
	m := Manifest{Folders: folders, Worktrees: []Worktree{}}
	for _, f := range folders {
		if fi, err := os.Lstat(f); err != nil || !fi.IsDir() {
			return m, refuse("", "%s is not a folder on %s (a link is not carried)", f, machine)
		}
		fi, err := os.Lstat(filepath.Join(f, ".git"))
		switch {
		case os.IsNotExist(err):
			continue
		case err != nil:
			return m, refuse("", "%s could not be read: %v", f, err)
		case !fi.IsDir():
			return m, refuse("", "%s is a worktree or submodule of another repository: move that repository's folder", f)
		}
		wts, err := worktreesOf(f)
		if err != nil {
			return m, err
		}
		m.Worktrees = append(m.Worktrees, wts...)
	}
	slices.SortFunc(m.Worktrees, func(a, b Worktree) int { return strings.Compare(a.Path, b.Path) })
	for i := range m.Worktrees {
		w := &m.Worktrees[i]
		w.Inside = slices.ContainsFunc(folders, func(f string) bool { return within(w.Path, f) })
		if w.Inside {
			continue
		}
		if !slices.ContainsFunc(folders, func(f string) bool { return within(w.Path, f+".worktrees.noindex") || within(w.Path, f+".worktrees") }) {
			return m, refuse("", "%s is a worktree of this project outside its folders and their agents' worktrees: remove it first", w.Path)
		}
		del, err := lsFiles(w.Path, "-d")
		if err != nil {
			return m, err
		}
		w.Deleted = del
	}
	return m, nil
}

// worktreesOf are the worktrees the repository at folder keeps whose folder is there (git's gitdir file in .git/worktrees names it).
func worktreesOf(folder string) ([]Worktree, error) {
	ents, err := os.ReadDir(filepath.Join(folder, ".git", "worktrees"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, refuse("", "the worktrees of %s could not be read: %v", folder, err)
	}
	var out []Worktree
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(folder, ".git", "worktrees", e.Name(), "gitdir"))
		if err != nil {
			continue
		}
		dotgit := strings.TrimSpace(string(b))
		if !filepath.IsAbs(dotgit) || filepath.Base(dotgit) != ".git" {
			continue
		}
		if fi, err := os.Lstat(dotgit); err != nil || !fi.Mode().IsRegular() {
			continue // its folder is gone: git prunes it
		}
		out = append(out, Worktree{Path: filepath.Dir(dotgit)})
	}
	return out, nil
}

// lsFiles is git ls-files with flags in dir, the paths as git gives them (relative to dir), folders (a nested repository) left out.
func lsFiles(dir string, flags ...string) ([]string, error) {
	args := append([]string{"ls-files", "-z"}, flags...)
	r := gitrun.Local{}.Git(dir, gitRead, args...)
	if r.RC != 0 {
		return nil, refuse("", "git ls-files in %s failed: %s", dir, strings.TrimSpace(r.Stderr))
	}
	var out []string
	for _, f := range strings.Split(r.Stdout, "\x00") {
		if f != "" && !strings.HasSuffix(f, "/") && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out, nil
}

// tarBlock is the size of a tar header and of the blocks a file's bytes and the archive's end are rounded to.
const tarBlock = 512

// writeAll writes each folder whole under f/<i>, then each worktree not inside one under w/<j>: its .git file and the files its working
// tree changed or added that git does not ignore. With no tw it writes nothing and adds to *size the bytes the stream would hold (each
// entry's header and its blocks, then the archive's end), as the files are now.
func writeAll(tw *tar.Writer, m Manifest, size *int64) error {
	if tw == nil {
		*size += 2 * tarBlock
	}
	for i, f := range m.Folders {
		root := "f/" + strconv.Itoa(i)
		err := filepath.WalkDir(f, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(f, path)
			if err != nil {
				return err
			}
			return writeEntry(tw, path, root+"/"+filepath.ToSlash(rel), size)
		})
		if err != nil {
			return err
		}
	}
	for j, w := range m.Worktrees {
		if w.Inside {
			continue
		}
		root := "w/" + strconv.Itoa(j)
		if err := writeEntry(tw, filepath.Join(w.Path, ".git"), root+"/.git", size); err != nil {
			return err
		}
		changed, err := lsFiles(w.Path, "-m", "-o", "--exclude-standard")
		if err != nil {
			return err
		}
		for _, rel := range changed {
			if slices.Contains(w.Deleted, rel) {
				continue
			}
			if err := writeEntry(tw, filepath.Join(w.Path, rel), root+"/"+rel, size); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeEntry writes path as name: a folder, a file or a link; anything else (a socket, a pipe) and a path gone meanwhile are left out.
// With no tw it adds what it would write to *size instead.
func writeEntry(tw *tar.Writer, path, name string, size *int64) error {
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	link := ""
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		if link, err = os.Readlink(path); err != nil {
			return err
		}
	case fi.IsDir(), fi.Mode().IsRegular():
	default:
		return nil
	}
	if tw == nil {
		*size += tarBlock
		if fi.Mode().IsRegular() {
			*size += (fi.Size() + tarBlock - 1) / tarBlock * tarBlock
		}
		return nil
	}
	h, err := tar.FileInfoHeader(fi, link)
	if err != nil {
		return err
	}
	h.Name, h.Uname, h.Gname, h.Uid, h.Gid = name, "", "", 0, 0
	if fi.IsDir() {
		h.Name += "/"
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if n, err := io.CopyN(tw, f, h.Size); err != nil {
		return fmt.Errorf("%s changed while it was copied (%d of %d bytes): %w", path, n, h.Size, err)
	}
	return nil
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
