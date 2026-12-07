package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// rootsFresh is how long the folders of workspaces on runners are read once for: a git run reads them, and they change only when a
// workspace is made, moved or given a folder.
const rootsFresh = 2 * time.Second

// root is a folder of a workspace on a runner, and that runner.
type root struct{ dir, node string }

type rootsCache struct {
	mu    sync.Mutex
	roots []root
	at    time.Time
}

// Where is the machine dir is on (gitrun.Where): the runner whose workspace holds it, by the workspace's folder, its added folders and
// its worktrees' folder; nil for a folder of none of them, which is the master's own.
func (r *Registry) Where(dir string) (gitrun.Machine, error) {
	if !filepath.IsAbs(dir) {
		return nil, nil
	}
	roots, err := r.remoteRoots()
	if err != nil {
		return nil, errors.New("the machine of " + dir + " could not be read: " + err.Error())
	}
	dir = filepath.Clean(dir)
	node, deepest := "", 0
	for _, rt := range roots {
		if (dir == rt.dir || strings.HasPrefix(dir, rt.dir+"/")) && len(rt.dir) > deepest {
			node, deepest = rt.node, len(rt.dir)
		}
	}
	if node == "" {
		return nil, nil
	}
	if _, err := r.Runner(node); err != nil {
		return nil, errors.New(r.nodeName(node) + " is offline")
	}
	return disk{r, node}, nil
}

// MachineOf is the runner dir is on (Where), "" for a folder of the master's own, or why that runner cannot be reached.
func (r *Registry) MachineOf(dir string) (string, error) {
	m, err := r.Where(dir)
	if err != nil || m == nil {
		return "", err
	}
	return m.(disk).node, nil
}

// remoteRoots are the folders of the workspaces on runners, read at most every rootsFresh; the last read stands while a new one fails.
func (r *Registry) remoteRoots() ([]root, error) {
	c := &r.roots
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < rootsFresh {
		return c.roots, nil
	}
	roots, err := r.readRoots()
	if err != nil {
		if c.at.IsZero() {
			return nil, err
		}
		return c.roots, nil
	}
	c.roots, c.at = roots, time.Now()
	return roots, nil
}

func (r *Registry) readRoots() ([]root, error) {
	rows, err := r.DB.QueryContext(context.Background(),
		"SELECT name, folder, added_folders, machine FROM workspaces WHERE machine IS NOT NULL AND machine NOT IN ('', ?)", r.Self)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []root
	for rows.Next() {
		var name, folder, added, machine string
		if err := rows.Scan(&name, &folder, &added, &machine); err != nil {
			return nil, err
		}
		var more []string
		if err := json.Unmarshal([]byte(added), &more); err != nil && r.Log != nil {
			r.Log("workspace %s: its added folders are not read: %v", name, err)
		}
		for _, f := range append([]string{folder}, more...) {
			if f == "" {
				continue
			}
			f = filepath.Clean(f)
			for _, d := range []string{f, worktreepaths.Dir(f), f + ".worktrees"} {
				out = append(out, root{d, machine})
			}
		}
	}
	return out, rows.Err()
}
