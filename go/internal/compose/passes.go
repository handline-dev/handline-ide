package compose

import (
	"github.com/handline/handline/go/internal/chatterm"
	"sort"

	"github.com/handline/handline/go/accounts/subscriptions"
	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/heal"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/cronspec"
	"github.com/handline/handline/go/scheduler/keepawake"
	"github.com/handline/handline/go/scheduler/schedules"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/costask"
	"github.com/handline/handline/go/taskboard/supervisor"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// passes are the guarded passes the tick makes after its per-agent turns, in this order: the timebox, the notices, the stuck waits,
// the settings a launch read, and last the healing of stuck agents. A structured session records no launch parts yet, so applying changed
// settings finds nothing recorded and restarts nobody until it does.
func (p *Parts) passes(cfg Config, tk *tick.Tick) []tick.NamedSweep {
	lc := p.LC
	timebox := &tick.Timebox{Ports: timeboxPorts{p: p, env: lc.Env, set: lc.Manager.Settings, home: cfg.Home}}
	wait := &tick.WaitFor{Decide: waitDecider{lc: lc}, Log: func(s string) { cfg.Log("%s", s) }}
	apply := &tick.ApplySettings{Ports: settingsPorts{launcher: lc.Launch, env: lc.Env}}
	modes := &tick.SessionMode{Ports: modePorts{lc: lc}}
	subs := &subscriptions.Env{DB: lc.Env.DB, Home: cfg.Home, Asker: founderAsker{lc.Env}, Tasks: founderCloser{lc.Env, cfg.Home},
		Plans: vendorPlans{home: cfg.Home, cli: cfg.CLI}, Now: cfg.Now, Log: cfg.Log}
	p.plans = append(p.plans, subs)
	sched := &schedules.Runner{Q: p.db, Agents: func() []string { return paths.ListAgents(cfg.Home) }, Schedules: func(agent string) []cronspec.Schedule { return cronspec.Of(cfg.Home, agent) },
		Say: lc.Env.SystemSayThen, Log: func(s string) { cfg.Log("%s", s) }}
	healer := &heal.Healer{Ports: healPorts{lc: lc, home: cfg.Home, needs: p.needsYou()}, Log: func(s string) { cfg.Log("%s", s) }}
	p.healer = healer
	held := &proposalwrites.Env{DB: lc.Env.DB, Home: cfg.Home, Say: lc.Env, Log: cfg.Log,
		Ask: func(title, body string, tags ...string) (int64, error) {
			return taskwrites.AskFounder(lc.Env.DB, lc.Env, title, body, tags...)
		},
		ProposalView: (&reads.Env{DB: lc.Env.DB, Home: cfg.Home}).ProposalView, Gone: cfg.Gone}
	if lc.Env.Observer != nil {
		held.Live = lc.Env.Observer.LiveSessions
	}
	rpcHeld := heldPorts(tk, p.db, healPorts{lc: lc, home: cfg.Home})
	p.held.Store(&rpcHeld)
	hired := &temps.Env{DB: lc.Env.DB, Home: cfg.Home, Desks: lc.Desks, Room: func(a string) string {
		if why := lc.Gate.Held(""); why != "" {
			return why
		}
		return lc.Launch.RoomBeside(lc.Env.DB, a)
	}, Log: cfg.Log, Now: cfg.Now,
		Mode:    func() string { return temps.ModeOf(usage.LoadConfig(cfg.Home)) },
		Session: func(a string) (bool, bool) { return tk.Delivery.SessionPresent(a), tk.Host.SessionIdle(a) },
		Close: func(a string) (bool, string) {
			acct, _ := team.CurrentAccount(lc.Env.DB, a)
			return tk.Lifecycle.CloseAgent(lc.Env.DB, a, tk.Usage.ReadForAgent(a, acct))
		}}
	hired.HandOff = func(tid int64, agent, note string) error {
		return taskwrites.HandOffAsDaemon(lc.Env.DB, cfg.Home, lc.Env, tid, agent, note)
	}
	lc.Env.Temps = hired
	var originsAt int64
	desks := &deskSweep{lc: lc, home: cfg.Home, log: cfg.Log}
	costs := &usage.Env{Home: cfg.Home}
	asker := &costask.Asker{Ports: costask.Ports{Times: lc.Manager.Settings.CostAskTimes, Usual: costs.Usual, Spend: costs.TaskSpend,
		Ask: func(q db.Q, agent, text string) error {
			_, err := lc.Env.AskNotice(q, agent, text, "cost ask")
			return err
		}, Log: cfg.Log}}
	return []tick.NamedSweep{
		{Name: "keep-awake", Run: func(q db.Q, now int64) error {
			p.awake.Sync(keepawake.ModeOf(usage.LoadConfig(cfg.Home)), lc.Gate.Active() > 0)
			return nil
		}},
		{Name: "timebox", Run: func(q db.Q, now int64) error { return timebox.Sweep(tk, now) }},
		{Name: "notice-digest", Run: func(q db.Q, now int64) error { return lc.Env.SweepNotices(now) }},
		{Name: "temps", Run: func(db.Q, int64) error { return hired.Sweep() }},
		{Name: "task-queue", Run: func(q db.Q, now int64) error { return lc.Env.SweepTaskQueue(now) }},
		{Name: "task-holds", Run: func(q db.Q, now int64) error { return lc.Env.SweepHolds(now) }},
		{Name: "cost-ask", Run: asker.Sweep},
		{Name: "said-and-stopped", Run: func(db.Q, int64) error { return lc.Env.SweepSaidAndStopped() }},
		{Name: "subscriptions", Run: func(q db.Q, now int64) error { return subs.Sweep() }},
		{Name: "wait-for", Run: func(q db.Q, now int64) error { return wait.Sweep(q, now) }},
		{Name: "schedules", Run: func(q db.Q, now int64) error { return sched.Sweep(now) }},
		{Name: "apply-settings", Run: func(q db.Q, now int64) error { return apply.Sweep(tk, now) }},
		{Name: "session-mode", Run: func(q db.Q, now int64) error { return modes.Sweep(tk, now) }},
		{Name: "heal", Run: healer.Sweep},
		{Name: "repos", Run: func(q db.Q, _ int64) error { return RecheckRepos(q, cfg.Home, lc.Env, cfg.Log) }},
		{Name: "proposal-held", Run: func(q db.Q, now int64) error {
			return held.SweepHeld(heldPorts(tk, q, healPorts{lc: lc, home: cfg.Home}))
		}},
		{Name: "desks", Run: func(_ db.Q, now int64) error { return desks.Run(now) }},
		{Name: "workspace-moves", Run: func(db.Q, int64) error {
			if m := p.wsMover(cfg); m != nil {
				return m.Sweep()
			}
			return nil
		}},
		{Name: "origins", Run: func(q db.Q, now int64) error {
			if cfg.Nodes == nil || now < originsAt+originsEvery {
				return nil
			}
			originsAt = now
			return keepOwnOrigins(q, cfg.Nodes.Self)
		}},
		{Name: "reclaim", Run: func(db.Q, int64) error {
			if cfg.Nodes == nil {
				return nil
			}
			_, err := cfg.Nodes.Sweep(lc.Manager.Settings.ConfigSeconds(nodes.ReclaimKey, nodes.ReclaimS))
			return err
		}},
	}
}

// heldPorts are the tick's session calls for a roster change held until a turn ends: a session is closed only at its prompt.
func heldPorts(tk *tick.Tick, q db.Q, h healPorts) proposalwrites.HeldPorts {
	return proposalwrites.HeldPorts{
		Interrupt: h.Interrupt,
		Alive:     tk.Host.SessionAlive,
		Idle:      func(a string) bool { return tk.Delivery.SessionPresent(a) && tk.Host.SessionIdle(a) },
		Close: func(a string) (bool, string) {
			acct, _ := team.CurrentAccount(q, a)
			return tk.Lifecycle.CloseAgent(q, a, tk.Usage.ReadForAgent(a, acct))
		},
		Start: func(a string) (bool, string) { return tk.Lifecycle.WakeAgent(q, a) },
	}
}

// waitDecider raises a stuck wait to the founder as a decision.
type waitDecider struct{ lc *Lifecycle }

func (w waitDecider) RaiseDecision(q db.Q, who, text, source string) error {
	_, err := w.lc.Env.RaiseDecision(q, who, text, source, "", "", 0, 0)
	return err
}

// settingsPorts is tick.SettingsPorts: what the next launch would read, named, in the order a person reads them.
// modePorts are the session-mode sweep's calls: a running session's mode from its terminal, the one it should run in from the launcher.
type modePorts struct{ lc *Lifecycle }

func (m modePorts) RunsChat(agent string) (bool, bool) {
	handle, err := db.Terminal(m.lc.Env.DB, agent)
	if err != nil || handle == "" || m.lc.term == nil {
		return false, false
	}
	// A holder alive here is a Chat session even when its pane cannot be told.
	return m.lc.term.Headless(handle) || chatterm.Running(m.lc.Env.Home, agent), true
}
func (m modePorts) WantsChat(agent string) (bool, error) { return m.lc.Launch.WantsChat(agent) }
func (m modePorts) CurrentAccount(q db.Q, agent string) string {
	acct, _ := team.CurrentAccount(q, agent)
	return acct
}

type settingsPorts struct {
	launcher interface {
		PartsSince(agent string) (map[string]string, error)
		RulesNote(agent string, row *db.AgentState) (string, string, error)
		KeepRulesTold(q db.Q, agent, was, record string) error
	}
	env *supervisor.Env
}

func (s settingsPorts) RulesNote(agent string, row *db.AgentState) (string, string, error) {
	return s.launcher.RulesNote(agent, row)
}

// TellRules writes the say and the record in one transaction, then tells the say; one held is told by the tick (TellUndelivered).
func (s settingsPorts) TellRules(agent, note, was, record string) error {
	tx, err := s.env.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var rid int64
	if note != "" {
		if rid, err = s.env.BoardSay(tx, agent, note, "team rules"); err != nil {
			return err
		}
	}
	if record != "" {
		if err := s.launcher.KeepRulesTold(tx, agent, was, record); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.env.After(rid, agent)
	return nil
}

func (s settingsPorts) FingerprintParts(agent string) ([]tick.Part, error) {
	m, err := s.launcher.PartsSince(agent)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]tick.Part, len(names))
	for i, k := range names {
		out[i] = tick.Part{Name: k, Value: m[k]}
	}
	return out, nil
}

func (settingsPorts) CurrentAccount(q db.Q, agent string) string {
	a, _ := team.CurrentAccount(q, agent)
	return a
}

// timeboxPorts is tick.TimeboxPorts over the board, the supervisor's background bookkeeping and the idle-close settings.
type timeboxPorts struct {
	p   *Parts
	env *supervisor.Env
	set interface {
		CloseTimeoutS(agent string) int64
		Never() int64
		BgNoticeS(agent string) int64
		BgGraceS(agent string) int64
		BgCheckS(agent string) int64
		BlockerAlarm() (on bool, holderS, openerS int64)
	}
	home string
}

func (t timeboxPorts) TaskDoing(q db.Q, task *db.Task) bool {
	state, err := db.TaskState(q, task)
	return err == nil && state == "doing"
}

func (t timeboxPorts) SendNotice(q db.Q, agent, text string) bool {
	sent, err := t.env.TypeNotice(q, agent, text)
	return err == nil && sent
}
func (t timeboxPorts) TellAbout(q db.Q, to, agent string, tid int64, text, reason string, now int64) error {
	return t.env.TellAbout(q, to, agent, tid, text, reason, now)
}
func (t timeboxPorts) NoticeTarget(q db.Q, to, agent string) string { return t.env.NoticeTarget(q, to, agent) }
func (t timeboxPorts) SendBatch(q db.Q, agent, text string) error {
	_, err := t.env.AskNotice(q, agent, text, "timebox")
	return err
}
func (t timeboxPorts) SayNow(q db.Q, agent, text string) (int64, error) {
	return t.env.SayNowWithNotices(q, agent, text, "held doing task after close"), nil
}
func (t timeboxPorts) HandOffHeld(_ db.Q, tid int64, to, note string) error {
	return taskwrites.HandOffAsDaemon(t.env.DB, t.home, t.env, tid, to, note)
}
func (t timeboxPorts) BgStale(q db.Q, agent string, now int64) bool {
	ok, _ := t.env.BgStale(q, agent, now)
	return ok
}
func (t timeboxPorts) BgOwesNothing(q db.Q, agent string) bool {
	ok, _ := t.env.BgOwesNothing(q, agent)
	return ok
}
func (t timeboxPorts) BgSilentS(q db.Q, agent string, now int64) (int64, bool) {
	s, ok, _ := t.env.BgSilentS(q, agent, now)
	return s, ok
}
func (t timeboxPorts) BgSince(q db.Q, agent string) (int64, bool) {
	s, ok, _ := t.env.BgSince(q, agent)
	return s, ok
}
func (t timeboxPorts) BgPromptedAt(q db.Q, agent string) int64 {
	at, _ := t.env.BgPromptedAt(q, agent)
	return at
}
func (t timeboxPorts) StaleBgVetoS() int64 { return supervisor.StaleBgVetoS }
func (t timeboxPorts) ForgottenResolve(q db.Q, agent string, row *db.AgentState, now int64) *tick.Forgotten {
	f, err := t.env.ForgottenResolve(q, agent, row, now)
	if err != nil || f == nil {
		return nil
	}
	out := &tick.Forgotten{HeadID: f.Head.ID, IdleS: f.IdleS, Behind: f.Behind}
	if tasks, err := db.TasksForRequest(q, f.Head.ID); err == nil && len(tasks) > 0 {
		out.Task = tasks[0]
	}
	out.Blocked, _ = t.env.HeadTaskBlocked(q, agent, f.Head)
	out.Exhausted, _ = t.env.NudgeExhausted(q, agent, f.Head.ID)
	return out
}
func (t timeboxPorts) NudgeScheduleLen() int { return len(supervisor.NudgeScheduleS) }
func (t timeboxPorts) NeverCloses(agent string) bool {
	return t.set.CloseTimeoutS(agent) == t.set.Never()
}
func (t timeboxPorts) BgNoticeS(agent string) int64       { return t.set.BgNoticeS(agent) }
func (t timeboxPorts) BgGraceS(agent string) int64        { return t.set.BgGraceS(agent) }
func (t timeboxPorts) BgCheckS(agent string) int64        { return t.set.BgCheckS(agent) }
func (t timeboxPorts) BlockerAlarm() (bool, int64, int64) { return t.set.BlockerAlarm() }

// BgJobs is what the agent's last Stop said still runs, the last count of them when count is set, each started when this session first
// recorded its id: its background_started event (a shell), else the first Stop that listed it. 0 when neither did.
func (t timeboxPorts) BgJobs(q db.Q, agent string, count int, _ int64) []tick.BgJob {
	if t.p.turns == nil {
		return nil
	}
	running := t.p.turns.Running(agent)
	if count > 0 && len(running) > count {
		running = running[len(running)-count:]
	}
	from, _, _ := db.LastEventOfTS(q, agent, []string{"background_work_ended", "SessionStart"})
	var jobs []tick.BgJob
	for _, r := range running {
		j := tick.BgJob{Name: r.Name, Words: jobWords(r), ID: r.ID, Type: r.Type}
		if r.ID != "" {
			j.Started = db.BgJobStarted(q, agent, from, r.ID)
		}
		jobs = append(jobs, j)
	}
	return jobs
}

// JobsCPU reads each shell job's CPU time from the processes under the agent's terminal (sessionrpc.JobsCPU).
func (t timeboxPorts) JobsCPU(q db.Q, agent string, jobs []tick.BgJob) []tick.BgJob {
	handle, err := db.Terminal(q, agent)
	if err != nil || handle == "" {
		return jobs
	}
	listed := make([]sessionrpc.RunningJob, 0, len(jobs))
	for _, j := range jobs {
		listed = append(listed, sessionrpc.RunningJob{ID: j.ID, Type: j.Type, Name: j.Name})
	}
	cpu := sessionrpc.JobsCPU(q, agent, t.p.panePid(handle), listed)
	out := append([]tick.BgJob(nil), jobs...)
	for i, j := range out {
		out[i].CPU, out[i].CPUKnown = cpu[j.ID]
	}
	return out
}
