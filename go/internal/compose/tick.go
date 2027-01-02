package compose

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrank"
	"github.com/handline/handline/go/internal/gates"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/office"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/scheduler/dangling"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/session"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/scheduler/worktreelock"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// This file builds the policy tick. With TickConfig.Terminals it supervises the terminal agents, reading their sessions from
// <config dir>/sessions/<pid>.json. Folding the day is a model call and is not part of this tick.

// Tick is the policy tick and what it needs beside the lifecycle.
type Tick struct {
	Tick *tick.Tick
	Loop *tick.Loop

	dev       *tick.DevMode
	restarted bool
	// Startup is the daemon's start, run once before the first tick: reconcile, bring up the agents with work waiting, settle old messages,
	// and try every pending one.
	Startup func()
	// gates opens the gate tasks on its own clock until its stop closes, which Start does when the loop ends.
	gates *gates.Sweep
	// chat reads the Chat agents' holders until its context ends, which Start does when the loop ends; nil without terminals.
	chat func(ctx context.Context)
}

// Restarting says the loop ended because the executable changed and started clean: the caller releases the lock and the database, then
// calls Restart.
func (t *Tick) Restarting() bool { return t.restarted }

// Restart execs the daemon's own executable again; it returns only when that fails.
func (t *Tick) Restart() error { return t.dev.Restart() }

// TickConfig is what only the daemon main knows beyond Config.
type TickConfig struct {
	// Stop ends the loop when closed; Why says what closed it, for the loop's last line.
	Stop <-chan struct{}
	Why  func() string
	// Terminals puts the terminal agents under this tick: it wakes, closes, restarts and hands off their sessions. Their agent_view rows
	// are not written by this tick.
	Terminals bool
}

// Tick builds the tick. The lifecycle must be built and the database bound.
func (p *Parts) Tick(cfg Config, tc TickConfig) *Tick {
	lc, q, home := p.LC, p.db, cfg.Home
	env := lc.Env
	uenv := lc.usage
	now := func() int64 { return nowOf(cfg.Now)().Unix() }
	logLine := func(s string) { cfg.Log("%s", s) }
	tu := tickUsage{p: p, u: uenv, roster: lc.roster}
	view := p.agentView(cfg, tc.Terminals, tu)
	p.view.Store(view)
	if cfg.Turns != nil && tc.Terminals {
		cfg.Turns.OnChange(view.RefreshOne)
		cfg.Turns.OnEnd(p.sessionPid, func(string) { p.WakeSweep() })
	}
	agents := func() []string { return p.tickAgents(tc.Terminals) }
	logins := loginRecovery{accounts: team.Accounts{Home: home}, nodes: cfg.Nodes}
	restartOnNewLogin := func(agent string) (bool, string) {
		m := lc.Manager
		st := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
		ok, said, err := m.RestartAgent(agent, st, lifecycle.RestartOpts{By: "the daemon, after a new login", Cause: "restart", ColdByPolicy: true})
		if err != nil {
			said = err.Error()
		}
		if ok && err == nil {
			return true, said
		}
		cfg.Log("  %s: restarting it on the new login: %s", agent, said)
		// Closed and not started again: the restart is owed, and the wake that pays it needs an agent that is not stalled.
		row, err := db.GetAgentState(m.Q, agent)
		return err == nil && row.Closed(), said
	}
	reconciler := &lifecycle.Reconciler{Q: q, Log: logLine, Ports: lifecycle.ReconcilerPorts{
		Agents:     agents,
		Registered: func() ([]string, error) { return paths.ReadAgents(home) },
		Observe: func(names []string, terminals map[string]string) map[string]session.Observed {
			if !tc.Terminals {
				return map[string]session.Observed{}
			}
			return p.observeTerminals(names, terminals)
		},
		ResumeHandoff: func(_ db.Q, row sessionstate.End) error { return lc.Mover.ResumeHandoff(row) },
		SettleEnding:  lc.Mover.SettleEnding,
		TakeTerminal:  lc.Manager.Typing.TakeTerminal,
		WaitingFor:    func(q db.Q, agent string) (bool, error) { return lc.Manager.WaitingFor(agent) },
		WakeAgent: func(q db.Q, agent string) (bool, string, error) {
			return lc.Manager.WakeAgent(agent, lifecycle.WakeOpts{})
		},
		QueuedOrIdle: func(q db.Q, agent, why string, expected *db.AgentState) (string, error) {
			return tick.QueuedOrIdle(q, agent, why, expected)
		},
		RefreshView: func(_ db.Q, agent string) { view.RefreshOne(agent) },
		LiftLogin: logins.lift(func(q db.Q, agent, acct string) bool {
			to, _ := lc.Launch.Place(agent, map[string]string{acct: "is logged out"}, lifecycle.ForTheDaemon)
			return to != ""
		}, func(q db.Q, agent string) bool {
			sent, err := p.resumeAfterLogin(env, q, agent)
			if err != nil {
				cfg.Log("  %s: telling it its login works again: %v", agent, err)
			}
			return sent
		}, restartOnNewLogin),
		StillDrawn:       env.SessionStillDrawn,
		ResumableSession: func(q db.Q, agent string) string { return p.resumableSession(q, agent, tu) },
		Resolve: func(tx db.Q, id int64, why string) (func() error, error) {
			resolved, ok, _, err := env.ResolveWrite(tx, supervisor.ResolveIn{RID: id, Verdict: why})
			if err != nil || !ok {
				return nil, err
			}
			return func() error { _, err := env.ResolveTell(q, resolved); return err }, nil
		},
		Term: reconcileTerm{p: p, on: tc.Terminals},
		Now:  now,
	}}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-tc.Stop
		cancel()
	}()
	poller := newPoller(ctx, cfg, uenv, q)
	p.polls = append(p.polls, poller)
	pollUsage := func(db.Q) error { poller.Start(ctx); return nil }
	t := &tick.Tick{Q: q, Log: logLine, Now: now,
		Host:      tickHost{p: p, terminals: tc.Terminals},
		Usage:     tu,
		Delivery:  tickDelivery{env: env},
		Messaging: tickMessaging{env: env},
		Lifecycle: &tickLifecycle{m: lc.Manager},
		Handoff:   tickHandoff{ho: lc.Handoff, mv: lc.Mover},
		Login:     logins.withRelogin(logins.ports(uenv.EndedWhy, uenv.PausedWhy)),
		Reconcile: tickReconciler{r: reconciler},
		Sweeps: tick.Sweeps{
			BlockedSweep:    func(db.Q, int64) {}, // dialogs on a screen: this tick reads none
			SettleWakes:     func(db.Q) error { return lc.Manager.SettleWakeLaunches() },
			CollectSnapshot: func(db.Q) error { return nil }, // no screen is read
			PollUsage:       pollUsage,
			RelinkAccounts:  func() (map[string][]string, error) { return team.RelinkAll(home, logLine), nil },
		},
		Observe: tickObserve{u: uenv, board: p.db, home: home, now: nowOf(cfg.Now), out: newLoginMemo(home)},
	}
	t.OnSlow = func(line string) { p.slowTick.Store(&slowTick{line, time.Now()}) }
	if cfg.Machine != nil {
		t.Load = func() float64 {
			if m := cfg.Machine(); m != nil {
				return m.Load1
			}
			return 0
		}
	}
	t.Login.NoRoomWake = lc.Launch.NoRoomWake
	t.Login.Replacement = func(agent, exclude string) string {
		var skip map[string]string
		if exclude != "" {
			skip = map[string]string{exclude: "is logged out"}
		}
		to, _ := lc.Launch.PlaceFit(agent, skip)
		return to
	}
	t.View = view.RefreshOne
	t.Hold = func() func() {
		panes, procs := lc.term.Hold(), holdProcs()
		return func() { panes(); procs() }
	}
	t.Passes = append(p.passes(cfg, t), agentViewPass(view))
	if tc.Terminals {
		strays := &dangling.Sweep{Q: q, Home: home, Ports: danglingPorts{p: p}, Log: cfg.Log}
		t.Passes = append(t.Passes, tick.NamedSweep{Name: "dangling-terminals", Run: func(_ db.Q, now int64) error { return strays.Run(now) }})
	}
	dev := &tick.DevMode{Enabled: func() bool { return settingsreg.On(home, "dev_mode") }, Log: logLine, Now: nowOf(cfg.Now)}
	dev.Exe, _ = os.Executable()
	dev.Baseline()
	fds := &housekeeping.FDs{Log: logLine}
	folds := rulesFold(cfg, q, uenv)
	dream := p.memoryDream(cfg, folds)
	folds.Dream = func(ctx context.Context, person string) {
		if err := dream.Run(ctx, person); err != nil {
			cfg.Log("memory dream %s: %v", person, err)
		}
	}
	loop := &tick.Loop{Tick: t, Log: logLine, Stop: tc.Stop, Why: tc.Why, Dev: dev, Wake: p.wake, Act: p.acts, Housekeeping: []tick.NamedSweep{
		{Name: "agent looks", Run: func(q db.Q, _ int64) error { return team.AssignLooks(q) }},
		{Name: "office desks", Run: func(_ db.Q, now int64) error { return office.FillDesks(q, now) }},
		{Name: "fd check", Run: func(db.Q, int64) error { fds.Check(); return nil }},
		{Name: "rules fold", Run: func(db.Q, int64) error { folds.Check(ctx); return nil }},
		{Name: "event noise", Run: (&housekeeping.EventNoise{}).Check},
		{Name: "log rotation", Run: func(db.Q, int64) error { return housekeeping.RotateLogs(home) }},
		{Name: "attachment sweep", Run: func(q db.Q, _ int64) error { return attachments.New(home).Sweep(q) }},
		{Name: "handoff archive", Run: func(_ db.Q, now int64) error { return handoff.SweepArchive(home, time.Unix(now, 0)) }},
		{Name: "worktree locks", Run: func(q db.Q, _ int64) error { return releaseWorktreeLocks(q, home, lc.Desks.Disk) }},
		{Name: "disk watch", Run: (&housekeeping.DiskWatch{Home: home, Log: logLine, Free: cfg.DiskFree,
			Floor: func() int64 { return housekeeping.DiskLow }}).Check},
		{Name: "login watch", Run: (&housekeeping.LoginWatch{Home: home}).Check},
		{Name: "worktree sizes", Run: (&housekeeping.WorktreeSizes{Log: logLine}).Check},
	}, Signalled: func() bool {
		select {
		case <-tc.Stop:
			return true
		default:
			return false
		}
	}}
	if paths.IsLive(home) { // a test daemon on a copy of the board knows the folders, not the sessions at work in them
		loop.Housekeeping = append(loop.Housekeeping,
			tick.NamedSweep{Name: "worktree clean", Run: (&housekeeping.WorktreeClean{Log: logLine}).Check},
			tick.NamedSweep{Name: "task branches", Run: (&housekeeping.TaskBranches{Home: home, Log: logLine}).Check},
			tick.NamedSweep{Name: "git maintenance", Run: (&housekeeping.GitMaintenance{Log: logLine, Stop: tc.Stop}).Check})
	}
	startup := func() {
		runStartup(logLine, startPorts{Reconcile: reconciler.Reconcile, SettleWakes: lc.Manager.SettleWakeLaunches, StartWaiting: t.StartWaiting,
			Settle: func() error { return env.SettleInterruptedSends(q) }})
	}
	tk := &Tick{Tick: t, Loop: loop, dev: dev, Startup: startup, gates: &gates.Sweep{DB: q, Home: home, Tell: env, Log: cfg.Log}}
	if tc.Terminals && p.chat != nil {
		tk.chat = func(ctx context.Context) {
			p.chat.Run(ctx, p.chatAgents, time.Second)
		}
	}
	return tk
}

// startPorts are the steps of the daemon's start.
type startPorts struct {
	Reconcile    func() ([]string, error)
	SettleWakes  func() error
	StartWaiting func() []string
	Settle       func() error
}

// runStartup is the daemon's start, in this order: reconcile; settle what a send cut off by the stop left (a say marked delivered with no send
// record, a request told but never marked typed) so that it goes first, to agents already free; start the agents with work waiting and no session.
// A reconcile that fails ends the start: starting agents on state it did not settle would act on a wrong picture.
func runStartup(log func(string), s startPorts) {
	log("daemon starting - reconciling")
	actions, err := s.Reconcile()
	for _, a := range actions {
		log("  " + a)
	}
	if err != nil {
		log(fmt.Sprintf("  reconcile: %v - the rest of the start is skipped", err))
		return
	}
	if s.SettleWakes != nil {
		if err := s.SettleWakes(); err != nil {
			log(fmt.Sprintf("  settle wakes: %v - the rest of the start is skipped", err))
			return
		}
	}
	if err := s.Settle(); err != nil {
		log(fmt.Sprintf("  settle interrupted sends: %v", err))
	}
	for _, a := range s.StartWaiting() {
		log("  " + a)
	}
}

// Start runs the loop until Stop closes and returns a channel that closes when the tick in hand has finished. The daemon closes the
// database only after that: a close or a wake cut off by the process ending leaves a half write.
func (t *Tick) Start() (done <-chan struct{}) {
	d := make(chan struct{})
	gatesStop, gatesDone := make(chan struct{}), make(chan struct{})
	chatCtx, chatStop := context.WithCancel(context.Background())
	chatDone := make(chan struct{})
	go func() {
		defer close(gatesDone)
		if t.gates != nil {
			t.gates.Run(gatesStop)
		}
	}()
	go func() {
		defer close(d)
		if t.Startup != nil {
			t.Startup()
		}
		if t.chat != nil {
			go func() { defer close(chatDone); t.chat(chatCtx) }()
		} else {
			close(chatDone)
		}
		t.restarted = t.Loop.Run()
		close(gatesStop) // the loop ended (a stop or a restart): the gate pass stops too, and done waits for it
		chatStop()
		<-chatDone
		<-gatesDone
	}()
	return d
}

// tickAgents is the agents the tick supervises: every one when terminals is set, else none.
func (p *Parts) tickAgents(terminals bool) []string {
	if !terminals {
		return nil
	}
	return paths.ListAgents(p.home)
}

// reconcileTerm is what the reconciler asks of a terminal. It reads no screen: a stalled agent's trust prompt and dialog count as gone,
// and a session is idle when its own file says so.
type reconcileTerm struct {
	p  *Parts
	on bool
}

func (t reconcileTerm) Available() bool {
	return t.on && t.p.LC != nil && t.p.LC.term.Backend.Available()
}
func (reconcileTerm) TrustPromptGone(string) bool        { return true }
func (reconcileTerm) ScreenBlocker(string) *term.Blocker { return nil }
func (t reconcileTerm) IdleNow(handle string) bool {
	agent := t.p.agentAt(handle)
	return agent != "" && t.p.agentState(agent).Typeable()
}

// tickHost is tick.Host over the terminal agents' sessions, with terminals.
type tickHost struct {
	p         *Parts
	terminals bool
}

func (h tickHost) Agents() []string   { return h.p.tickAgents(h.terminals) }
func (h tickHost) Accounts() []string { return paths.ListAccounts(h.p.home) }

func (h tickHost) SessionAlive(agent string) bool {
	return h.terminals && h.p.sessionStatus(agent) != ""
}

// SessionIdle: its turn has ended, background work or not (a restart must not cut a turn short).
func (h tickHost) SessionIdle(agent string) bool {
	return h.terminals && h.p.agentState(agent).Typeable()
}

func (h tickHost) MidTurn(agent string) bool { return h.terminals && h.p.midTurn(agent) }

// RunningAccount is the account the terminal session runs under; "" when unknown, which never contradicts the recorded account.
func (h tickHost) RunningAccount(agent string) string {
	if p := h.p; h.terminals && p.LC != nil {
		if _, acct, found := p.terminalSession(agent, p.LC.term.LocalTerminals()); found == sessionFound {
			return acct
		}
	}
	return ""
}

// resumableSession is the session id to remember for a closed agent: the one its statusline or session file gave, else the one stored.
func (p *Parts) resumableSession(q db.Q, agent string, tu tickUsage) string {
	acct, _ := team.CurrentAccount(q, agent)
	if sid := tu.ReadForAgent(agent, acct).SessionID; sid != "" {
		return sid
	}
	if _, _, identified, _, err := db.CurrentSession(q, agent); err != nil || identified {
		return ""
	}
	if row, err := db.GetAgentState(q, agent); err == nil && row != nil {
		return row.ResumeSession.String
	}
	return ""
}

// sessionStatus is what the agent's terminal session says of itself, "" when none runs. A session in the file with no status reads "unknown".
func (p *Parts) sessionStatus(agent string) string {
	if p.LC == nil {
		return ""
	}
	rec, _, found := p.terminalSession(agent, p.LC.term.LocalTerminals())
	switch {
	case found == sessionNone:
		return ""
	case found == sessionUnknown || rec.Status == "":
		return "unknown" // a process runs, and what it says of itself cannot be read: alive, not idle
	}
	return rec.Status
}

// agentAt is the terminal agent whose terminal is handle.
func (p *Parts) agentAt(handle string) string {
	for _, a := range paths.ListAgents(p.home) {
		if row, err := db.GetAgentState(p.db, a); err == nil && row != nil && row.Terminal.String == handle {
			return a
		}
	}
	return ""
}

// observeTerminals is session/observe for the terminal agents: whether each one's terminal is listed and which session runs in it.
func (p *Parts) observeTerminals(names []string, terminals map[string]string) map[string]session.Observed {
	out := map[string]session.Observed{}
	if p.LC == nil {
		return out
	}
	live := p.LC.term.LiveTerminals() // nil: the host could not say, which is not "gone"
	for _, a := range names {
		if terminals[a] == "" || live == nil {
			continue
		}
		alive := live[terminals[a]]
		o := session.Observed{TerminalAlive: &alive, SessionSeen: true}
		switch rec, _, found := p.terminalSession(a, live); found {
		case sessionFound:
			pid := rec.Pid
			o.SessionPID = &pid
		case sessionUnknown:
			// Could not look: not "no session". A runner that says nothing has run in the session's pane for a minute has looked for us.
			node, local, onRunner := term.OnRunner(terminals[a])
			o.Ended = onRunner && p.runnerEnded != nil && p.runnerEnded(node, local, p.launchedAt(a))
			o.SessionSeen = o.Ended
		}
		out[a] = o
	}
	return out
}

// tickUsage is tick.Usage over the usage package.
type tickUsage struct {
	p      *Parts
	u      *usage.Env
	roster *team.Roster
}

func statusOf(st *usage.AccountStatus) tick.Status {
	out := tick.Status{ModelID: st.ModelID, SessionID: st.SessionID, TranscriptPath: st.Transcript,
		ShortTrusted: st.ShortTrusted(), LongTrusted: st.LongTrusted(), WeekLine: st.WeekLine,
		TrustedCtxPct: st.TrustedCtxPct()}
	if used := st.TrustedCtxUsed(); used != nil {
		n := int(*used)
		out.TrustedCtxUsed = &n
		out.ContextWindow = st.CtxSize
	}
	return out
}

func (t tickUsage) AccountReading(q db.Q, agent string) (tick.AccountReading, bool) {
	r, ok, err := team.ReadAccount(t.p.db, agent, func() string { return t.u.ReportedAccount(agent) })
	if err != nil || !ok {
		return tick.AccountReading{}, false
	}
	return tick.AccountReading{Account: r.Account, Source: r.Source}, true
}

func (t tickUsage) Label(acct string) string { return t.u.NameOf(acct) }

func (t tickUsage) ReadForAgent(agent, acct string) tick.Status {
	reading := t.u.ReadForAgent(agent, acct)
	runner, identified, sameMachine := lifecycle.FilterSessionReading(t.p.db, agent, reading)
	st := statusOf(reading)
	if acct == "" || t.p.LC == nil {
		return st
	}
	if !runner && sameMachine {
		t.fillFromSessionWithIdentity(agent, acct, &st, identified)
	}
	return st
}

// fillFromSession completes a terminal agent's reading from its session file and transcript where the statusline gave none: the session
// id, and the context the newest reply says the window holds.
func (t tickUsage) fillFromSession(agent, acct string, st *tick.Status) {
	const identified = false
	t.fillFromSessionWithIdentity(agent, acct, st, identified)
}

func (t tickUsage) fillFromSessionWithIdentity(agent, acct string, st *tick.Status, identified bool) {
	if st.SessionID == "" {
		if rec, _, found := t.p.terminalSession(agent, t.p.LC.term.LocalTerminals()); found == sessionFound {
			st.SessionID = rec.SessionID
		}
	}
	if st.SessionID == "" && !identified {
		st.SessionID, _ = db.LiveChatSession(t.p.db, agent)
	}
	if st.SessionID == "" || st.TrustedCtxUsed != nil {
		return
	}
	if st.TranscriptPath == "" {
		st.TranscriptPath = t.p.LC.Handoff.FindTranscript(st.SessionID, acct)
	}
	if used, model, window, ok := sessionContext(st.TranscriptPath); ok {
		n := int(used)
		st.TrustedCtxUsed, st.ModelID = &n, model
		st.ContextWindow = window
		if window > 0 {
			pct := usage.ContextPercent(used, window)
			st.TrustedCtxPct = &pct
		}
	}
}

// ContextLimit is the context limit an agent works to: its own figure, held to a share of the model's window when the window is known.
func (t tickUsage) ContextLimit(agent, modelID string, window int64) int {
	cfg, _ := t.roster.Read(agent)
	limit := int(team.ContextTokensOf(cfg))
	if window == 0 {
		window = usage.ContextWindow(modelID)
	}
	if window > 0 {
		limit = min(limit, max(1, int(float64(window)*tick.ContextClampFraction)))
	}
	return limit
}

// limitAt is when the limit the agent's last turn ended on was hit, ok false when it did not end on one.
func (t tickUsage) limitAt(q db.Q, agent string) (int64, bool) {
	at, err := handoff.AtLimit(q, agent)
	if err != nil || at == nil {
		return 0, false
	}
	switch v := at["at"].(type) {
	case int64:
		return v, true
	case float64:
		return int64(v), true
	}
	return 0, false
}

func (t tickUsage) AtLimit(q db.Q, agent string) *tick.Limit {
	at, err := handoff.AtLimit(q, agent)
	if err != nil || at == nil {
		return nil
	}
	text, _ := at["limit"].(string)
	source, _ := at["limit_source"].(string)
	return &tick.Limit{Text: text, Source: source}
}

func (t tickUsage) Settle(q db.Q, agent string) { t.u.SettleColdStart(q, agent) }

// tickDelivery is tick.Delivery over the supervisor's delivery; a call that fails says nothing.
type tickDelivery struct{ env *supervisor.Env }

func (d tickDelivery) NoteFailure(agent, why string) { d.env.NoteFailure(agent, why) }
func (d tickDelivery) TrackBackgroundWork(q db.Q, agent string, row *db.AgentState) {
	d.env.TrackBackgroundWork(q, agent, row)
}
func (d tickDelivery) DeliverQueued(q db.Q, agent string) bool {
	sent, _ := d.env.DeliverQueued(q, agent)
	return sent
}
func (d tickDelivery) NudgeForgottenResolve(q db.Q, agent string, row *db.AgentState, now int64) {
	d.env.NudgeForgottenResolve(q, agent, row, now)
}
func (d tickDelivery) SessionPresent(agent string) bool {
	ok, _ := d.env.SessionPresent(agent)
	return ok
}
func (d tickDelivery) HasBackgroundWork(q db.Q, agent string) bool {
	ok, _ := d.env.HasBackgroundWork(q, agent)
	return ok
}
func (d tickDelivery) SubagentWait(agent string, now int64) string {
	return d.env.SubagentWait(agent, now)
}

// tickMessaging is tick.Messaging over the supervisor's landing and messaging.
type tickMessaging struct{ env *supervisor.Env }

func (m tickMessaging) LandingSweep(q db.Q, agent string)    { m.env.LandingSweep(q, agent) }
func (m tickMessaging) TellUndelivered(q db.Q, agent string) { m.env.TellUndelivered(q, agent) }

// tickLifecycle is tick.Lifecycle over the lifecycle manager.
type tickLifecycle struct {
	m    *lifecycle.Manager
	wait time.Duration                            // tickWakeWait unless a test sets it
	wake func(agent string) (bool, string, error) // the manager's wake unless a test sets it

	mu      sync.Mutex
	running map[string]bool
	failed  map[string]wakeResult
}

func sessionOf(st tick.Status) lifecycle.SessionStatus {
	return lifecycle.SessionStatus{SessionID: st.SessionID}
}

func (l *tickLifecycle) WaitingFor(_ db.Q, agent string) bool {
	ok, _ := l.m.WaitingFor(agent)
	return ok
}
func (l *tickLifecycle) ResumableWithoutTerminal(row *db.AgentState) bool {
	return l.m.ResumableWithoutTerminal(row)
}

// tickWakeWait is how long the tick waits for a wake it started: one that takes longer is settled in a later tick.
const tickWakeWait = 500 * time.Millisecond

// wakeResult is what a wake the tick started left behind.
type wakeResult struct {
	ok   bool
	said string
}

// WakeAgent starts the agent's wake and waits only a moment for it. A wake can hold the tick for as long as a session takes to appear
// (and a failed one for all of it), and every other agent is supervised by the same tick, so one that is still going on returns
// tick.WakePending and a failed one is told by the tick that follows. A wake that worked is not kept: the session it brought up is
// what the next tick sees.
func (l *tickLifecycle) WakeAgent(_ db.Q, agent string) (bool, string) {
	l.mu.Lock()
	if l.running == nil {
		l.running, l.failed = map[string]bool{}, map[string]wakeResult{}
	}
	if r, done := l.failed[agent]; done {
		delete(l.failed, agent)
		l.mu.Unlock()
		return r.ok, r.said
	}
	if l.running[agent] {
		l.mu.Unlock()
		return false, tick.WakePending
	}
	l.running[agent] = true
	l.mu.Unlock()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer func() {
			if r := recover(); r != nil { // the tick's own guard is not on this goroutine: a panic here is the wake's failure
				l.mu.Lock()
				delete(l.running, agent)
				l.failed[agent] = wakeResult{false, fmt.Sprint(r)}
				l.mu.Unlock()
			}
		}()
		wake := l.wake
		if wake == nil {
			wake = func(a string) (bool, string, error) { return l.m.WakeAgent(a, lifecycle.WakeOpts{}) }
		}
		ok, said, err := wake(agent)
		if err != nil {
			ok, said = false, err.Error()
		}
		l.mu.Lock()
		delete(l.running, agent)
		if !ok {
			l.failed[agent] = wakeResult{ok, said}
		}
		l.mu.Unlock()
	}()
	wait := l.wait
	if wait == 0 {
		wait = tickWakeWait
	}
	select {
	case <-finished:
		l.mu.Lock()
		r, failed := l.failed[agent]
		delete(l.failed, agent) // told now
		l.mu.Unlock()
		if failed {
			return false, r.said
		}
		return true, ""
	case <-time.After(wait):
		return false, tick.WakePending
	}
}
func (l *tickLifecycle) StartOrWakeNeeded(_ db.Q, agent string, row *db.AgentState) *tick.Need {
	kind, what, err := l.m.StartOrWakeNeeded(agent, row)
	if err != nil || kind == "" {
		return nil
	}
	return &tick.Need{Kind: kind, What: what}
}
func (l *tickLifecycle) WorkRank(_ db.Q, agent string, row *db.AgentState) (workrank.WorkRank, error) {
	return l.m.WorkRank(agent, row)
}
func (l *tickLifecycle) StartForWork(_ db.Q, agent string) string {
	said, err := l.m.StartForWork(agent)
	if err != nil {
		return addr.Ref(agent) + ": could not start for work: " + err.Error()
	}
	return said
}
func (l *tickLifecycle) ColdBeforeSend(_ db.Q, agent string, row *db.AgentState, now int64, st tick.Status) *bool {
	tried, closed, err := l.m.ColdBeforeTyping(agent, row, now, sessionOf(st))
	if err != nil || !tried {
		return nil
	}
	return &closed
}
func (l *tickLifecycle) ShouldClose(_ db.Q, agent, state string, row *db.AgentState, now int64, st tick.Status) bool {
	yes, _ := l.m.ShouldClose(agent, state, row, now, st.SessionID)
	return yes
}
func (l *tickLifecycle) CloseAgent(_ db.Q, agent string, st tick.Status) (bool, string) {
	ok, said, err := l.m.CloseAgent(agent, sessionOf(st), lifecycle.CloseOpts{})
	if err != nil {
		return false, err.Error()
	}
	return ok, said
}
func (l *tickLifecycle) RestartAgent(_ db.Q, agent string, st tick.Status, by string, applying []string, cause string, fresh bool) (bool, string) {
	ok, said, err := l.m.RestartAgent(agent, sessionOf(st), lifecycle.RestartOpts{Fresh: fresh, By: by, Applying: applying, Cause: cause,
		Quiet: cause == tick.CauseCLIUpdated})
	if err != nil {
		return false, err.Error()
	}
	return ok, said
}
func (l *tickLifecycle) RestartNow(_ db.Q, agent string, st tick.Status, by string, applying []string, cause string) (bool, string) {
	ok, said, err := l.m.RestartAgent(agent, sessionOf(st), lifecycle.RestartOpts{Fresh: true, Force: true, Person: true, By: by, Applying: applying, Cause: cause})
	if err != nil {
		return false, err.Error()
	}
	return ok, said
}
func (l *tickLifecycle) ModelRefusal(agent string) string { return l.m.Launch.ModelRefusal(agent) }
func (l *tickLifecycle) CannotStart(agent string) hold.Reason {
	if l.m.CannotStart == nil {
		return hold.Reason{}
	}
	return l.m.CannotStart(agent)
}
func (l *tickLifecycle) Relocates(agent string) bool {
	return l.m.Relocates != nil && l.m.Relocates(agent)
}
func (l *tickLifecycle) TriggersApply(row *db.AgentState) bool {
	return row != nil && lifecycle.TriggersApply(row)
}

// tickHandoff is tick.Handoff: the note, the handoff itself and the move to another account.
type tickHandoff struct {
	ho *handoff.Env
	mv *lifecycle.Mover
}

func (h tickHandoff) RunPendingMove(_ db.Q, agent string) bool {
	acted, err := h.mv.RunPendingMove(agent)
	if err != nil {
		h.mv.M.Log("  %s: its kept move broke off - %v", agent, err)
	}
	return acted
}
func (h tickHandoff) SettleOwedClear(_ db.Q, agent string) bool {
	owed, _ := h.mv.SettleOwedClear(agent)
	return owed
}
func (h tickHandoff) SettleEnding(_ db.Q, agent string) {
	if err := h.mv.SettleEnding(agent); err != nil {
		h.mv.M.Log("  %s: its ending session was not settled - %v", agent, err)
	}
}
func (h tickHandoff) Movable(kind string) bool { return lifecycle.MovableTrigger(kind) }
func (h tickHandoff) MovePlan(_ db.Q, agent, kind string) (string, string) {
	dest, why, err := h.mv.MovePlan(agent, kind, false)
	if err != nil {
		return "", err.Error()
	}
	return dest, why
}
func (h tickHandoff) MoveToRoom(_ db.Q, agent string, t tick.Trigger) bool {
	moved, _ := h.mv.MoveToRoom(agent, lifecycle.HandoffTrigger{Kind: t.Kind, Reason: t.Reason})
	return moved
}
func (h tickHandoff) CompactWaits(_ db.Q, agent string) bool {
	waits, err := h.mv.CompactWaits(agent)
	if err != nil {
		h.mv.M.Log("  %s: could not tell whether its compact waits for its task: %v", agent, err)
	}
	return waits && err == nil
}
func (h tickHandoff) PerformHandoff(_ db.Q, agent string, t tick.Trigger, dest string) bool {
	ok, err := h.mv.PerformHandoff(agent, lifecycle.HandoffTrigger{Kind: t.Kind, Reason: t.Reason}, dest)
	return ok && err == nil
}
func (h tickHandoff) NoteHold(_ db.Q, agent string, now int64) bool {
	hold, _ := h.ho.Hold(agent, "close", now)
	return hold
}
func (h tickHandoff) NoteAtCacheEdge(_ db.Q, agent string, now int64, st tick.Status) {
	h.ho.AtCacheEdge(agent, now, st.TranscriptPath)
}

// tickReconciler is tick.Reconciler over the lifecycle's reconciler.
type tickReconciler struct{ r *lifecycle.Reconciler }

func (t tickReconciler) Sweep(_ db.Q, actions *[]string) { t.r.Sweep(actions) }
func (t tickReconciler) ExpireHandoffs(db.Q) []string {
	out, _ := t.r.ExpireHandoffs()
	return out
}
func (t tickReconciler) StallAgent(_ db.Q, agent string, actions *[]string, err error, kind string) {
	t.r.StallAgent(agent, actions, err, kind)
}

// tickObserve is tick.Observe over the usage package.
type tickObserve struct {
	u     *usage.Env
	board *sql.DB // the board, whose connections hold the people's stores
	home  string
	now   func() time.Time
	out   *loginMemo
}

// loginMemo keeps whether each account could not be used for LoginCheckCooldownS, as the usage poll spaces its own login checks: on macOS
// the check is a keychain subprocess, too much for every sample.
type loginMemo struct {
	ask func(acct string, now int64) bool
	mu  sync.Mutex
	at  map[string]loginAnswer
}

func newLoginMemo(home string) *loginMemo {
	ask := func(acct string, now int64) bool {
		_, out := team.Accounts{Home: home}.GoneSince(acct, float64(now))
		return out
	}
	return &loginMemo{ask: ask, at: map[string]loginAnswer{}}
}

type loginAnswer struct {
	asked int64
	out   bool
}

func (m *loginMemo) loggedOut(acct string, now int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.at[acct]; ok && now-a.asked < states.LoginCheckCooldownS {
		return a.out
	}
	out := m.ask(acct, now)
	m.at[acct] = loginAnswer{now, out}
	return out
}

func (o tickObserve) ReadAccount(acct string) tick.Status { return statusOf(o.u.Read(acct)) }
func (o tickObserve) RecordUsageSample(q db.Q, acct string, _ tick.Status) error {
	now := o.now().Unix()
	if err := store.AttachOwnerOf(o.board, o.home, acct); err != nil { // an account added since the start: its owner's store is made here
		return err
	}
	return o.u.RecordSample(q, acct, o.u.Read(acct), now, o.out.loggedOut(acct, now))
}
func (o tickObserve) PruneUsageSamples(q db.Q) error {
	_, err := o.u.PruneSamples(q)
	return err
}
func (o tickObserve) IngestTokens(q db.Q, acct string) error {
	if err := store.AttachOwnerOf(o.board, o.home, acct); err != nil { // an account added since the start: its owner's store is made here
		return err
	}
	_, err := o.u.IngestTokens(q, acct, usage.BytesPerTick)
	return err
}
func (o tickObserve) PruneTokens(db.Q) error {
	_, err := o.u.PruneTokens(o.board)
	return err
}
func (o tickObserve) RefreshDollarPace(q db.Q) error {
	return o.u.RefreshDollarPace(q, o.now().Unix(), false)
}
func (o tickObserve) RefreshFactors(q db.Q) error {
	return o.u.RefreshFactors(q, o.now().Unix(), false)
}

// releaseWorktreeLocks lets go of every lock a session that is gone took (worktreelock.Sweep), over each linked worktree of the
// repositories the agents work in, each repository listed once on the machine it is on (diskOf, nil for this one): a retired agent's is
// let go too, and so is one whose folder was deleted. A machine that cannot be reached now is passed over.
func releaseWorktreeLocks(q db.Q, home string, diskOf func(agent string) (worktreepool.Disk, string)) error {
	rows, err := db.AllAgentStates(q)
	if err != nil {
		return err
	}
	type folder struct {
		agent, repo string
		ofRoster    bool
	}
	var repos []folder
	roster := team.NewRoster(home)
	for _, a := range paths.ListAgents(home) {
		repos = append(repos, folder{a, lifecycle.ExpandRepo(roster.RepoOf(a)), true})
	}
	for _, r := range rows {
		// a repo its row does not name is reached through a worktree
		repos = append(repos, folder{agent: r.Agent, repo: r.Worktree.String})
	}
	seen := map[worktreepool.Disk]map[string]bool{}
	for _, f := range repos {
		var d worktreepool.Disk = worktreepool.Local{}
		remote := false
		if diskOf != nil {
			got, why := diskOf(f.agent)
			if why != "" {
				continue
			}
			if got != nil {
				d, remote = got, true
			}
		}
		switch {
		case f.ofRoster:
		case remote:
			f.repo = worktreepaths.RecordedPath(f.repo) // a folder on another machine is not on this disk to look at
		default:
			f.repo = worktreepaths.WorktreePath(f.repo)
		}
		if f.repo == "" {
			continue
		}
		if seen[d] == nil {
			seen[d] = map[string]bool{}
		}
		if seen[d][d.Real(f.repo)] {
			continue
		}
		seen[d][d.Real(f.repo)] = true
		for _, wt := range worktreelock.Sweep(d, f.repo) { // a repo that is no checkout has none to let go
			seen[d][d.Real(wt)] = true // its other worktrees are this repository again
		}
	}
	return nil
}
