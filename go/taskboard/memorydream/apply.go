package memorydream

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"time"
)

// publish archives old versions before replacing a file. Until the new index is
// published, every old link still works. The removed topics move last, so even
// an interrupted publish leaves the index readable and the originals available.
func publish(root *os.Root, before snapshot, change changes, now time.Time, rename func(string, string) error) error {
	if len(change.rewrites)+len(change.archive) == 0 && before.index == change.index {
		return nil
	}
	day := path.Join("archive", now.Format(time.DateOnly))
	if err := root.MkdirAll(day, 0o700); err != nil {
		return err
	}
	saved := path.Join(day, rand.Text())
	staged := path.Join(saved, ".staged")
	if err := root.MkdirAll(staged, 0o700); err != nil {
		return err
	}
	defer func() { _ = root.RemoveAll(staged) }()

	var writes []string
	for name := range change.rewrites {
		writes = append(writes, name)
	}
	slices.Sort(writes)
	if before.index != change.index {
		writes = append(writes, indexName)
	}
	for _, name := range writes {
		if err := root.MkdirAll(path.Join(staged, path.Dir(name)), 0o700); err != nil {
			return err
		}
		if err := root.MkdirAll(path.Join(saved, path.Dir(name)), 0o700); err != nil {
			return err
		}
		body := change.rewrites[name]
		if name == indexName {
			body = change.index
		}
		info, err := root.Lstat(name)
		mode := fs.FileMode(0o600)
		switch {
		case err == nil && info.Mode().IsRegular():
			mode = info.Mode().Perm()
			original, err := read(root, name, indexLimit)
			if err != nil {
				return err
			}
			if err := root.WriteFile(path.Join(saved, name), []byte(original), mode); err != nil {
				return err
			}
		case name != indexName || !errors.Is(err, fs.ErrNotExist):
			return errors.New("memory changed while staging")
		}
		if err := root.WriteFile(path.Join(staged, name), []byte(body), mode); err != nil {
			return err
		}
	}
	for _, name := range change.archive {
		if err := root.MkdirAll(path.Join(saved, path.Dir(name)), 0o700); err != nil {
			return err
		}
	}
	for _, name := range writes {
		if err := rename(path.Join(staged, name), name); err != nil {
			return err
		}
	}
	for _, name := range change.archive {
		if err := rename(name, path.Join(saved, name)); err != nil {
			return err
		}
	}
	return nil
}
