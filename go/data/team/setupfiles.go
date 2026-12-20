package team

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// treeFiles is each file under root (root itself when it is a file) by its path under root: no dot name, and a link only when it is to
// a file inside root, so a link to a folder (a loop) or out of the folder (a key file elsewhere) is passed over.
func treeFiles(root string) map[string]string {
	out := map[string]string{}
	st, err := os.Stat(root)
	if err != nil {
		return out
	}
	if !st.IsDir() {
		out["."] = root
		return out
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return out
	}
	_ = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != real && strings.HasPrefix(d.Name(), ".") { // .env, .git: not part of what is brought
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			to, err := filepath.EvalSymlinks(p)
			if err != nil || !strings.HasPrefix(to, real+string(filepath.Separator)) {
				return nil // a link out of the folder is not copied as what it points at
			}
			if st, err := os.Stat(to); err != nil || !st.Mode().IsRegular() {
				return nil
			}
		} else if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(real, p)
		out[rel] = p
		return nil
	})
	return out
}

// treeHash is a hash of the files under root and what they hold; "" when root is not there.
func treeHash(root string) string {
	if _, err := os.Stat(root); err != nil {
		return ""
	}
	files := treeFiles(root)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		b, err := os.ReadFile(files[n])
		if err != nil {
			continue
		}
		sum := sha256.Sum256(b)
		h.Write([]byte(n + "\x00" + hex.EncodeToString(sum[:]) + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// copyTree copies the file or folder src to dst, which must not be there, by way of a temporary name beside dst so a failed copy leaves
// nothing at dst. Files keep their permission bits; links are copied as what they point at (treeFiles).
func copyTree(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return errors.New("already there")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if !st.IsDir() {
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		return writeFileAtomic(dst, b, st.Mode().Perm())
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".bring-")
	if err != nil {
		return err
	}
	for rel, p := range treeFiles(src) {
		fst, err := os.Stat(p)
		if err == nil {
			err = os.MkdirAll(filepath.Join(tmp, filepath.Dir(rel)), 0o755)
		}
		var b []byte
		if err == nil {
			b, err = os.ReadFile(p)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(tmp, rel), b, fst.Mode().Perm())
		}
		if err != nil {
			os.RemoveAll(tmp)
			return err
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	return nil
}

// writeFileAtomic replaces path with b in one step.
func writeFileAtomic(path string, b []byte, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), perm)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
