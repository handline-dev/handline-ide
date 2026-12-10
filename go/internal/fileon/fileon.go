// Package fileon reads and writes files on the machine their folder is on: this one, or a runner of the master's over its link
// (gitrun.Place says which). A path is opened under its folder as os.Root opens it, so none leaves the folder.
package fileon

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// Info is what a stat says of a path.
type Info struct {
	Mode     fs.FileMode
	Size     int64
	Mod      time.Time
	Dev, Ino uint64
	Links    uint64
}

func (i Info) IsLink() bool { return i.Mode&fs.ModeSymlink != 0 }

// Same is whether i and j are one file unchanged: the same file, time and size. A file put in its place (an atomic save) is another.
func (i Info) Same(j Info) bool {
	return i.Ino != 0 && i.Ino == j.Ino && i.Dev == j.Dev && i.Size == j.Size && i.Mod.Equal(j.Mod)
}

func infoOf(fi fs.FileInfo) Info {
	i := Info{Mode: fi.Mode(), Size: fi.Size(), Mod: fi.ModTime()}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		i.Dev, i.Ino, i.Links = uint64(st.Dev), st.Ino, uint64(st.Nlink) // their types differ by OS
	}
	return i
}

// Tree is a folder on the machine it is on; rel is a slash path under it.
type Tree interface {
	Lstat(rel string) (Info, error)
	Stat(rel string) (Info, error)
	// LstatAll is Lstat of each of rels in order, nil for one that cannot be; an error only when the machine did not answer.
	LstatAll(rels []string) ([]*Info, error)
	// Read is up to max bytes of rel from one opening of it, and that file's Info (its Links count its names).
	Read(rel string, max int64) ([]byte, Info, error)
	// ReadAt is up to n bytes of rel from off, at most Chunk, and the opened file's Info.
	ReadAt(rel string, off, n int64) ([]byte, Info, error)
	// Hash is the sha256 of all of rel, in hex.
	Hash(rel string) (string, error)
	// Count is the lines of rel as git counts a new file's, read where it is; none for one over max bytes.
	Count(rel string, max int64) (Lines, error)
	// Replace writes body beside rel and renames it over rel, so a reader sees the old file or the new.
	Replace(rel string, body []byte, mode fs.FileMode) error
	Close() error
}

// Unreachable is an error of the way to the machine a folder is on (offline, or no answer in time), not an answer about the file,
// which may well be there.
type Unreachable struct{ Err error }

func (u *Unreachable) Error() string { return u.Err.Error() }
func (u *Unreachable) Unwrap() error { return u.Err }

// IsUnreachable is whether err is an Unreachable.
func IsUnreachable(err error) bool {
	var u *Unreachable
	return errors.As(err, &u)
}

// Machine is another machine as its files are reached: File is one runner.file call there.
type Machine interface {
	File(p map[string]any) (map[string]any, error)
}

// Open is the folder dir on the machine it is on; an error when that machine cannot be reached or dir is not a folder there.
func Open(dir string) (Tree, error) {
	m, err := on(dir)
	if err != nil {
		return nil, err
	}
	if m == nil {
		r, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		return local{r}, nil
	}
	t := remote{m, dir}
	if _, err := t.call("open", nil); err != nil {
		return nil, err
	}
	return t, nil
}

// Real is p with its links resolved on the machine it is on.
func Real(p string) (string, error) {
	m, err := on(p)
	if err != nil {
		return "", err
	}
	if m == nil {
		return filepath.EvalSymlinks(p)
	}
	got, err := fileCall(m, map[string]any{"op": "real", "dir": p})
	if err != nil {
		return "", err
	}
	s, _ := got["path"].(string)
	if !filepath.IsAbs(s) {
		return "", &Unreachable{errWire}
	}
	return s, nil
}

func on(dir string) (Machine, error) {
	g, err := gitrun.On(dir)
	if err != nil {
		return nil, &Unreachable{err}
	}
	if g == nil {
		return nil, nil
	}
	m, ok := g.(Machine)
	if !ok {
		return nil, errors.New("the files of " + dir + " cannot be reached from here")
	}
	return m, nil
}

// local is a folder on this machine.
type local struct{ r *os.Root }

func (l local) Lstat(rel string) (Info, error) {
	fi, err := l.r.Lstat(rel)
	if err != nil {
		return Info{}, err
	}
	return infoOf(fi), nil
}

func (l local) Stat(rel string) (Info, error) {
	fi, err := l.r.Stat(rel)
	if err != nil {
		return Info{}, err
	}
	return infoOf(fi), nil
}

func (l local) LstatAll(rels []string) ([]*Info, error) {
	out := make([]*Info, len(rels))
	for i, rel := range rels {
		if fi, err := l.Lstat(rel); err == nil {
			out[i] = &fi
		}
	}
	return out, nil
}

func (l local) Read(rel string, max int64) ([]byte, Info, error) {
	return l.readAt(rel, 0, max)
}

func (l local) ReadAt(rel string, off, n int64) ([]byte, Info, error) {
	return l.readAt(rel, off, min(n, Chunk))
}

func (l local) readAt(rel string, off, n int64) ([]byte, Info, error) {
	f, err := l.r.Open(rel)
	if err != nil {
		return nil, Info{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, Info{}, err
	}
	b, err := io.ReadAll(io.NewSectionReader(f, off, n))
	return b, infoOf(fi), err
}

func (l local) Hash(rel string) (string, error) {
	f, err := l.r.Open(rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Lines is a file's lines as git counts a new file's: Added, or Binary.
type Lines struct {
	Added  int64
	Binary bool
}

// binarySniff is how much of a file git reads to call it binary, as it does when a NUL byte is in it.
const binarySniff = 8000

func (l local) Count(rel string, max int64) (Lines, error) {
	f, err := l.r.Open(rel)
	if err != nil {
		return Lines{}, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() > max {
		return Lines{}, err
	}
	r := bufio.NewReaderSize(f, 64<<10)
	if head, _ := r.Peek(binarySniff); bytes.IndexByte(head, 0) >= 0 {
		return Lines{Binary: true}, nil
	}
	var c Lines
	buf := make([]byte, 64<<10)
	last := byte('\n') // an empty file has no last line to count
	for {
		n, err := r.Read(buf)
		if n > 0 {
			c.Added += int64(bytes.Count(buf[:n], []byte{'\n'}))
			last = buf[n-1]
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return Lines{}, err
		}
	}
	if last != '\n' { // a last line with no line break after it is a line too
		c.Added++
	}
	return c, nil
}

func (l local) Replace(rel string, body []byte, mode fs.FileMode) error {
	tmp := tmpBeside(rel)
	if err := l.put(piece{tmp: tmp, body: body, first: true, mode: mode}); err != nil {
		return err
	}
	return l.commit(tmp, rel)
}

// tmpBeside is a new name in rel's folder that a write goes to before it is renamed over rel.
func tmpBeside(rel string) string {
	return path.Join(path.Dir(rel), fmt.Sprintf(".%s.%d.tmp", path.Base(rel), time.Now().UnixNano()))
}

// piece is part of a write: body goes at the end of tmp, made new when first, with mode set through the open file.
type piece struct {
	tmp   string
	body  []byte
	first bool
	mode  fs.FileMode
}

func (l local) put(pc piece) error {
	flag := os.O_WRONLY | os.O_APPEND
	if pc.first {
		flag |= os.O_CREATE | os.O_EXCL
	}
	f, err := l.r.OpenFile(pc.tmp, flag, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(pc.body)
	if cerr := f.Chmod(pc.mode); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = l.r.Remove(pc.tmp)
	}
	return err
}

// staleTmp is how old a write's file beside its target is when it is taken for one a broken write left (a link that ended between
// its pieces).
const staleTmp = time.Hour

// sweep removes the files earlier writes of tmp's target left beside it (tmpBeside's names, of the same target), past staleTmp. Only a
// write in pieces over a link leaves one, so only that one sweeps.
func (l local) sweep(tmp string) {
	dir, name := path.Dir(tmp), path.Base(tmp)
	stem := strings.TrimSuffix(name, ".tmp")
	prefix := stem[:strings.LastIndex(stem, ".")+1]
	f, err := l.r.Open(dir)
	if err != nil {
		return
	}
	entries, _ := f.ReadDir(-1)
	f.Close()
	for _, en := range entries {
		n := en.Name()
		stamp, ok := strings.CutSuffix(strings.TrimPrefix(n, prefix), ".tmp")
		if !strings.HasPrefix(n, prefix) || !ok || !digits(stamp) || !en.Type().IsRegular() {
			continue
		}
		if fi, err := en.Info(); err == nil && time.Since(fi.ModTime()) > staleTmp {
			_ = l.r.Remove(path.Join(dir, n))
		}
	}
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func (l local) commit(tmp, rel string) error {
	err := l.r.Rename(tmp, rel)
	if err != nil {
		_ = l.r.Remove(tmp)
	}
	return err
}

func (l local) Close() error { return l.r.Close() }
