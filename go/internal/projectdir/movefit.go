package projectdir

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// fit is whether this machine, as the target of a move, can take what m plans, read only: each path is clean and free, can be made
// (its nearest folder that exists is one this machine may write in), and the first folder's disk, where the copy is staged, has room for
// size bytes and holds each worktree's place too. It runs before anything of the move is held or stopped, so a refusal costs the
// project nothing.
func fit(m Manifest, size int64, machine string) error {
	var stagingDev uint64
	var stagingFree int64
	for i, p := range m.Paths() {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return refuse("manifest", "%s is not a clean absolute path", p)
		}
		if _, err := os.Lstat(p); err == nil {
			return refuse("", "%s is there already on %s: move or remove it there first", p, machine)
		} else if !os.IsNotExist(err) && !errors.Is(err, unix.ENOTDIR) { // a file where a folder should be is found below
			return refuse("", "%s could not be read on %s: %v", p, machine, err)
		}
		above, err := existingFolder(filepath.Dir(p))
		if err != nil {
			return refuse("", "%s cannot be made on %s: %v", p, machine, err)
		}
		if unix.Access(above, unix.W_OK|unix.X_OK) != nil {
			return refuse("", "%s cannot be made on %s: %s is not writable there. A moved project keeps its path, so that place must be open on both machines (a path under another user's home folder is not).", p, machine, above)
		}
		dev, free, err := diskOf(above)
		if err != nil {
			return refuse("", "the disk at %s could not be read on %s: %v", above, machine, err)
		}
		if i == 0 {
			stagingDev, stagingFree = dev, free
		} else if dev != stagingDev {
			return refuse("", "%s would be on another disk than %s on %s, and the copy of a worktree is staged beside the first folder and cannot cross disks: put them on one disk", p, m.Folders[0], machine)
		}
	}
	if size > stagingFree {
		return refuse("", "%s has %.1f GB free where the project goes and the copy takes up to %.1f GB: free some room first", machine, float64(stagingFree)/1e9, float64(size)/1e9)
	}
	return nil
}

// diskOf is the disk dir is on and the bytes free on it for this user.
func diskOf(dir string) (dev uint64, free int64, err error) {
	var st unix.Stat_t
	var fs unix.Statfs_t
	if err := unix.Stat(dir, &st); err != nil {
		return 0, 0, err
	}
	if err := unix.Statfs(dir, &fs); err != nil {
		return 0, 0, err
	}
	return uint64(st.Dev), int64(fs.Bavail) * int64(fs.Bsize), nil
}

// existingFolder is the nearest folder at or above dir that exists; an error when that is no folder.
func existingFolder(dir string) (string, error) {
	for {
		fi, err := os.Stat(dir)
		switch {
		case err == nil && fi.IsDir():
			return dir, nil
		case err == nil:
			return "", fmt.Errorf("%s is not a folder", dir)
		case !os.IsNotExist(err):
			return "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no folder above it exists")
		}
		dir = parent
	}
}

// sizeOfPlan is the bytes the stream of m would hold when everything is sent whole (no folder cloned): the most a move can need.
func sizeOfPlan(folders []string, machine string) (Manifest, int64, error) {
	c := &carrying{scan: map[string]ignored{}}
	defer c.done()
	m, err := plan(folders, machine, c.scan)
	if err != nil {
		return m, 0, err
	}
	if err := c.prepare(m, nil); err != nil {
		return m, 0, err
	}
	var size int64
	return m, size, writeAll(nil, m, &size, c)
}

// Preflight asks of both machines what a move of folders from one to the other needs, read only, before anything is held or stopped: the
// source plans it (and says how many bytes it would send whole), the target says whether it can make each path and take that much. A
// refusal says which machine could not and why.
func Preflight(from, to Remote, folders []string) error {
	planned, err := from.Project("plan", map[string]any{"folders": folders, "bytes": true}, PackWait)
	if err != nil {
		return fmt.Errorf("%s could not pack it: %w", from.Name(), err)
	}
	if _, err := to.Project("fit", map[string]any{"manifest": planned["manifest"], "bytes": planned["bytes"]}, PieceWait); err != nil {
		return fmt.Errorf("%s cannot take it: %w", to.Name(), err)
	}
	return nil
}

// servePlan answers "plan": the manifest of folders, and with p's "bytes" true what a whole send of it would hold.
func servePlan(p map[string]any, folders []string, machine string) (map[string]any, error) {
	if sized, _ := p["bytes"].(bool); sized {
		m, size, err := sizeOfPlan(folders, machine)
		if err != nil {
			return nil, err
		}
		return map[string]any{"manifest": m, "bytes": size}, nil
	}
	m, err := plan(folders, machine, nil)
	if err != nil {
		return nil, err
	}
	return map[string]any{"manifest": m}, nil
}

// serveFit answers "fit": whether this machine takes the manifest plan answered, and as many bytes as p's "bytes".
func serveFit(p map[string]any, machine string) (map[string]any, error) {
	var m Manifest
	b, _ := json.Marshal(p["manifest"])
	if err := json.Unmarshal(b, &m); err != nil || len(m.Folders) == 0 {
		return nil, refuse("manifest", "manifest is what plan answered")
	}
	if err := fit(m, countOf(p["bytes"]), machine); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}
