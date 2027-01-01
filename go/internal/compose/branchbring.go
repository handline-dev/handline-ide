package compose

import (
	"fmt"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
)

// bringKey names one bring of a handed-off branch: the task, the tip recorded and the machine.
type bringKey struct {
	task      int64
	tip, node string
	reopened  int64
}

// bringTry is where a bring stands: running, done, or failed with the words to wait on and the link it ran on.
type bringTry struct {
	running, done bool
	why           string
	link          any
}

// branchBrings are the brings of handed-off branches to the machines their agents run on. A bring takes up to ten minutes, so it runs
// beside the delivery that asks for it; its end acts on the agent at once. A failed one is tried again when the machine's link is a new one
// or the tip changes (a new key), not on a clock.
type branchBrings struct {
	mu       sync.Mutex
	tries    map[bringKey]*bringTry
	reopened map[int64]int64 // a pruned event cannot revive an older cache entry
}

func (p *Parts) reopenGeneration(task, mark int64) int64 {
	p.brings.mu.Lock()
	defer p.brings.mu.Unlock()
	if p.brings.reopened == nil {
		p.brings.reopened = map[int64]int64{}
	}
	mark = max(mark, p.brings.reopened[task])
	p.brings.reopened[task] = mark
	return mark
}

func (p *Parts) forgetBranchBrings(task int64) {
	p.brings.mu.Lock()
	defer p.brings.mu.Unlock()
	for key := range p.brings.tries {
		if key.task == task {
			delete(p.brings.tries, key)
		}
	}
}

// branchHeld is supervisor.Env.BranchHeld: why the task request rid, told to agent, waits for its branch to reach the machine agent runs
// on ("" when nothing holds it). Held only when the task's agent is on a runner, the task has a recorded branch whose tip the main
// computer holds, and the runner does not yet.
func (p *Parts) branchHeld(cfg Config) func(q db.Q, agent string, rid int64) string {
	const start = true
	return p.branchHold(cfg, start)
}

// branchHold can read an existing wait without starting a copy or fetch.
func (p *Parts) branchHold(cfg Config, start bool) func(q db.Q, agent string, rid int64) string {
	reg := cfg.Nodes
	if reg == nil {
		return nil
	}
	return func(q db.Q, agent string, rid int64) string {
		task, err := db.TaskOfRequest(q, rid)
		if err != nil || task == 0 {
			return ""
		}
		row, err := db.GetTask(q, task)
		if err != nil || row == nil || row.Ended() {
			return ""
		}
		node := reg.DeviceOf(agent)
		if node == "" || node == reg.Self {
			return ""
		}
		branch, found, err := db.LiveTaskBranch(q, task)
		if err != nil || !found || gitrun.Run(branch.Repo, "cat-file", "-e", branch.Tip+"^{commit}").RC != 0 {
			return "" // nothing recorded, or the main computer lacks it too: told as today
		}
		reopened, err := db.TaskReopenMark(q, task)
		if err != nil {
			return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: "the task's branch could not be checked"}.Text()
		}
		reopened = p.reopenGeneration(task, reopened)
		key, err := paths.AgentKeyIn(q, agent)
		if err != nil || key == "" {
			return ""
		}
		repo, wait, err := team.CopyRepoOf(q, key, node, reg.Self, branch.Repo)
		switch {
		case err != nil:
			cfg.Log("compose: the folder of %s's copy could not be read: %v", agent, err)
			return ""
		case wait:
			if start {
				p.askCopy(q, key, node, agent)
			}
			return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: fmt.Sprintf("its workspace is being copied to %s before T%d's branch can go there", reg.NodeName(node), task)}.Text()
		}
		if !start {
			return p.branchBringStatus(bringKey{task: branch.Task, tip: branch.Tip, node: node, reopened: reopened}, reg.NodeName(node))
		}
		return p.bringBranch(bringTo{fetch: reg.WorkFetchBranch, link: reg.LinkOf(node), name: reg.NodeName(node), reopened: reopened}, agent, node, repo, branch)
	}
}

func (p *Parts) branchBringStatus(key bringKey, name string) string {
	p.brings.mu.Lock()
	defer p.brings.mu.Unlock()
	t := p.brings.tries[key]
	if t == nil || t.done {
		return ""
	}
	if t.running {
		return hold.Reason{Kind: hold.DeviceUnfit, Device: key.node, Cause: fmt.Sprintf("T%d's branch is being brought to %s", key.task, name)}.Text()
	}
	return t.why
}

// bringTo is what a bring asks of the machine: the fetch, the connection it would run on and the machine's name.
type bringTo struct {
	fetch    func(node, repo string, task int64, branch, tip string) (why string, left bool)
	link     any
	name     string
	reopened int64
}

// bringBranch starts, or reads, the bring of branch to node's repository at repo, and says what the delivery waits on ("" once it is there).
func (p *Parts) bringBranch(to bringTo, agent, node, repo string, branch db.TaskBranch) string {
	key := bringKey{task: branch.Task, tip: branch.Tip, node: node, reopened: to.reopened}
	p.brings.mu.Lock()
	defer p.brings.mu.Unlock()
	if p.brings.tries == nil {
		p.brings.tries = map[bringKey]*bringTry{}
	}
	t := p.brings.tries[key]
	if t == nil || !t.running && !t.done && t.link != to.link {
		t = &bringTry{running: true, link: to.link}
		p.brings.tries[key] = t
		go func() {
			why, left := to.fetch(node, repo, branch.Task, branch.Branch, branch.Tip)
			p.brings.mu.Lock()
			t.running, t.done, t.why = false, why == "", why
			p.brings.mu.Unlock()
			if why == "" && left {
				// The branch there holds commits of its own, or is checked out: the tip is there under a ref of ours, the branch is not.
				p.say(branch.Task, fmt.Sprintf("The branch %s on %s differs from the one handed on and was left as it is; use the tip %s (git branch -f or a worktree from it).", branch.Branch, to.name, branch.Tip))
			}
			if why == "" {
				p.ActNow(agent)
			}
		}()
	}
	switch {
	case t.done:
		return ""
	case t.running:
		return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: fmt.Sprintf("T%d's branch is being brought to %s", branch.Task, to.name)}.Text()
	}
	return t.why
}

// say adds a line from the daemon to a task, which its agent reads with it.
func (p *Parts) say(task int64, text string) {
	if _, err := db.AddComment(p.db, task, "daemon", text); err != nil {
		if p.log != nil {
			p.log("compose: T%d: %v", task, err)
		}
	}
}

// askCopy has the agent's workspace copied to node, which the handed-off branch of its task waits for there, and the agent told when it is.
func (p *Parts) askCopy(q db.Q, key, node, agent string) {
	if p.copier == nil {
		return
	}
	if ws, err := team.WorkspaceOfAgent(q, key); err == nil && ws != 0 {
		p.copier.Ask(ws, node, agent)
	}
}
