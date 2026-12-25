package wsmove

import (
	"path/filepath"
	"slices"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
)

// reapEvery is how often the sweep has each machine reap the temporary folders a move left: as long as a stream may sit idle, which is
// as long as one of those folders may still be in use by a process that is alive.
const reapEvery = projectdir.StreamIdle

// reapTemps asks every machine of the cluster that is up to remove the temporary folders (staged, cloned into, bundled) that no live
// process made and none of a running move names: those beside the project paths of the workspaces that do not move now, and beside what
// moves made on a target or left on a source. A machine too old to know the op, or not answering, is asked again at the next round.
func (m *Mover) reapTemps() {
	now := m.now()
	m.liveMu.Lock()
	due := now.Sub(m.reapedAt) >= reapEvery
	if due {
		m.reapedAt = now
	}
	m.liveMu.Unlock()
	if !due {
		return
	}
	dirs, err := m.tempDirs()
	if err != nil {
		m.log("wsmove: the folders to reap are not known: %v", err)
		return
	}
	ids, err := team.NodeIDs(m.DB)
	if err != nil {
		m.log("wsmove: the machines to reap are not known: %v", err)
		return
	}
	for _, node := range ids {
		if node != m.Self && !m.state(node).Up {
			continue
		}
		on, err := m.machine(node)
		if err != nil {
			continue
		}
		got, err := on.Project("reap", map[string]any{"dirs": dirs}, projectdir.PieceWait)
		if err != nil {
			m.log("wsmove: %s did not reap what moves left: %v", node, err)
			continue
		}
		if removed, _ := got["removed"].([]any); len(removed) > 0 {
			m.log("wsmove: removed %d folders a move left on %s", len(removed), node)
		}
	}
}

// tempDirs are the folders to look in: beside each project path of a workspace with no running move, and beside the paths moves made or
// left (those of a running move are left alone).
func (m *Mover) tempDirs() ([]string, error) {
	running, err := actions.Of(m.DB, kind, actions.Running)
	if err != nil {
		return nil, err
	}
	moving := map[int64]bool{}
	for _, row := range running {
		moving[workspaceOf(row)] = true
	}
	all, err := team.FolderColumns(m.DB)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, w := range all {
		if moving[w.ID] {
			continue
		}
		folders, err := team.FoldersOf(w.Folder, w.AddedFolders)
		if err != nil {
			continue
		}
		for _, f := range folders {
			dirs = append(dirs, filepath.Dir(f))
		}
	}
	rows, err := actions.Of(m.DB, kind)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.State == actions.Running {
			continue
		}
		f := factsOf(row)
		for _, p := range append(slices.Clone(f.Made), f.OldCopy...) {
			dirs = append(dirs, filepath.Dir(p))
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs), nil
}
