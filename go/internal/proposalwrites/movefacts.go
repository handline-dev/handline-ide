package proposalwrites

import (
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/sysres"
)

// moveFacts is what the card of an agent's workspace.move shows beside its label, read when the card is made and kept as it was then:
// the workspace's name, the names of the two machines, the agents that pause, and how many folders and worktrees it holds. Nothing for
// another method, or for a workspace or machine that does not exist (the call is refused when the owner approves it).
func (e *Env) moveFacts(method string, params map[string]any) map[string]any {
	if method != "workspace.move" {
		return nil
	}
	workspace, _ := params["workspace"].(string)
	target, _ := params["machine"].(string)
	w, found, err := team.WorkspaceToMove(e.DB, workspace)
	if err != nil || !found {
		return nil
	}
	machineName := func(node string) string {
		name, err := db.NodeName(e.DB, node, sysres.MachineName())
		if err != nil || name == "" {
			return node
		}
		return name
	}
	var agents []string
	if keys, err := team.AgentsOfWorkspace(e.DB, w.ID); err == nil {
		for _, key := range keys {
			if _, name, err := paths.AgentNamed(e.DB, key); err == nil && name != "" {
				agents = append(agents, name)
			}
		}
	}
	folders, _ := team.FoldersOf(w.Folder, w.AddedFolders)
	facts := map[string]any{
		"move.workspace": w.Name, "move.from": machineName(w.Machine), "move.to": machineName(target),
		"move.agents": strings.Join(agents, ","), "move.folders": strconv.Itoa(len(folders)),
		"move.worktrees": strconv.Itoa(projectdir.WorktreeCount(folders)),
	}
	return facts
}
