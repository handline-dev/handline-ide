package wsmove

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// cloneWait is how long a move waits on one clone on the target: the clone's own limit and the call's way there and back.
const cloneWait = projectdir.CloneLimit + 30*time.Second

// moveOffline moves w off from, a machine offline, to to: no turn there can end, so none is waited on. Each of w's folders is cloned
// on to at the same path from the remote from last said it has; one with none stays behind and is named, and a main folder with none
// is refused, as its only copy is on from. Once cloned, the workspace's machine is set and its agents' sessions on from are taken
// back, each task in progress given a comment naming its branch's last pushed commit; their next sessions start on to. Nothing on from
// is removed: when it comes back, its sessions of w stop and their unpushed work goes to rescue branches, as a reclaim's do.
func (m *Mover) moveOffline(w team.MovingWorkspace, from, to, fromName, toName string) (string, error) {
	if why := m.down(to, toName); why != "" {
		return "", rpc.Refused(why+": "+w.Name+" can move there when it is back.", "state", "")
	}
	dst, err := m.machine(to)
	if err != nil {
		return "", rpc.Refused(toName+" is offline: "+w.Name+" can move there when it is back.", "state", "")
	}
	folders, err := team.FoldersOf(w.Folder, w.AddedFolders)
	if err != nil {
		return "", err
	}
	if len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return !filepath.IsAbs(f) }) {
		return "", rpc.Refused(w.Name+" has no folder to move.", "state", "")
	}
	origins, err := team.OriginsOf(m.DB, w.ID)
	if err != nil {
		return "", err
	}
	if origins[folders[0]] == "" {
		return "", rpc.Refused(fmt.Sprintf("%s has no remote: its only copy is on %s.", w.Name, fromName), "state", "")
	}
	agents, err := m.agentsOf(w.ID)
	if err != nil {
		return "", err
	}
	if !m.begin(w.ID) {
		return "", rpc.Refused(w.Name+" is moving already.", "state", "")
	}
	defer m.end(w.ID)
	key := actor.Key(actor.Workspace, w.ID)
	m.Hold(key, fmt.Sprintf("%s is moving to %s", w.Name, toName))
	defer m.Unhold(key)
	m.log("wsmove: %s: moving from %s, offline, to %s from its remote", w.Name, fromName, toName)
	var cloned, left []string
	for _, f := range folders {
		url := origins[f]
		if url == "" {
			left = append(left, f)
			continue
		}
		if _, err := dst.Project("clone", map[string]any{"url": url, "path": f}, cloneWait); err != nil {
			if len(cloned) > 0 {
				_, _ = dst.Project("remove", map[string]any{"paths": cloned}, projectdir.PieceWait)
			}
			m.log("wsmove: %s: the clone of %s failed: %v", w.Name, f, err)
			return "", rpc.Refused(fmt.Sprintf("The clone on %s failed, so %s stays on %s: %v", toName, w.Name, fromName, err), "state", "")
		}
		cloned = append(cloned, f)
	}
	if err := team.SetWorkspaceMachine(m.DB, w.ID, to); err != nil {
		_, _ = dst.Project("remove", map[string]any{"paths": cloned}, projectdir.PieceWait)
		return "", err
	}
	var late string
	if m.Reclaim != nil {
		if err := m.Reclaim(from, fmt.Sprintf("%s moved to %s while it was offline", w.Name, toName), agents); err != nil {
			m.log("wsmove: %s: its sessions on %s not taken back yet, the reclaim sweep will: %v", w.Name, fromName, err)
			late = fmt.Sprintf(" Its agents' sessions on %s are not taken back yet: they start on %s once the reclaim sweep takes them back.", fromName, toName)
		}
	}
	if s, ok := m.Sessions(); ok {
		for _, a := range agents {
			s.Forget(a)
		}
	}
	m.log("wsmove: %s: moved to %s from its remote", w.Name, toName)
	said := fmt.Sprintf("%s moved to %s from its remote: its agents' next sessions start there from their handoffs and their branches' last pushed commits. Work not pushed from %s stays there.",
		w.Name, toName, fromName)
	said += late
	if len(left) > 0 {
		said += fmt.Sprintf(" %s has no remote, so it stays on %s.", strings.Join(left, ", "), fromName)
	}
	return said, nil
}
