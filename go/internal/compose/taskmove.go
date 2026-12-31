package compose

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/internal/workcopy"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type taskMovePlacer interface {
	PickFor(string, string) (string, error)
	PickForMove(string, string) (string, error)
	WorkspaceMoveWhy(string, string) (string, error)
	HoldAgent(string, string) bool
	Unhold(string)
	Picking(string) bool
}

type taskMovePorts struct {
	p      *Parts
	cfg    Config
	reg    *nodes.Registry
	placer taskMovePlacer
	policy taskmove.Policy
}

// knownMachine is whether node is a machine of the cluster; this one is, with a row or not yet.
func knownMachine(q *sql.DB, self string) func(string) (bool, error) {
	return func(node string) (bool, error) {
		if node == self {
			return true, nil
		}
		return team.NodeKnown(q, node)
	}
}

func (p *Parts) startTaskMove(cfg Config) sessionrpc.StartTaskMove {
	p.taskMovesOnce.Do(func() {
		reg := cfg.Nodes
		if reg == nil || reg.ShareOf == nil {
			return
		}
		placer, ok := reg.Placer.(taskMovePlacer)
		if !ok {
			return
		}
		ports := &taskMovePorts{p: p, cfg: cfg, reg: reg, placer: placer}
		ports.policy = taskmove.Policy{DB: p.db, Self: reg.Self, PickFor: placer.PickFor, PickMove: placer.PickForMove, PickWaiting: ports.pickWaiting, Offline: reg.Offline, Known: knownMachine(p.db, reg.Self), ShareOf: reg.ShareOf, Takes: reg.Takes, RunWhy: ports.runWhy, WorkspaceWhy: placer.WorkspaceMoveWhy}
		p.taskMoves = &taskmove.Mover{DB: p.db, Ports: ports, Now: cfg.Now}
	})
	if p.taskMoves == nil {
		return nil
	}
	return func(in taskmove.Request) (actions.Row, error) { return p.taskMoves.Start(in) }
}

func (p *taskMovePorts) Prepare(in taskmove.Request) (taskmove.Plan, error) {
	plan, err := p.policy.Prepare(in)
	if err == nil {
		if !plan.Waiting && !plan.SourceOffline && plan.Move.From != p.reg.Self {
			if why := p.reg.WireWhy(plan.Move.From, runner.WireStoppedWork, "move a running task"); why != "" {
				return plan, rpc.Refused(why, "state", "")
			}
		}
		plan.Move.FromName = p.reg.NodeName(in.From)
	}
	return plan, err
}

func (p *taskMovePorts) CheckTarget(plan taskmove.Plan) error {
	return p.policy.CheckTarget(plan)
}

func (p *taskMovePorts) Places(task int64, person string) (taskmove.Places, error) {
	accounts, err := team.AccountsOf(p.p.db, person)
	if err != nil {
		return taskmove.Places{}, err
	}
	remote := p.reg.LoggedIn()
	own := map[string]bool{}
	for account := range accounts {
		in, known := (team.Accounts{Home: p.cfg.Home}).LoginState(account)
		own[account] = in && known
	}
	return p.policy.ListPlaces(task, person, func(agent, _ string, node string) (bool, error) {
		vendor := p.p.LC.Launch.Ports.Vendors.AgentVendor(agent)
		for account := range accounts {
			if p.p.LC.Launch.Ports.Vendors.AccountVendor(account) != vendor {
				continue
			}
			if node == p.reg.Self && own[account] || node != p.reg.Self && slices.Contains(remote[account], node) {
				return true, nil
			}
		}
		return false, nil
	})
}

func (p *taskMovePorts) Drain(plan taskmove.Plan, pin func() error) (func(), error) {
	if plan.Waiting {
		return p.drainWaiting(plan, pin)
	}
	held, ok := p.p.HeldPorts()
	if !ok || p.p.LC == nil {
		return nil, fmt.Errorf("the daemon is still starting; try the move again")
	}
	d := taskmove.Drainer{
		Hold: func(plan taskmove.Plan) bool {
			return p.placer.HoldAgent(plan.Agent, fmt.Sprintf("T%d is moving to %s", plan.Move.Task, p.reg.NodeName(plan.Move.To)))
		},
		Unhold:  func(plan taskmove.Plan) { p.placer.Unhold(plan.Agent) },
		Picking: p.placer.Picking, TakeTerminal: p.p.LC.Manager.Typing.TakeTerminal,
		Alive: held.Alive, Idle: held.Idle, Close: held.Close, Fence: p.reg.Fence,
		BeforeClose: func(plan taskmove.Plan) error {
			task, err := db.GetTask(p.p.db, plan.Move.Task)
			if err != nil {
				return err
			}
			current, held, err := db.CurrentTask(p.p.db, plan.Agent)
			if err != nil {
				return err
			}
			if task == nil || task.Ended() || task.Acting != plan.Agent || task.Claim != plan.Move.Claim || !held || current != plan.Move.Task {
				return fmt.Errorf("the task moved already")
			}
			if plan.Move.FromSession {
				device, err := db.EffectiveTaskDevice(p.p.db, plan.Move.Task, p.reg.Self)
				if err != nil {
					return err
				}
				if device != plan.Move.From {
					return fmt.Errorf("the task moved already")
				}
			}
			started, err := p.startedSource(plan)
			if err != nil {
				return err
			}
			if !started || plan.Move.From == p.reg.Self || p.p.LC.roster.RepoOf(plan.Agent) == "" {
				return nil
			}
			_, err = p.remoteSource(plan)
			return err
		},
		Gone: func(plan taskmove.Plan) (bool, error) {
			if plan.Move.From != p.reg.Self {
				return true, nil // A runner's stray is fenced by its claim and local session identity.
			}
			return p.p.LC.Manager.SessionGone(plan.Agent)
		},
		LetGo: func(agent string) (bool, string) {
			ok, said, err := p.p.LC.Manager.LetGo(agent)
			if err != nil {
				return false, err.Error()
			}
			return ok, said
		},
	}
	var unlock func()
	release, err := d.Drain(plan, func() error {
		unlock = workcopy.LockTask(plan.Move.Task)
		return pin()
	})
	if release == nil {
		return nil, err
	}
	return func() {
		if unlock != nil {
			unlock()
		}
		release()
	}, err
}

func (p *taskMovePorts) drainWaiting(plan taskmove.Plan, pin func() error) (func(), error) {
	if plan.Move.WaitingCurrent {
		if !p.placer.HoldAgent(plan.Agent, "the task is moving") {
			return nil, fmt.Errorf("the task or its workspace is moving already")
		}
		if p.placer.Picking(plan.Agent) || team.HasTerminal(p.p.db, plan.Agent) {
			p.placer.Unhold(plan.Agent)
			return nil, fmt.Errorf("the helper is starting; try again")
		}
	}
	unlock := workcopy.LockTask(plan.Move.Task)
	release := func() {
		unlock()
		if plan.Move.WaitingCurrent {
			p.placer.Unhold(plan.Agent)
		}
	}
	return release, pin()
}

func (p *taskMovePorts) Pin(plan taskmove.Plan) (string, string, error) {
	if _, _, _, _, err := workrefs.Current(p.p.db, plan.Move.Task); err != nil {
		return "", "", err
	}
	if plan.Waiting {
		note, err := p.pinWaiting(plan)
		return note, "", err
	}
	started, err := p.startedSource(plan)
	if err != nil {
		return "", "", err
	}
	if started {
		if err := p.copySession(plan); err != nil {
			return "", "", err
		}
	}
	status, sha := p.snapshotEdits(plan, started)
	return fmt.Sprintf("Moved from %s to %s to run on %s. %s", p.reg.NodeName(plan.Move.From), p.reg.NodeName(plan.Move.To), plan.Move.Person, status), sha, nil
}

func (p *taskMovePorts) pinWaiting(plan taskmove.Plan) (string, error) {
	row, err := workrefs.CurrentRow(p.p.db, plan.Move.Task)
	if err != nil {
		return "", err
	}
	if !plan.SourceOffline && row.ReportedSHA != "" && row.ReportedSHA != row.SHA {
		if plan.Move.From == p.reg.Self {
			return "", fmt.Errorf("the reported commit has not been copied yet")
		}
		row, err = p.remoteSource(plan)
		if err != nil {
			return "", err
		}
		if why := p.reg.WireWhy(plan.Move.From, runner.WireExactWork, "copy the task's reported commit"); why != "" {
			return "", fmt.Errorf("%s", why)
		}
		if err := p.p.workPull(p.cfg).PullExactLocked(row); err != nil {
			return "", err
		}
	}
	unstarted, err := workrefs.Unstarted(p.p.db, plan.Move.Task, plan.Move.Claim)
	if err != nil || unstarted && row.SHA == "" && row.ReportedSHA == "" {
		if err != nil {
			return "", err
		}
		return p.waitingEditNote(plan), nil
	}
	return fmt.Sprintf("Moved from %s to %s. Uncommitted edits stay on %s.", p.reg.NodeName(plan.Move.From), p.reg.NodeName(plan.Move.To), p.reg.NodeName(plan.Move.From)), nil
}

func (p *taskMovePorts) waitingEditNote(plan taskmove.Plan) string {
	pin, owed, err := workrefs.PinOwed(p.p.db, plan.Move.Task)
	if err != nil || !owed || pin.Edits == "" {
		return ""
	}
	_, original, ok := workrefs.ParseEditsRef(pin.EditsRef)
	if !ok {
		return ""
	}
	move, found, err := actions.TaskMoveForClaim(p.p.db, plan.Move.Task, original)
	if err != nil || !found {
		return ""
	}
	index := strings.Index(move.Said, "Uncommitted edits")
	if index < 0 {
		return ""
	}
	return fmt.Sprintf("Moved from %s to %s. %s", p.reg.NodeName(plan.Move.From), p.reg.NodeName(plan.Move.To), move.Said[index:])
}

func (p *taskMovePorts) startedSource(plan taskmove.Plan) (bool, error) {
	if plan.SourceOffline {
		return false, nil
	}
	started, err := workrefs.Begun(p.p.db, plan.Agent, plan.Move.Task)
	if err != nil || !started {
		return false, err
	}
	node, err := team.SessionNodeOf(p.p.db, plan.Agent)
	if err != nil {
		return false, err
	}
	if node == "" {
		node = p.reg.Self
	}
	return node == plan.Move.From, nil
}

func (p *taskMovePorts) copySession(plan taskmove.Plan) error {
	repo := p.p.LC.roster.RepoOf(plan.Agent)
	if repo == "" {
		return nil
	}
	if plan.Move.From == p.reg.Self {
		state, err := db.GetAgentState(p.p.db, plan.Agent)
		if err != nil {
			return err
		}
		if state == nil || state.Worktree.String == "" {
			return fmt.Errorf("the agent's worktree is not recorded")
		}
		folder := worktreepaths.RecordedPath(state.Worktree.String)
		head := gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
		if head.RC != 0 || strings.TrimSpace(head.Stdout) == "" {
			return fmt.Errorf("the agent's worktree has no readable commit")
		}
		if err := workcopy.KeepLocalLocked(p.p.db, plan.Agent, plan.Move.Task, plan.Move.Claim, p.reg.Self, repo, folder, time.Now()); err != nil {
			return err
		}
		row, err := workrefs.CurrentRow(p.p.db, plan.Move.Task)
		if err != nil {
			return err
		}
		if row.SHA != strings.TrimSpace(head.Stdout) {
			return fmt.Errorf("the agent's commit was not copied")
		}
		return nil
	}
	row, err := p.remoteSource(plan)
	if err != nil {
		return err
	}
	return p.p.workPull(p.cfg).PullLocked(row)
}

func (p *taskMovePorts) remoteSource(plan taskmove.Plan) (workrefs.Row, error) {
	if p.reg.LinkOf(plan.Move.From) == nil || !p.reg.Direct(plan.Move.From) {
		return workrefs.Row{}, fmt.Errorf("the source needs a direct link to copy its commits")
	}
	if beat, held := p.reg.Held(plan.Move.From); held {
		return workrefs.Row{}, fmt.Errorf("the source is %s", beat.Where())
	}
	row, err := workrefs.CurrentRow(p.p.db, plan.Move.Task)
	if err != nil {
		return workrefs.Row{}, err
	}
	if row.ReportedDir == "" || row.ReportedNode != plan.Move.From || row.ReportedAgent == "" || (!plan.Waiting && row.ReportedAgent != plan.Agent) {
		return workrefs.Row{}, fmt.Errorf("the source has not reported its worktree yet; try the move again")
	}
	return row, nil
}

func (p *taskMovePorts) Teller() taskwrites.Teller { return p.p.LC.Env }
func (p *taskMovePorts) Committed(plan taskmove.Plan) {
	if plan.Waiting {
		return
	}
	if !plan.SourceOffline && plan.Move.From != p.reg.Self {
		_, _ = p.reg.Call(plan.Move.From, "runner.work.release", map[string]any{"agent": plan.Agent})
	}
	p.reg.CompleteTaskMove(plan.Move.From, plan.Agent)
}
func (p *taskMovePorts) Aborted(plan taskmove.Plan, err error) {
	if plan.Move.Edits != "" {
		if row, readErr := workrefs.CurrentRow(p.p.db, plan.Move.Task); readErr == nil && row.Folder != "" {
			gitrun.RunTimeout(row.Folder, workbundle.Limit, "update-ref", "-d", workrefs.EditsRef(plan.Move.Task, plan.Move.Claim), plan.Move.Edits)
		}
	}
	if plan.Waiting && !plan.Move.WaitingCurrent {
		return
	}
	if !errors.Is(err, taskmove.ErrStray) {
		p.p.ActNow(plan.Agent)
	}
}
func (p *taskMovePorts) Finished(plan taskmove.Plan, out taskwrites.DeviceMoved) {
	if out.Handover != nil {
		if out.Asked != nil {
			out.Handover.After = out.Asked.After
		}
		p.p.LC.Env.HandedOver(*out.Handover)
	}
	if copier := p.p.workspaceCopies(p.cfg); copier != nil {
		if err := copier.Sweep(); err != nil {
			p.cfg.Log("workspace copies after task move: %v", err)
		}
	}
	p.p.ActNow(out.Holder)
}
