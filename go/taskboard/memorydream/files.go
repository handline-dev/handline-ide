package memorydream

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"syscall"
)

const (
	indexName  = "MEMORY.md"
	indexLimit = 1 << 20
)

var memoryName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+(/[a-zA-Z0-9_.-]+)*\.md$`)

type source struct {
	name string
	size int64
}

type snapshot struct {
	files []source
	index string
	stamp int64
}

// openMemory refuses a folder redirected outside the agent's directory.
func openMemory(home *os.Root, folder string) (*os.Root, error) {
	before, err := home.Lstat(folder)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() {
		return nil, fmt.Errorf("memory folder is not a directory")
	}
	root, err := home.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	after, err := root.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		root.Close()
		return nil, fmt.Errorf("memory folder changed while opening")
	}
	return root, nil
}

func scan(root *os.Root) (snapshot, error) {
	var result snapshot
	hash := sha256.New()
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if (name != "." && strings.HasPrefix(path.Base(name), ".")) || name == "archive" {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !memoryName.MatchString(name) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%q %d %d\n", name, info.Size(), info.ModTime().UnixNano())
		if name == indexName {
			result.index, err = read(root, name, indexLimit)
			return err
		}
		result.files = append(result.files, source{name, info.Size()})
		return nil
	})
	result.stamp = int64(binary.LittleEndian.Uint64(hash.Sum(nil)))
	return result, err
}

func read(root *os.Root, name string, limit int64) (string, error) {
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return "", fmt.Errorf("%s exceeds the memory read budget or is not a regular file", name)
	}
	contents, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(contents)) > limit {
		return "", fmt.Errorf("%s grew past the memory read budget", name)
	}
	return string(contents), err
}
