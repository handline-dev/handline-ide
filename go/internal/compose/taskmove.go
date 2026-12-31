package compose

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/internal/workcopy"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/lifecycle"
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
	Machine(string) string
	Automatic(string, int64, string) (string, error)
}

type taskMovePorts struct {
	p      *Parts
	cfg    Config
	reg    *nodes.Registry
	placer taskMovePlacer
	policy taskmove.Policy
	mover  *taskmove.Mover
	open   sync.Map // by agent, a session without a task that the move closed and opens again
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
		waitingReason := func(agent string) string {
			if source, ok := placer.(interface{ Held(string) hold.List }); ok {
				return source.Held(agent).Text()
			}
			return ""
		}
		ports.policy = taskmove.Policy{WaitingReason: waitingReason, DB: p.db, Self: reg.Self, PickFor: placer.PickFor, PickMove: placer.PickForMove, PickWaiting: ports.pickWaiting, Offline: reg.Offline, Known: knownMachine(p.db, reg.Self), ShareOf: reg.ShareOf, Takes: reg.Takes, RunWhy: ports.runWhy, WorkspaceWhy: placer.WorkspaceMoveWhy,
			Current: placer.Machine, Automatic: placer.Automatic, Asked: (&reads.Env{DB: p.db}).Asked, LiveHold: func(agent string) hold.Reason { return p.liveHold(cfg, agent) }, DropSession: nodes.DropTaskSession}
		ports.mover = &taskmove.Mover{DB: p.db, Ports: ports, Now: cfg.Now}
		p.taskMoves = ports.mover
	})
	if p.taskMoves == nil {
		return nil
	}
	return func(in taskmove.Request) (actions.Row, error) { return p.taskMoves.Start(in) }
}

func (p *taskMovePorts) Prepare(in taskmove.Request) (taskmove.Plan, error) {
	prepare := p.policy.Prepare
	if in.Agent != "" {
		prepare = p.policy.PrepareAgent
	}
	plan, err := prepare(in)
	if err == nil {
		if !plan.Waiting && !plan.Settled && !plan.SourceOffline && plan.Move.From != p.reg.Self {
			if why := p.reg.WireWhy(plan.Move.From, runner.WireStoppedWork, "move a running task"); why != "" {
				return plan, rpc.Refused(why, "state", "")
			}
		}
		plan.Move.FromName = p.reg.NodeName(plan.Move.From)
	}
	return plan, err
}

func (p *taskMovePorts) CheckTarget(plan taskmove.Plan) error {
	return p.policy.CheckTarget(plan)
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
			what := fmt.Sprintf("T%d", plan.Move.Task)
			if plan.Move.Task == 0 {
				what = "It"
			}
			return p.placer.HoldAgent(plan.Agent, what+" is moving to "+p.reg.NodeName(plan.Move.To))
		},
		Stopped: p.mover.Stopped,
		Lost: func(plan taskmove.Plan) bool {
			gone, err := p.policy.Gone(plan.Move.From)
			return err == nil && gone
		},
		Unhold:  func(plan taskmove.Plan) { p.placer.Unhold(plan.Agent) },
		Picking: p.placer.Picking, TakeTerminal: p.p.LC.Manager.Typing.TakeTerminal,
		Alive: held.Alive, Idle: held.Idle, Close: held.Close, Fence: p.reg.Fence,
		BeforeClose: func(plan taskmove.Plan) error {
			if plan.LongWait { // the turn waited out may have ended its task or taken one
				_, held, err := p.policy.Holding(plan.Agent)
				if err != nil {
					return err
				}
				var current int64
				if held != nil {
					current = held.ID
				}
				if current != plan.Move.Task {
					return taskmove.ErrChanged
				}
			}
			if plan.Move.Task == 0 {
				p.open.Store(plan.Agent, true)
				return nil
			}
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
		if plan.Move.Task != 0 {
			unlock = workcopy.LockTask(plan.Move.Task)
		}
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
	if plan.Move.Task == 0 {
		return "", "", nil
	}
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
	if plan.Waiting || plan.Settled {
		return
	}
	if !plan.SourceOffline && plan.Move.From != p.reg.Self {
		_, _ = p.reg.Call(plan.Move.From, "runner.work.release", map[string]any{"agent": plan.Agent})
	}
	p.reg.CompleteTaskMove(plan.Move.From, plan.Agent)
	if plan.Move.Task == 0 {
		if err := p.p.LC.Manager.ForgetConversation(plan.Agent); err != nil {
			p.cfg.Log("the conversation of %s after its device move: %v", plan.Agent, err)
		}
	}
}
func (p *taskMovePorts) Aborted(plan taskmove.Plan, err error) {
	if plan.Move.Edits != "" {
		if row, readErr := workrefs.CurrentRow(p.p.db, plan.Move.Task); readErr == nil && row.Folder != "" {
			gitrun.RunTimeout(row.Folder, workbundle.Limit, "update-ref", "-d", workrefs.EditsRef(plan.Move.Task, plan.Move.Claim), plan.Move.Edits)
		}
	}
	p.open.Delete(plan.Agent)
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
	if _, open := p.open.LoadAndDelete(plan.Agent); open {
		if ok, why, err := p.p.LC.Manager.WakeAgent(plan.Agent, lifecycle.WakeOpts{Force: true, Person: true}); err != nil || !ok {
			p.cfg.Log("%s did not open on its new device yet: %s %v", plan.Agent, why, err)
		}
	}
}
