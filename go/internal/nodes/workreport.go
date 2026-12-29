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

// Rescue is the work of a session taken back that node holds on a local branch: the claim it belongs to, as the main computer last knew
// the agent's work, and what to copy.
type Rescue struct {
	Task, Claim int64
	Node, Agent string
	Repo, SHA   string
}

// noteRescues keeps the rescues node's heartbeat lists, each with the claim its agent's work was last reported for (else the claim of the
// task the agent holds), and returns the commits the main computer already holds under that claim's ref, which the runner then forgets.
func (r *Registry) noteRescues(node string, listed []runner.BeatRescue) []string {
	var keep []Rescue
	held := []string{}
	for _, e := range listed {
		if e.Repo == "" || !workbundle.ObjectName(e.SHA) {
			continue
		}
		task, claim, found, err := workrefs.ClaimReportedBy(r.DB, node, e.Agent)
		if err == nil && !found {
			var cur int64
			if t, held, cerr := db.CurrentTask(r.DB, e.Agent); cerr == nil && held && t != 0 {
				if cur, _, _, _, err = workrefs.Current(r.DB, t); err == nil {
					task, claim, found = t, cur, true
				}
			}
		}
		if err != nil || !found {
			continue // nothing says whose work it is: the machine keeps it
		}
		row, err := workrefs.RescueRow(r.DB, task, claim)
		if err != nil {
			r.log("nodes: the rescue of %s was not looked up: %v", e.Agent, err)
			continue
		}
		if row.SHA == e.SHA {
			held = append(held, e.SHA)
			continue
		}
		keep = append(keep, Rescue{Task: task, Claim: claim, Node: node, Agent: e.Agent, Repo: e.Repo, SHA: e.SHA})
	}
	r.mu.Lock()
	if r.rescues == nil {
		r.rescues = map[string][]Rescue{}
	}
	r.rescues[node] = keep
	r.mu.Unlock()
	return held
}

// Rescues are the rescues still to be copied to the main computer, of every machine.
func (r *Registry) Rescues() []Rescue {
	r.mu.Lock()
	defer r.mu.Unlock()
	var all []Rescue
	for _, list := range r.rescues {
		all = append(all, list...)
	}
	return all
}
