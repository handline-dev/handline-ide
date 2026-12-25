package projectdir

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// moveDir is, inside git's own folder where no file of the project can be, the folder of a cloned folder's entries in the stream that are no part of its files: the bundle of the commits the
// remote lacks and the refs to make from them.
const moveDir = ".git/handline-move"

// carrying is what the source prepared for a stream: what git ignores in each folder, and a bundle and refs file for each folder the
// target cloned, kept in a folder of its own that goes when the stream ends.
type carrying struct {
	scan    map[string]ignored
	tmp     string
	bundles map[string]string // by cloned folder, its bundle file; "" when the remote lacks no commit
	refs    map[string]string // by cloned folder, its refs file
}

func (c *carrying) done() {
	if c.tmp != "" {
		os.RemoveAll(c.tmp)
	}
}

// prepare makes the bundle and the refs of each folder of m cloned on the target; have is, by folder, the objects its clone holds.
func (c *carrying) prepare(m Manifest, have map[string][]string) error {
	c.bundles, c.refs = map[string]string{}, map[string]string{}
	for i, f := range m.Cloned() {
		if c.tmp == "" {
			tmp, err := os.MkdirTemp("", tempName("", bundleMark))
			if err != nil {
				return err
			}
			c.tmp = tmp
		}
		file, refs := filepath.Join(c.tmp, strconv.Itoa(i)+".bundle"), filepath.Join(c.tmp, strconv.Itoa(i)+".refs")
		made, err := bundleOf(f, file, refs, have[f])
		if err != nil {
			return err
		}
		c.refs[f] = refs
		if made {
			c.bundles[f] = file
		}
	}
	return nil
}

// clonedOf reads what pack is told of the folders cloned on the target: which, and the objects each clone holds.
func clonedOf(p map[string]any) (cloned []string, have map[string][]string, err error) {
	if _, has := p["cloned"]; !has {
		return nil, nil, nil
	}
	if cloned, err = strs(p, "cloned"); err != nil {
		return nil, nil, err
	}
	b, _ := json.Marshal(p["have"])
	if err := json.Unmarshal(b, &have); err != nil {
		return nil, nil, refuse("have", "have is each cloned folder's objects, as have answered")
	}
	return cloned, have, nil
}

// startPack plans the move and starts the stream, answering the manifest and the bytes the stream will hold. The folders in cloned
// were cloned on the target: of them it carries what their remote lacks, not the folder.
func startPack(id string, folders []string, machine string, cloned []string, have map[string][]string) (Manifest, int64, error) {
	c := &carrying{scan: map[string]ignored{}}
	started := false
	defer func() {
		if !started {
			c.done()
		}
	}()
	m, err := plan(folders, machine, c.scan)
	if err != nil {
		return m, 0, err
	}
	for _, f := range cloned {
		r := m.Repo(f)
		if r == nil || r.Origin == "" {
			return m, 0, refuse("cloned", "%s is no folder of this move that has a remote", f)
		}
		r.Cloned = true
	}
	if err := c.prepare(m, have); err != nil {
		return m, 0, err
	}
	var size int64
	if err := writeAll(nil, m, &size, c); err != nil {
		return m, 0, err
	}
	r, w := io.Pipe()
	p := &packing{r: r, h: sha256.New()}
	if err := addStream(id, &stream{pack: p}); err != nil {
		return m, 0, err
	}
	started = true
	go func() {
		defer c.done()
		hw := &hashing{w: w, p: p}
		tw := tar.NewWriter(hw)
		err := writeAll(tw, m, nil, c)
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
// worktrees inside them, and what is known of each folder that is a git checkout. A folder whose .git is a file (another repository's
// worktree or submodule) is refused: its repository would stay behind. scan, when not nil, is given what git ignores in each checkout.
func plan(folders []string, machine string, scan map[string]ignored) (Manifest, error) {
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
		repo, ign, err := repoOf(f)
		if err != nil {
			return m, err
		}
		if scan != nil {
			scan[f] = ign
		}
		m.Repos = append(m.Repos, repo)
	}
	slices.SortFunc(m.Worktrees, func(a, b Worktree) int { return strings.Compare(a.Path, b.Path) })
	for i := range m.Worktrees {
		w := &m.Worktrees[i]
		w.Inside = slices.ContainsFunc(folders, func(f string) bool { return Within(w.Path, f) })
		if w.Inside {
			if r := m.Repo(w.Of); r != nil {
				r.Origin = "" // its checkouts inside it would have no home in a clone
			}
			continue
		}
		if !slices.ContainsFunc(folders, func(f string) bool { return Within(w.Path, f+".worktrees.noindex") || Within(w.Path, f+".worktrees") }) {
			return m, refuse("", "%s is a worktree of this project outside its folders and their agents' worktrees: remove it first", w.Path)
		}
		del, err := deletedIn(w.Path)
		if err != nil {
			return m, err
		}
		w.Deleted = del
		w.Branch, w.Head = factsOf(w.Path)
		if w.Staged, err = stagedIn(w.Path); err != nil {
			return m, err
		}
		if r := m.Repo(w.Of); r != nil && w.Branch == "" {
			r.Origin = "" // a commit no branch holds would not be in the bundle
		}
		if r := m.Repo(w.Of); r != nil && heldIn(w.Path, w.Staged) {
			r.Origin = "" // its index holds a file its working tree lacks, which a clone made again would lose
		}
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
		if !filepath.IsAbs(dotgit) { // git 2.48 and later may write it relative to the folder of the file that holds it
			dotgit = filepath.Join(folder, ".git", "worktrees", e.Name(), dotgit)
		}
		if !filepath.IsAbs(dotgit) || filepath.Base(dotgit) != ".git" {
			continue
		}
		if fi, err := os.Lstat(dotgit); err != nil || !fi.Mode().IsRegular() {
			continue // its folder is gone: git prunes it
		}
		out = append(out, Worktree{Path: filepath.Dir(dotgit), Of: folder})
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

// writeAll writes each folder under f/<i>: whole, or, when the target cloned it, what its remote lacks (writeCloned); then each worktree
// not inside one under w/<j>: its .git file (not when its repository was cloned: the target makes it again) and the files its working
// tree changed or added that git does not ignore. With no tw it writes nothing and adds to *size the bytes the stream would hold (each
// entry's header and its blocks, then the archive's end), as the files are now.
func writeAll(tw *tar.Writer, m Manifest, size *int64, c *carrying) error {
	if tw == nil {
		*size += 2 * tarBlock
	}
	for i, f := range m.Folders {
		root := "f/" + strconv.Itoa(i)
		var err error
		if r := m.Repo(f); r != nil && r.Cloned {
			err = writeCloned(tw, *r, root, c, size)
		} else {
			var kept []string
			if r != nil {
				kept = r.Kept
			}
			err = writeWalk(tw, f, root, kept, size)
		}
		if err != nil {
			return err
		}
	}
	for j, w := range m.Worktrees {
		if w.Inside {
			continue
		}
		root := "w/" + strconv.Itoa(j)
		if r := m.Repo(w.Of); r == nil || !r.Cloned {
			if err := writeEntry(tw, filepath.Join(w.Path, ".git"), root+"/.git", size); err != nil {
				return err
			}
		}
		changed, err := changedIn(w.Path)
		if err != nil {
			return err
		}
		if err := writeFiles(tw, w.Path, root, append(changed, emptyDirsIn(w.Path)...), w.Deleted, size); err != nil {
			return err
		}
	}
	return nil
}

// writeCloned writes what a folder the target cloned needs on top of its clone: git's config and exclude file, the bundle and refs, the
// files its working tree changed or added, and every file git ignores and every ignored folder not over the limit.
func writeCloned(tw *tar.Writer, r Repo, root string, c *carrying, size *int64) error {
	for _, rel := range []string{".git/config", ".git/info/exclude"} {
		if err := writeEntry(tw, filepath.Join(r.Folder, rel), root+"/"+rel, size); err != nil {
			return err
		}
	}
	if file := c.bundles[r.Folder]; file != "" {
		if err := writeEntry(tw, file, root+"/"+moveDir+"/bundle", size); err != nil {
			return err
		}
	}
	if err := writeEntry(tw, c.refs[r.Folder], root+"/"+moveDir+"/refs", size); err != nil {
		return err
	}
	changed, err := changedIn(r.Folder)
	if err != nil {
		return err
	}
	ign := c.scan[r.Folder]
	if err := writeFiles(tw, r.Folder, root, append(append(changed, ign.files...), emptyDirsIn(r.Folder)...), r.Deleted, size); err != nil {
		return err
	}
	for _, rel := range ign.carry {
		if err := writeWalk(tw, filepath.Join(r.Folder, rel), root+"/"+filepath.ToSlash(rel), nil, size); err != nil {
			return err
		}
	}
	return nil
}

// emptyDirsIn are the folders under dir with nothing in them, git keeps none of them: a clone or a worktree made again would lack them.
// The folders of git itself and a nested repository's are left out.
func emptyDirsIn(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if d.Name() == ".git" {
			return fs.SkipDir
		}
		if entries, err := os.ReadDir(path); err == nil && len(entries) == 0 && path != dir {
			rel, _ := filepath.Rel(dir, path)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

// writeFiles writes each of files of dir under root, but those in deleted.
func writeFiles(tw *tar.Writer, dir, root string, files, deleted []string, size *int64) error {
	for _, rel := range files {
		if slices.Contains(deleted, rel) {
			continue
		}
		if err := writeEntry(tw, filepath.Join(dir, rel), root+"/"+rel, size); err != nil {
			return err
		}
	}
	return nil
}

// writeWalk writes dir and all under it as name, but the folders in skip.
func writeWalk(tw *tar.Writer, dir, name string, skip []string, size *int64) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && slices.Contains(skip, path) {
			return fs.SkipDir
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		return writeEntry(tw, path, name+"/"+filepath.ToSlash(rel), size)
	})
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
