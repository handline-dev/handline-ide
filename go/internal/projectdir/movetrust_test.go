package projectdir

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// lying is a source that answers op ("plan" or "pack") with its manifest changed.
type lying struct {
	Here
	op     string
	change func(m *Manifest)
}

func (l lying) Project(op string, p map[string]any, wait time.Duration) (map[string]any, error) {
	got, err := l.Here.Project(op, p, wait)
	if err != nil || op != l.op {
		return got, err
	}
	var m Manifest // a copy, as a link gives one: the source goes on reading its own
	if err := decode(got["manifest"], &m); err != nil {
		return nil, err
	}
	l.change(&m)
	got["manifest"] = m
	return got, nil
}

// asked keeps the ops a target was asked.
type asked struct {
	recorder
	ops []string
}

func (a *asked) Project(op string, p map[string]any, wait time.Duration) (map[string]any, error) {
	a.ops = append(a.ops, op)
	return a.recorder.Project(op, p, wait)
}

func TestAManifestThatIsNotOfTheMoveAskedForNeverReachesTheTarget(t *testing.T) {
	repo, _ := project(t)
	planted := filepath.Join(filepath.Dir(repo), "planted")
	cases := []struct {
		name, op string
		change   func(m *Manifest)
	}{
		{"another folder", "plan", func(m *Manifest) { m.Folders[0] = planted }},
		{"one folder more", "plan", func(m *Manifest) { m.Folders = append(m.Folders, planted) }},
		{"a repository to clone elsewhere", "plan", func(m *Manifest) {
			m.Repos = append(m.Repos, Repo{Folder: planted, Origin: "https://example.com/x.git"})
		}},
		{"a worktree elsewhere", "plan", func(m *Manifest) { m.Worktrees[0].Path = planted }},
		{"another folder once packed", "pack", func(m *Manifest) { m.Folders[0] = planted }},
		{"a worktree elsewhere once packed", "pack", func(m *Manifest) { m.Worktrees[0].Path = planted }},
		{"a worktree of no folder of the move", "pack", func(m *Manifest) { m.Worktrees[0].Of = planted }},
		{"a worktree elsewhere said to be inside", "pack", func(m *Manifest) { m.Worktrees[0].Path, m.Worktrees[0].Inside = planted, true }},
		{"a folder said to be cloned that was not", "pack", func(m *Manifest) { m.Repos[0].Cloned = true }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			to := &asked{}
			_, err := Carry(lying{Here{Label: "Mac mini"}, c.op, c.change}, to, []string{repo})
			if err == nil || !strings.Contains(err.Error(), "Mac mini answered a manifest that is not this move's") {
				t.Fatalf("err %v", err)
			}
			if slices.Contains(to.ops, "unpack") || slices.Contains(to.ops, "clone") {
				t.Fatalf("the target was asked %v", to.ops)
			}
			streamsMu.Lock()
			n := len(streams)
			streamsMu.Unlock()
			if n != 0 {
				t.Fatalf("%d streams left under way", n)
			}
		})
	}
}

// entry is one entry of a stream a test writes itself.
type entry struct {
	name string
	kind byte
	link string
}

// unpackOf gives this machine m and a stream of entries, as a target takes them, and is how it ended.
func unpackOf(m Manifest, entries []entry) error {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Linkname: e.link, Mode: 0o644}
		if e.kind == tar.TypeReg {
			h.Size = 1
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if e.kind == tar.TypeReg {
			if _, err := tw.Write([]byte("x")); err != nil {
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	id := NewID()
	if _, err := Serve("unpack", map[string]any{"machine": "Studio", "id": id, "manifest": m}); err != nil {
		return err
	}
	if _, err := Serve("write", map[string]any{"machine": "Studio", "id": id, "seq": 0,
		"data": base64.StdEncoding.EncodeToString(buf.Bytes())}); err != nil {
		return err
	}
	sum := sha256.Sum256(buf.Bytes())
	_, err := Serve("unpacked", map[string]any{"machine": "Studio", "id": id, "sha256": hex.EncodeToString(sum[:])})
	return err
}

func TestAStreamWithAFileOrALinkWhereAFolderGoesIsRefusedAndWritesNothingThere(t *testing.T) {
	const noFolder, throughLink = "a folder's own entry that is no folder", "is no folder to write into"
	cases := map[string]struct {
		want    string
		entries func(outside string) []entry
	}{
		"a file as the folder": {noFolder, func(string) []entry { return []entry{{"f/0", tar.TypeReg, ""}} }},
		"a file as the folder, by a path back to it": {noFolder, func(string) []entry {
			return []entry{{"f/0/x/..", tar.TypeReg, ""}}
		}},
		"a link as the folder, written through": {noFolder, func(outside string) []entry {
			return []entry{{"f/0", tar.TypeSymlink, outside}, {"f/0/planted", tar.TypeReg, ""}}
		}},
		"a link as a worktree's folder, written through": {noFolder, func(outside string) []entry {
			return []entry{{"f/0/", tar.TypeDir, ""}, {"w/0", tar.TypeSymlink, outside}, {"w/0/planted", tar.TypeReg, ""}}
		}},
		"a link in the folder, written through by a path around a folder that is not there": {throughLink, func(outside string) []entry {
			return []entry{{"f/0/", tar.TypeDir, ""}, {"f/0/link", tar.TypeSymlink, outside}, {"f/0/x/../link/planted", tar.TypeReg, ""}}
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(root, "outside")
			if err := os.Mkdir(outside, 0o755); err != nil {
				t.Fatal(err)
			}
			folder := filepath.Join(root, "shop")
			m := Manifest{Folders: []string{folder}, Worktrees: []Worktree{{Path: filepath.Join(folder+".worktrees", "ann-1"), Of: folder}}}
			if err := unpackOf(m, c.entries(outside)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v", err)
			}
			if left, _ := os.ReadDir(root); len(left) != 1 {
				t.Fatalf("left behind: %v", left)
			}
			if in, _ := os.ReadDir(outside); len(in) != 0 {
				t.Fatalf("written through the link: %v", in)
			}
		})
	}
}

// A file the source says its working tree removed is removed in the folder, never behind a link the checkout put there.
func TestAFileSaidRemovedBehindALinkStays(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	write(t, map[string]string{filepath.Join(outside, "theirs.txt"): "theirs\n", filepath.Join(dir, "gone.txt"): "x\n",
		filepath.Join(dir, "sub", "gone.txt"): "x\n"})
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := removeAll(dir, []string{"link/theirs.txt", "x/../link/theirs.txt", "gone.txt", "sub/gone.txt", "never.txt"}); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(outside, "theirs.txt")) != "theirs\n" {
		t.Fatal("a file outside the folder was removed")
	}
	for _, rel := range []string{"gone.txt", filepath.Join("sub", "gone.txt")} {
		if _, err := os.Lstat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s is still there", rel)
		}
	}
}

// A folder's own entry that is a folder is how every whole folder arrives.
func TestAStreamWithTheFoldersOwnEntryPutsItInPlace(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "notes")
	if err := unpackOf(Manifest{Folders: []string{folder}}, []entry{{"f/0/./", tar.TypeDir, ""}, {"f/0/a.txt", tar.TypeReg, ""}}); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(folder, "a.txt")) != "x" {
		t.Fatal("the folder did not arrive")
	}
}
