package nodes

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// agentFiles is node.agent_files: the agent's memory and handoff note as its session on the runner wrote them.
func (r *Registry) agentFiles(c *rpc.Conn, p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	if r.HoldMemory != nil && agent != "" {
		release, err := r.HoldMemory(agent)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	if _, err := r.linkNode(c, agent); err != nil {
		return nil, err
	}
	files, err := homefiles.FromWire(p["files"])
	if err != nil {
		return nil, rpc.BadRequestError(err.Error(), "files", rpc.InvalidParams)
	}
	deleted := homefiles.Strings(p["deleted"])
	ok := func(rel string) bool { return rel == "handoff.md" || strings.HasPrefix(rel, "memory/") }
	for _, f := range files {
		if !ok(f.Path) {
			return nil, rpc.Refused(f.Path+" is not the agent's memory or handoff note", "path", "")
		}
	}
	for _, d := range deleted {
		if !ok(d) {
			return nil, rpc.Refused(d+" is not the agent's memory or handoff note", "path", "")
		}
	}
	memory, err := r.memoryDir(agent)
	if err != nil {
		return nil, err
	}
	// The memory goes to the folder the session was launched with, its own or the agent's a temp was hired from; the note to its own.
	var memFiles, noteFiles []homefiles.File
	for _, f := range files {
		if strings.HasPrefix(f.Path, "memory/") {
			memFiles = append(memFiles, f)
		} else {
			noteFiles = append(noteFiles, f)
		}
	}
	var memGone, noteGone []string
	for _, d := range deleted {
		if strings.HasPrefix(d, "memory/") {
			memGone = append(memGone, d)
		} else {
			noteGone = append(noteGone, d)
		}
	}
	for _, to := range []struct {
		dir   string
		files []homefiles.File
		gone  []string
	}{{filepath.Dir(memory), memFiles, memGone}, {paths.AgentDir(r.Home, agent), noteFiles, noteGone}} {
		if len(to.files)+len(to.gone) == 0 {
			continue
		}
		if err := os.MkdirAll(to.dir, 0o755); err != nil { // a temp's own folder has no file until its first note
			return nil, err
		}
		if err := homefiles.Apply(to.dir, to.files, to.gone); err != nil {
			return nil, rpc.Refused(err.Error(), "path", "")
		}
	}
	return map[string]any{"accepted": true}, nil
}

// personOf is the person agent works for, by key, "" for no agent.
func (r *Registry) personOf(agent string) (string, error) {
	key := paths.AgentKey(r.Home, agent)
	if key == "" {
		return "", nil
	}
	if person, err := team.RunAs(r.DB, key); err != nil || person != "" { // a task another person took over runs as them
		return person, err
	}
	return addr.OwnerOf(r.DB, key)
}

// memoryDir is the memory folder agent's sessions work with: its own (a person's seat's too), or for a temp the agent's it was hired from
// (lifecycle.MemoryDir).
func (r *Registry) memoryDir(agent string) (string, error) {
	knows, err := paths.LearnsAs(r.DB, paths.AgentKey(r.Home, agent))
	if err != nil {
		return "", err
	}
	if knows == "" {
		knows = agent
	}
	return filepath.Join(paths.AgentDir(r.Home, knows), "memory"), nil
}
