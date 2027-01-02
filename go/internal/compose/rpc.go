package compose

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/chatcontinue"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/protocol/sessiontoken"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/rulesfold"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// SessionRPC is the env of the session methods over the lifecycle: session.start, wake, stop, restart and interrupt.
func (p *Parts) SessionRPC(cfg Config) *sessionrpc.Env {
	c := controls{p: p, lc: p.LC}
	env := &sessionrpc.Env{DB: p.db, Home: cfg.Home, Controls: c, Move: c.forceMove, MoveRefusal: c.moveRefusal, SwitchNow: c.viaMover((*lifecycle.Mover).SwitchNow),
		MoveNow: c.moveNow, CancelMove: c.cancelMove, Now: cfg.Now, Roster: p.LC.roster,
		ForceStart: c.ForceStart, Unpass: c.Unpass, StartOwed: c.StartOwed, StartFailed: p.LC.Env.FailedSince, Launch: p.LC.prepareLaunch, InOwnPane: p.LC.Launch.InOwnPane, RefreshView: p.RefreshView,
		Jobs: sessiontoken.New(cfg.Home)}
	env.ReturnStoppedTurns = func(agent, person string, excluded map[int64]bool) error {
		return taskwrites.ReturnStoppedTurns(p.db, cfg.Home, p.LC.Env, agent, person, excluded)
	}
	if cfg.Nodes != nil {
		env.Machine = cfg.Nodes.Project
		env.LeadLogins.Runners = cfg.Nodes.LoggedIn
	}
	env.StopServer = stopServer(cfg)
	env.StartMove = p.startMove(cfg)
	env.StartTaskMove = p.startTaskMove(cfg)
	if p.taskMoves != nil {
		env.TaskPlaces = p.taskMoves.Ports.(*taskMovePorts).Places
		env.AgentPlaces = p.taskMoves.Ports.(*taskMovePorts).AgentPlaces
		env.MoveTaskNow, env.CancelTaskMove, env.CancelMoveRow = p.taskMoves.MoveNow, p.taskMoves.Cancel, p.taskMoves.CancelRow
	}
	env.DismissAction = p.dismissAction(cfg)
	env.CancelWorkspaceMove = p.cancelWorkspaceMove(cfg)
	env.MoveWorkspaceNow = p.moveWorkspaceNow(cfg)
	env.ContinueChat = p.continueChat(cfg, c, env)
	return env
}

// continueChat is chats.continue: the note is written on one of Handline's own claude accounts that person has room on, as the rules
// fold chooses one, and the restart is the one a person asks for with force, which waits for the turn under way.
func (p *Parts) continueChat(cfg Config, c controls, env *sessionrpc.Env) func(sessionrpc.Call, string, string, string) (bool, string, error) {
	folds := rulesFold(cfg, p.db, p.LC.usage)
	return func(call sessionrpc.Call, agent, chat, machine string) (bool, string, error) {
		if env.ReadChat == nil {
			return false, "", errors.New("this daemon does not read chats")
		}
		take := &chatcontinue.Env{DB: p.db, Handoff: p.LC.Handoff, Read: env.ReadChat, Log: cfg.Log,
			Model: func(agent string) (rulesfold.Model, bool) {
				person, err := addr.OwnerOf(p.db, agent)
				if err != nil {
					cfg.Log("chat takeover %s: whose accounts are whose was not read: %v", agent, err)
					return nil, false
				}
				return folds.Model(person)
			},
			Restart: func(agent string, person bool) (bool, string, error) {
				return c.lc.Manager.RestartAgent(agent, c.status(agent), lifecycle.RestartOpts{Fresh: true, Force: true, Person: person, By: call.By, Cause: chatcontinue.EventKind})
			},
			Later: func(fn func()) { go fn() }}
		_, ok, said, err := take.Continue(agent, chat, machine, call.Person)
		return ok, said, err
	}
}

// prepareLaunch is session.launch_prepare: lifecycle.Launcher.Prepare for the terminal that asked.
func (lc *Lifecycle) prepareLaunch(r sessionrpc.LaunchRequest) (sessionrpc.LaunchResult, error) {
	if lc.holdMemory != nil {
		release, err := lc.holdMemory(r.Agent)
		if err != nil {
			return sessionrpc.LaunchResult{}, err
		}
		defer release()
	}
	var warnings []string
	site := &lifecycle.Site{Cwd: r.Cwd, Env: r.Env, Binary: r.Binary, HlExe: r.HlExe, Handle: r.Handle, WorktreeID: r.WorktreeID, PID: r.PID,
		Warn: func(s string) { warnings = append(warnings, s) }}
	got, err := lc.prepare(site, r.Agent, r.Extra, r.Force, r.PromptFile, r.Account, r.Why, r.By)
	var refused *lifecycle.Refusal
	if errors.As(err, &refused) {
		return sessionrpc.LaunchResult{}, &sessionrpc.LaunchRefusal{Msg: refused.Msg}
	}
	if err != nil {
		return sessionrpc.LaunchResult{}, err
	}
	res := sessionrpc.LaunchResult{Argv: got.Argv, Env: got.Env, Warnings: warnings}
	if h := got.Hold; h != nil {
		res.Hold = &sessionrpc.Hold{Socket: h.Socket, Init: h.Init, Secret: h.Secret}
	}
	return res, nil
}

// runnerLaunch is node.launch: Prepare for hl launch on node, in the terminal the master opened there; its paths are the master's
// until the registry makes them node's.
func (lc *Lifecycle) runnerLaunch(node, nodeName, agent string, params map[string]any) (*nodes.Launched, error) {
	clis := runnerLaunchCLIs(params)
	if clis == nil { // never launched on this machine's binaries instead
		return nil, rpc.Refused("update Handline on "+nodeName+": it did not say which agent CLIs it has", "state", "")
	}
	r, err := sessionrpc.ParseLaunch(params)
	if err != nil {
		return nil, err
	}
	var warnings []string
	site := &lifecycle.Site{Cwd: r.Cwd, Env: r.Env, Binary: r.Binary, HlExe: r.HlExe, WorktreeID: r.WorktreeID, Node: node,
		NodeName: nodeName, RunnerCLIs: clis,
		Warn: func(s string) { warnings = append(warnings, s) }}
	if r.Handle != "" {
		site.Handle = term.RunnerHandle(node, r.Handle)
	}
	got, err := lc.prepare(site, agent, r.Extra, r.Force, r.PromptFile, r.Account, r.Why, r.By)
	var refused *lifecycle.Refusal
	if errors.As(err, &refused) {
		return nil, rpc.Refused(refused.Msg, "state", "")
	}
	if err != nil {
		return nil, err
	}
	out := &nodes.Launched{Argv: got.Argv, Env: got.Env, Warnings: warnings, CodexMCP: got.CodexMCP, CodexSetup: got.CodexSetup,
		RunnerBinary: site.RunnerCLIs != nil}
	out.Trust = lc.runsClaude != nil && lc.runsClaude(agent)
	if h := got.Hold; h != nil {
		out.Hold = &nodes.Hold{Socket: h.Socket, Init: h.Init, Secret: h.Secret}
	}
	return out, nil
}

func runnerLaunchCLIs(params map[string]any) map[string]lifecycle.RunnerCLI {
	tools, reported := params["runner_clis"].(map[string]any)
	if !reported {
		return nil
	}
	clis := make(map[string]lifecycle.RunnerCLI, len(tools))
	for vendor, raw := range tools {
		install, _ := raw.(map[string]any)
		path, _ := install["path"].(string)
		if filepath.IsAbs(path) {
			version, _ := install["version"].(string)
			clis[vendor] = lifecycle.RunnerCLI{Path: path, Version: version}
		}
	}
	return clis
}

// ForceStart is agent.force_start: work the machine's load, its account's pace or its 5-hour limit holds for the agent goes past them for its next start,
// at the next tick. Refused when neither holds anything of the agent's: no work waits, or nothing holds it.
func (c controls) ForceStart(agent string) (bool, string, error) {
	m := c.lc.Manager
	why := c.lc.Gate.Held(agent)
	if why.First().IsPause() {
		return false, "New work is paused, and a force start does not pass it: resume new work, or send " + addr.Ref(agent) + " a message, which goes.", nil
	}
	if why.HoldsAll() {
		return false, "A force start does not pass this: " + strings.TrimPrefix(why.Text(), hold.HeldPrefix), nil
	}
	row, err := db.GetAgentState(m.Q, agent)
	if err != nil {
		return false, "", err
	}
	owed, _, err := m.StartOrWakeNeeded(agent, row)
	if err != nil {
		return false, "", err
	}
	if w := c.lc.Launch.WorkspaceWait(m.Q, agent); w != nil {
		return false, "A force start does not pass " + addr.Ref(agent) + "'s workspace rule: " + lifecycle.DescribeWakeWait(w) + ".", nil
	}
	if owed == "" && !c.lc.Launch.Ports.WaitingFor(m.Q, agent) {
		return false, "Nothing to start: " + addr.Ref(agent) + " has no work waiting.", nil
	}
	if len(why) == 0 {
		return false, "Nothing holds " + addr.Ref(agent) + " back: it starts by itself.", nil
	}
	c.lc.Gate.Pass(agent)
	if _, err := db.AddEvent(m.Q, agent, "load_limit_passed", db.KV{K: "held", V: why.Text()}); err != nil {
		return false, "", err
	}
	return true, "Starting " + addr.Ref(agent) + " now, even though " + why.First().Clause() + ".", nil
}

// StartOwed is whether the daemon owes agent a session now (lifecycle StartOrWakeNeeded).
func (c controls) StartOwed(agent string) bool {
	m := c.lc.Manager
	row, err := db.GetAgentState(m.Q, agent)
	if err != nil {
		return false
	}
	kind, _, err := m.StartOrWakeNeeded(agent, row)
	return err == nil && kind != ""
}

// passPerson lets a person's own start or wake of agent past its machine's CPU limit, as a force start does.
func (c controls) passPerson(call sessionrpc.Call, agent string) {
	if call.Person {
		c.lc.Gate.Pass(agent)
	}
}

// Unpass takes back what ForceStart let past, for a start that has not come by the time its caller stopped waiting.
func (c controls) Unpass(agent string) { c.lc.Gate.Unpass(agent) }

// controls is sessionrpc.Controls over the lifecycle manager.
type controls struct {
	p  *Parts
	lc *Lifecycle
}

var _ sessionrpc.Controls = controls{}

func (c controls) status(agent string) lifecycle.SessionStatus {
	m := c.lc.Manager
	return m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
}

// Start starts agent: a closed agent with a session to resume is woken; any other is spawned, in the worktree it has or a
// new one branched from base.
func (c controls) Start(call sessionrpc.Call, agent, repo, base string) (bool, string, error) {
	m := c.lc.Manager
	c.passPerson(call, agent)
	row, err := db.GetAgentState(m.Q, agent)
	if err != nil {
		return false, "", err
	}
	if m.ResumableWithoutTerminal(row) { // closed with a session to resume: resume it, whether or not anything waits
		ok, why, err := m.WakeAgent(agent, lifecycle.WakeOpts{Force: true, Person: call.Person})
		return ok, addr.Ref(agent) + ": " + why, err
	}
	hadTerminal := row != nil && row.Terminal.String != ""
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return false, addr.Ref(agent) + ": " + lifecycle.TypingElsewhere + "; not starting twice", nil
	}
	defer release()
	row, err = db.GetAgentState(m.Q, agent)
	if err != nil {
		return false, "", err
	}
	if !hadTerminal && row != nil && row.Terminal.String != "" {
		return true, addr.Ref(agent) + ": started already", nil
	}
	if ending, err := m.StillEnding(agent); err != nil || ending {
		return false, addr.Ref(agent) + ": " + lifecycle.StillEndingWhy, err
	}
	if !m.Launch.ChooseAccount(m.Q, agent) {
		return false, fmt.Sprintf("%s: not started - %s", addr.Ref(agent), m.Launch.NoRoom(agent)), nil
	}
	if repo == "" { // the agent's own repository, never the folder the daemon happens to run in
		repo = c.lc.roster.RepoOf(agent)
	}
	return c.lc.Spawns.SpawnWith(agent, repo, lifecycle.SpawnOpts{Base: base})
}

func (c controls) Wake(call sessionrpc.Call, agent string) (bool, string, error) {
	c.passPerson(call, agent)
	return c.lc.Manager.WakeAgent(agent, lifecycle.WakeOpts{Force: call.Person, Person: call.Person})
}

func (c controls) Close(call sessionrpc.Call, agent string, fresh bool) (bool, string, error) {
	st, o := c.status(agent), lifecycle.CloseOpts{Force: call.Person, Person: call.Person, By: call.By}
	if fresh {
		return c.lc.Manager.CloseFresh(agent, st, o)
	}
	return c.lc.Manager.CloseAgent(agent, st, o)
}

func (c controls) Restart(call sessionrpc.Call, agent string, fresh, force bool) (bool, string, error) {
	ok, said, err := c.lc.Manager.RestartAgent(agent, c.status(agent), lifecycle.RestartOpts{Fresh: fresh, Force: force, Person: call.Person, By: call.By, Cause: "restart"})
	if !ok && err == nil {
		said = restartRefusal(c.lc.Manager.Q, said)
	}
	return ok, said, err
}

func (c controls) RestartStopped(call sessionrpc.Call, agent string, expected *db.AgentState) (bool, string, error) {
	st := c.stoppedStatus(agent, c.status(agent))
	ok, said, err := c.lc.Manager.RestartAgent(agent, st, lifecycle.RestartOpts{Person: call.Person, By: call.By, Cause: "restart", ExpectedStop: expected})
	if !ok && err == nil {
		said = restartRefusal(c.lc.Manager.Q, said)
	}
	return ok, said, err
}

func (c controls) stoppedStatus(agent string, st lifecycle.SessionStatus) lifecycle.SessionStatus {
	if rec, _, found := c.p.terminalSession(agent, c.lc.term.LocalTerminals()); found == sessionFound && rec.SessionID != "" {
		st.SessionID = rec.SessionID
	}
	return st
}

func (c controls) SessionPresent(agent string) (bool, bool) {
	if c.lc.Manager.TermRun == nil {
		return false, false
	}
	pid, status := c.lc.Manager.TermRun.Session(agent)
	if status == "" {
		return false, true
	}
	if pid == 0 && status == "unknown" {
		row, err := db.GetAgentState(c.lc.Manager.Q, agent)
		if err != nil || row == nil {
			return false, false
		}
		_, _, remote := term.OnRunner(row.Terminal.String)
		return remote, remote
	}
	return true, true
}

// restartRefusal is a refused restart's reason as one plain line: a machine that cannot be reached is "<name> is offline".
func restartRefusal(q db.Q, said string) string {
	if !strings.Contains(said, "is not linked to this main computer") {
		return said
	}
	machine := "its machine"
	if m := onNode.FindStringSubmatch(said); m != nil {
		if n, _ := db.NodeName(q, m[1], sysres.MachineName()); n != "" {
			machine = n
		}
	}
	return machine + " is offline"
}

func (c controls) Compact(call sessionrpc.Call, agent string) (bool, string, error) {
	return c.lc.Manager.Compact(agent, c.status(agent), call.By)
}

// viaMover is a call of the lifecycle's mover: the forced move for agent.move, the switch at a limit for agent.switch_now.
func (c controls) viaMover(do func(m *lifecycle.Mover, agent, account, by string) (bool, string, error)) func(sessionrpc.Call, string, string) (bool, string, error) {
	return func(call sessionrpc.Call, agent, account string) (bool, string, error) {
		if c.lc.Mover == nil {
			return false, addr.Ref(agent) + ": the move is the handoff's, which this daemon has not built", nil
		}
		return do(c.lc.Mover, agent, account, call.By)
	}
}

// forceMove is agent.move over the lifecycle's mover.
func (c controls) forceMove(call sessionrpc.Call, agent, account, model string) (bool, string, error) {
	if c.lc.Mover == nil {
		return false, addr.Ref(agent) + ": the move is the handoff's, which this daemon has not built", nil
	}
	return c.lc.Mover.ForceMove(agent, account, model, call.By)
}

// moveRefusal is why agent.move would refuse now, for an agent's ask of it.
func (c controls) moveRefusal(agent, account, model string) (string, error) {
	if c.lc.Mover == nil {
		return addr.Ref(agent) + ": the move is the handoff's, which this daemon has not built", nil
	}
	return c.lc.Mover.MoveRefusal(agent, account, model)
}

// moveNow is agent.move_now over the lifecycle's mover or, naming no account or model with no move kept, over the settings switch.
func (c controls) moveNow(call sessionrpc.Call, agent, account, model string, stop func() error) (bool, string, error) {
	if account == "" && model == "" {
		if switching, err := c.switching(agent); err != nil {
			return false, "", err
		} else if switching {
			defer c.p.RefreshView(agent)
			return tick.SwitchNow(c.p.db, agent, call.By, c.p.midTurn(agent), stop, db.Now())
		}
	}
	if c.lc.Mover == nil {
		return false, addr.Ref(agent) + ": the move is the handoff's, which this daemon has not built", nil
	}
	return c.lc.Mover.MoveNow(agent, account, model, call.By, stop)
}

// cancelMove is agent.move_cancel over the lifecycle's mover or, with no move kept, over the settings switch.
func (c controls) cancelMove(_ sessionrpc.Call, agent string) (bool, string, error) {
	if switching, err := c.switching(agent); err != nil {
		return false, "", err
	} else if switching {
		defer c.p.RefreshView(agent)
		return tick.CancelSwitch(c.p.db, agent)
	}
	if c.lc.Mover == nil {
		return false, addr.Ref(agent) + ": the move is the handoff's, which this daemon has not built", nil
	}
	return c.lc.Mover.CancelMove(agent)
}

// switching is whether agent.move_now and agent.move_cancel are about agent's settings switch: it has one and no move of its account.
func (c controls) switching(agent string) (bool, error) {
	row, err := db.GetAgentState(c.p.db, agent)
	if err != nil {
		return false, err
	}
	move, err := db.LiveSwitch(c.p.db, row, db.Now())
	if err != nil || move.Pending() || move != nil && move.Phase == db.SwitchSaving {
		return false, err
	}
	return tick.Switching(c.p.db, agent)
}

// Context is the model id and context figures of an agent on an account (agent.strip).
// The tokens and limit are the ones the policy tick judges the agent by.
func (p *Parts) Context(agent, account string) (string, *int, *int64, int) {
	if p.LC == nil {
		return "", nil, nil, 0
	}
	tu := tickUsage{p: p, u: p.LC.usage, roster: p.LC.roster}
	st := tu.ReadForAgent(agent, account)
	var used *int64
	if st.TrustedCtxUsed != nil {
		n := int64(*st.TrustedCtxUsed)
		used = &n
	}
	return st.ModelID, st.TrustedCtxPct, used, tu.ContextLimit(agent, st.ModelID, st.ContextWindow)
}

// UsableTools is the tools agent may move to (lifecycle.Launcher.UsableTools); nil before the lifecycle is built.
func (p *Parts) UsableTools(agent string) []string {
	if p.LC == nil {
		return nil
	}
	return p.LC.Launch.UsableTools(agent)
}

// stopServer is agent.server.stop's reach: a session on a runner is asked there (runner.server.stop), one here ends its own server.
func stopServer(cfg Config) func(agent string, port int) (int, error) {
	if cfg.StopServer == nil {
		return nil
	}
	return func(agent string, port int) (int, error) {
		if cfg.Nodes != nil {
			if node, err := cfg.Nodes.SessionNode(agent); err != nil {
				return 0, err
			} else if node != "" && node != cfg.Nodes.Self {
				n, err := cfg.Nodes.StopServer(node, agent, port)
				if errors.Is(err, nodes.ErrOffline) {
					err = sessionrpc.ErrServerMachineOffline
				}
				return n, err
			}
		}
		return cfg.StopServer(agent, port)
	}
}
