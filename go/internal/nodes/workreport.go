package nodes

import (
	"context"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/protocol/rpc"
)

type placedSession struct{ handle, session string }

func (p placedSession) matches(s runner.BeatSession) bool {
	return p.handle == s.Handle && (s.Session == "" || p.session == s.Session)
}

// noteWorks keeps the work each session placed on node reports.
func (r *Registry) noteWorks(c *rpc.Conn, node string, sessions []runner.BeatSession) {
	for _, s := range sessions {
		r.noteWork(c, node, s)
	}
}

// noteWork keeps what a session placed on node says it has committed as the work its claim's copy is pulled to (workcopy.Puller): the task
// the agent holds now, at its claim.
func (r *Registry) noteWork(c *rpc.Conn, node string, s runner.BeatSession) {
	if s.Work == nil || s.Work.Repo == "" || !workbundle.ObjectName(s.Work.SHA) {
		return
	}
	tx, err := r.DB.BeginTx(context.Background(), nil)
	if err != nil {
		r.log("nodes: the work %s reported could not be checked: %v", s.Agent, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	r.mu.Lock()
	current := r.links[node] == c.Root()
	r.mu.Unlock()
	if !current {
		return
	}
	placedNode, handle, session, err := nodesessions.Placed(tx, s.Agent)
	if err != nil || placedNode != node || !(placedSession{handle, session}).matches(s) {
		return
	}
	task, held, err := db.CurrentTask(tx, s.Agent)
	if err != nil || !held || task == 0 {
		return
	}
	begun, err := workrefs.Begun(tx, s.Agent, task)
	if err != nil {
		r.log("nodes: the work %s reported could not be checked: %v", s.Agent, err)
		return
	}
	if !begun {
		return
	}
	terminal := lock.TakeTerminal(r.Home, s.Agent)
	if terminal == nil {
		return
	}
	terminal.Release()
	claim, _, _, _, err := workrefs.Current(tx, task)
	if err == nil {
		err = workrefs.NoteReported(tx, task, claim, node, s.Agent, s.Work.Repo, s.Work.SHA)
	}
	if err == nil && s.Work.Start != "" {
		err = workrefs.NoteStartReport(tx, task, claim, s.Agent, s.Session, s.Work.Start, s.Work.SHA)
	}
	if err == nil {
		err = nodesessions.SetClaim(tx, s.Session, node, s.Agent, task, claim)
	}
	if err == nil {
		err = keepTaskHere(tx, s.Agent, task, node)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		r.log("nodes: the work %s reported was not kept: %v", s.Agent, err)
	}
}

// keepTaskHere keeps a task this session was given on its node, where the finish reads it.
func keepTaskHere(q db.Q, agent string, task int64, node string) error {
	given, err := db.GivenInSession(q, agent, task)
	if err != nil || !given {
		return err
	}
	return db.KeepTaskOnWork(q, task, node)
}

// Rescue is the work of a session taken back that node holds on a local branch: the claim it belongs to, as the main computer last knew
// the agent's work, and what to copy.
type Rescue struct {
	Task, Claim int64
	Node, Agent string
	Repo, SHA   string
}

// noteRescues keeps each rescue with the claim recorded for its session.
func (r *Registry) noteRescues(c *rpc.Conn, node string, listed []runner.BeatRescue) []runner.HeldRescue {
	var keep []Rescue
	held := []runner.HeldRescue{}
	for _, e := range listed {
		if e.Repo == "" || !workbundle.ObjectName(e.SHA) {
			continue
		}
		row, found, err := r.rescueClaim(e.Session, node, e.Agent)
		if err != nil {
			r.log("nodes: the rescue of %s was not looked up: %v", e.Agent, err)
			continue
		}
		if !found {
			continue
		}
		if row.SHA == e.SHA {
			held = append(held, runner.HeldRescue{Session: e.Session, SHA: e.SHA})
			continue
		}
		keep = append(keep, Rescue{Task: row.Task, Claim: row.Claim, Node: node, Agent: e.Agent, Repo: e.Repo, SHA: e.SHA})
	}
	r.mu.Lock()
	if r.links[node] != c.Root() {
		r.mu.Unlock()
		return nil
	}
	if r.rescues == nil {
		r.rescues = map[string][]Rescue{}
	}
	r.rescues[node] = keep
	r.mu.Unlock()
	return held
}

func (r *Registry) rescueClaim(session, node, agent string) (workrefs.Row, bool, error) {
	tx, err := r.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return workrefs.Row{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	task, claim, found, err := nodesessions.Claim(tx, session, node, agent)
	if err != nil || !found {
		return workrefs.Row{}, false, err
	}
	row, err := workrefs.RescueRow(tx, task, claim)
	if err == nil {
		err = tx.Commit()
	}
	return row, err == nil, err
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
