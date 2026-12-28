package nodes

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/workbundle"
)

// noteWorks keeps the work each session placed on node (placed: agent to handle) reports.
func (r *Registry) noteWorks(node string, sessions []runner.BeatSession, placed map[string]string) {
	for _, s := range sessions {
		if placed[s.Agent] == s.Handle {
			r.noteWork(node, s)
		}
	}
}

// noteWork keeps what a session placed on node says it has committed as the work its claim's copy is pulled to (workcopy.Puller): the task
// the agent holds now, at its claim.
func (r *Registry) noteWork(node string, s runner.BeatSession) {
	if s.Work == nil || s.Work.Repo == "" || !workbundle.ObjectName(s.Work.SHA) {
		return
	}
	task, held, err := db.CurrentTask(r.DB, s.Agent)
	if err != nil || !held || task == 0 {
		return
	}
	claim, _, _, _, err := workrefs.Current(r.DB, task)
	if err == nil {
		err = workrefs.NoteReported(r.DB, task, claim, node, s.Agent, s.Work.Repo, s.Work.SHA)
	}
	if err != nil {
		r.log("nodes: the work %s reported was not kept: %v", s.Agent, err)
	}
}
