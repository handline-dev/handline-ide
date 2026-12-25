package sessionrpc

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

// createFolders are workspace.create's folders and setups params. extra are the other folders, in order, each checked on its machine (on,
// nil for this one) and kept as its git top or the plain folder itself; setups are by kept path, a key being folder (whose top is top) or
// one of folders, as given or as kept.
func createFolders(p map[string]any, on projectdir.Remote, folder, top string) (extra []string, setups map[string]worktreesetup.Setup, err error) {
	given := map[string]string{} // each folder as the caller wrote it, to its kept path
	if folder != "" {
		given[folder] = top
	}
	if v, in := p["folders"]; in && v != nil {
		l, ok := v.([]any)
		if !ok {
			return nil, nil, rpc.BadParam("folders is a list of folders", "folders")
		}
		for _, x := range l {
			f, ok := x.(string)
			if !ok || strings.TrimSpace(f) == "" {
				return nil, nil, rpc.BadParam("folders is a list of folders", "folders")
			}
			kept, _, err := checkFolder(on, f)
			if err != nil {
				return nil, nil, err
			}
			for _, at := range append([]string{top}, extra...) {
				if at != "" && team.SameFolder(at, kept) {
					return nil, nil, rpc.BadParam(fmt.Sprintf("folders: %s and %s are one folder or one holds the other", at, kept), "folders")
				}
			}
			given[f] = kept
			extra = append(extra, kept)
		}
	}
	setups, err = createSetups(p, given)
	return extra, setups, err
}

// createSetups are workspace.create's setups param: a folder's worktree setup keyed by its path, which is folder or one of folders as
// given or as kept (given maps those). A setup repo.set would refuse is refused here, naming its folder.
func createSetups(p map[string]any, given map[string]string) (map[string]worktreesetup.Setup, error) {
	out := map[string]worktreesetup.Setup{}
	v, in := p["setups"]
	if !in || v == nil {
		return out, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, rpc.BadParam("setups is an object of setups keyed by folder", "setups")
	}
	for path, raw := range m {
		top, named := given[path]
		if !named {
			for _, kept := range given {
				named = named || kept == path
			}
			top = path
		}
		if !named {
			return nil, rpc.BadParam(fmt.Sprintf("setups names %q, which is not folder or one of folders", path), "setups")
		}
		obj, ok := raw.(map[string]any)
		if !ok {
			return nil, rpc.BadParam("a setup is an object with script and copy", "setups")
		}
		s := worktreesetup.Setup{Copy: []string{}}
		if x, in := obj["script"]; in && x != nil {
			script, ok := x.(string)
			if !ok {
				return nil, rpc.BadParam("a setup's script is text", "setups")
			}
			s.Script = strings.TrimSpace(script)
		}
		if x, in := obj["copy"]; in && x != nil {
			l, ok := x.([]any)
			if !ok {
				return nil, rpc.BadParam("a setup's copy is a list of paths", "setups")
			}
			for _, y := range l {
				entry, ok := y.(string)
				if !ok {
					return nil, rpc.BadParam("a setup's copy is a list of paths", "setups")
				}
				s.Copy = append(s.Copy, strings.TrimSpace(entry))
			}
		}
		if _, twice := out[top]; twice {
			return nil, rpc.BadParam(fmt.Sprintf("setups names %s twice", top), "setups")
		}
		if err := worktreesetup.Check(s); err != nil {
			return nil, rpc.BadParam(fmt.Sprintf("the setup of %s: %s", top, err.Error()), "setups")
		}
		out[top] = s
	}
	return out, nil
}

// keepFolders adds folders to workspace ws (its key) and keeps each setup for machine (the workspace's, "" for this one), so the lead's
// first worktree gets them. A member names the paths of a workspace on their own machine, so a setup is never kept by its path alone.
func (e *Env) keepFolders(ws, machine string, folders []string, setups map[string]worktreesetup.Setup) error {
	for _, f := range folders {
		if err := e.Roster.AddFolder(ws, f); err != nil {
			return fmt.Errorf("folder %s was not added: %w", f, err)
		}
	}
	st := protected.New(e.Home)
	for _, path := range slices.Sorted(maps.Keys(setups)) {
		if err := worktreesetup.Put(st, machine, path, setups[path]); err != nil { // checked before the operation: only the store can fail here
			return fmt.Errorf("the setup of %s was not kept: %w", path, err)
		}
	}
	return nil
}
