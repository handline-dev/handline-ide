package runner

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/handline/handline/go/kit/atomicfile"
)

// The work of a session that was taken back is kept on a local branch of its repository here (rescueBranch) and recorded in a file of
// its own, since the session is forgotten at once: the heartbeat lists it until the main computer says it holds the commit, and
// runner.work.pull serves it from the branch by that commit. It is never pushed.

// rescuedWork is one rescue: the agent that made the work, the repository folder as this machine has it, the branch and its commit.
type rescuedWork struct {
	Agent   string `json:"agent"`
	Session string `json:"session,omitempty"`
	Repo    string `json:"repo"`
	Branch  string `json:"branch"`
	SHA     string `json:"sha"`
}

// RescuedFile is where a runner keeps the rescues the main computer has not copied yet.
func RescuedFile(home string) string { return filepath.Join(home, "rescued.json") }

func loadRescued(home string) ([]rescuedWork, error) {
	b, err := os.ReadFile(RescuedFile(home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []rescuedWork
	return list, json.Unmarshal(b, &list)
}

// loadedRescues reads the file on first use; the caller holds r.mu. A file that cannot be read is logged and begins the list empty.
func (r *Runner) loadedRescues() {
	r.rescuedRead.Do(func() {
		list, err := loadRescued(r.cfg.Home)
		if err != nil {
			r.cfg.Log("runner: %s could not be read, so no rescue is listed from it: %v", RescuedFile(r.cfg.Home), err)
		}
		r.rescued = append(list, r.rescued...)
	})
}

// keepRescued records the rescue of agent's work: branch of the repository folder repo, at sha.
func (r *Runner) keepRescued(w rescuedWork) {
	r.mu.Lock()
	r.loadedRescues()
	if !slices.Contains(r.rescued, w) {
		r.rescued = append(r.rescued, w)
	}
	err := r.saveRescued()
	r.mu.Unlock()
	if err != nil {
		r.cfg.Log("runner: the rescue of %s could not be kept: %v", w.Agent, err)
	}
	r.beatSoon()
}

// dropRescued forgets the rescues the main computer says it holds. The branch stays in the repository.
func (r *Runner) dropRescued(held []HeldRescue) {
	if len(held) == 0 {
		return
	}
	r.mu.Lock()
	r.loadedRescues()
	before := len(r.rescued)
	r.rescued = slices.DeleteFunc(r.rescued, func(w rescuedWork) bool {
		return w.Session != "" && slices.Contains(held, HeldRescue{Session: w.Session, SHA: w.SHA})
	})
	var err error
	if len(r.rescued) != before {
		err = r.saveRescued()
	}
	r.mu.Unlock()
	if err != nil {
		r.cfg.Log("runner: the rescues copied could not be forgotten: %v", err)
	}
}

// saveRescued writes the list; the caller holds r.mu.
func (r *Runner) saveRescued() error {
	if len(r.rescued) == 0 {
		if err := os.Remove(RescuedFile(r.cfg.Home)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(r.rescued)
	if err != nil {
		return err
	}
	return atomicfile.Write(RescuedFile(r.cfg.Home), string(b))
}

// rescueOf is the rescue of agent's work at sha.
func (r *Runner) rescueOf(agent, sha string) (rescuedWork, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loadedRescues()
	for _, w := range r.rescued {
		if w.Agent == agent && w.SHA == sha {
			return w, true
		}
	}
	return rescuedWork{}, false
}

// keepRescuedBranch records branch, the rescue of folder, to be copied to the main computer by its commit.
func (r *Runner) keepRescuedBranch(agent, sessionID, folder, branch string) {
	sha, err := r.gitOut("-C", folder, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}")
	if err == nil && sha != "" {
		var common string
		if common, err = r.gitOut("-C", folder, "rev-parse", "--path-format=absolute", "--git-common-dir"); err == nil && common != "" {
			r.keepRescued(rescuedWork{Agent: agent, Session: sessionID, Repo: filepath.Dir(common), Branch: branch, SHA: sha})
			return
		}
	}
	r.cfg.Log("runner: the rescue %s of %s could not be listed, so the main computer will not copy it: %v", branch, agent, err)
}

// rescuedNow is the rescues a heartbeat lists.
func (r *Runner) rescuedNow() []BeatRescue {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loadedRescues()
	var out []BeatRescue
	for _, w := range r.rescued {
		out = append(out, BeatRescue{Agent: w.Agent, Session: w.Session, Repo: w.Repo, SHA: w.SHA})
	}
	return out
}

// keepRescuesHeld forgets the rescues a heartbeat's answer says the main computer holds.
func (r *Runner) keepRescuesHeld(raw any) {
	list, _ := raw.([]any)
	var held []HeldRescue
	for _, v := range list {
		if entry, ok := v.(map[string]any); ok {
			session, _ := entry["session"].(string)
			sha, _ := entry["sha"].(string)
			if session != "" && sha != "" {
				held = append(held, HeldRescue{Session: session, SHA: sha})
			}
		}
	}
	r.dropRescued(held)
}
