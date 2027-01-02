package compose

import (
	"github.com/handline/handline/go/internal/chatterm"
	"sort"

	"github.com/handline/handline/go/accounts/subscriptions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrows"
	"github.com/handline/handline/go/internal/heal"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/scheduler/cronspec"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/schedules"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/supervisor"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// passes are the guarded passes the tick makes after its per-agent turns, in this order: the timebox, the notices, the stuck waits,
// the settings a launch read, and last the healing of stuck agents. A structured session records no launch parts yet, so applying changed
// settings finds nothing recorded and restarts nobody until it does.
func (p *Parts) passes(cfg Config, tk *tick.Tick) []tick.NamedSweep {
	lc := p.LC
	timebox := &tick.Timebox{Ports: timeboxPorts{p: p, env: lc.Env}}
	wait := &tick.WaitFor{Decide: waitDecider{lc: lc}, Log: func(s string) { cfg.Log("%s", s) }}
	apply := &tick.ApplySettings{Ports: settingsPorts{launcher: lc.Launch, env: lc.Env, home: cfg.Home}}
	modes := &tick.SessionMode{Ports: modePorts{lc: lc}}
	updated := &tick.CLIRestarts{Ports: modePorts{lc: lc}}
	subs := &subscriptions.Env{DB: lc.Env.DB, Home: cfg.Home, Asker: founderAsker{lc.Env}, Tasks: founderCloser{lc.Env, cfg.Home},
		Plans: vendorPlans{home: cfg.Home, cli: cfg.CLI}, Now: cfg.Now, Log: cfg.Log}
	p.plans = append(p.plans, subs)
	sched := &schedules.Runner{Q: p.db, Agents: func() []string { return paths.ListAgents(cfg.Home) }, Schedules: func(agent string) []cronspec.Schedule { return cronspec.Of(cfg.Home, agent) },
		AtWork: lc.Env.AtWork, Say: lc.Env.SystemSayThen, Log: func(s string) { cfg.Log("%s", s) }}
	healer := &heal.Healer{Ports: healPorts{lc: lc, home: cfg.Home, needs: p.needsYou()}, Log: func(s string) { cfg.Log("%s", s) }}
	p.healer = healer
	held := &proposalwrites.Env{DB: lc.Env.DB, Home: cfg.Home, Say: lc.Env, Log: cfg.Log,
		ProposalView: (&reads.Env{DB: lc.Env.DB, Home: cfg.Home}).ProposalView, Gone: cfg.Gone}
	if cfg.Nodes != nil {
		held.Disk = cfg.Nodes.DiskOf
	}
	if lc.Env.Observer != nil {
		held.Live = lc.Env.Observer.LiveSessions
	}
	rpcHeld := heldPorts(tk, p.db, healPorts{lc: lc, home: cfg.Home})
	p.held.Store(&rpcHeld)
	stopHere := func(a string) (bool, string) {
		ok, why, err := lc.Manager.CloseAgent(a, lc.Manager.Status.ReadForAgent(a, lc.Manager.Agents.CurrentAccount(lc.Env.DB, a)),
			lifecycle.CloseOpts{Force: true})
		if err != nil {
			return false, err.Error()
		}
		return ok, why
	}
	hired := &temps.Env{DB: lc.Env.DB, Home: cfg.Home, Room: func(a string, task int64) (string, bool, hold.Reason) {
		return helperRoom(cfg, lc, a, task)
	}, NewRoom: func(a, device string) (string, bool, hold.Reason) {
		return helperRoomNew(cfg, lc, a, device)
	}, Log: cfg.Log, Now: cfg.Now,
		Session: func(a string) (bool, bool) { return tk.Delivery.SessionPresent(a), tk.Host.SessionIdle(a) },
		AtWork:  lc.Env.AtWork,
		Close: func(a string) (bool, string) {
			acct, _ := team.CurrentAccount(lc.Env.DB, a)
			return tk.Lifecycle.CloseAgent(lc.Env.DB, a, tk.Usage.ReadForAgent(a, acct))
		},
		Stop: stopHere}
	lc.Env.StopSession = stopHere
	hired.HandOff = func(tid int64, agent, note string) error {
		return taskwrites.HandOffAsDaemon(lc.Env.DB, cfg.Home, lc.Env, tid, agent, note)
	}
	hired.HireHandOff = func(tid int64, agent, note string) error {
		return taskwrites.HandOffToHelper(lc.Env.DB, cfg.Home, lc.Env, tid, agent, note)
	}
	lc.Env.Temps = hired
	desks := &deskSweep{lc: lc, home: cfg.Home, log: cfg.Log}
	return []tick.NamedSweep{
		{Name: "person-stores", Run: func(db.Q, int64) error { return store.AttachOwners(p.db, cfg.Home) }},
		{Name: "keep-awake", Run: func(q db.Q, now int64) error {
			p.awake.Sync(config.KeepAwake.Of(cfg.Home), lc.Active() > 0)
			return nil
		}},
		{Name: "timebox", Run: func(_ db.Q, now int64) error {
			if err := timebox.Sweep(tk, now); err != nil {
				return err
			}
			for _, agent := range tk.Host.Agents() {
				_, err := taskwrites.EscalateStopped(lc.Env.DB, cfg.Home, lc.Env, agent, now, func(q db.Q, agent string, now int64) (*db.Task, int64, int64, error) {
					stopped, err := lc.Env.StoppedOnTask(q, agent, now)
					if err != nil || stopped == nil {
						return nil, 0, 0, err
					}
					head := int64(0)
					if stopped.Delivery != nil {
						head = stopped.Delivery.ID
					}
					return stopped.Task, head, stopped.Since, nil
				})
				if err != nil {
					return err
				}
			}
			return nil
		}},
		{Name: "notice-digest", Run: func(q db.Q, now int64) error { return lc.Env.SweepNotices(now) }},
		{Name: "temps", Run: func(db.Q, int64) error { return hired.Sweep() }},
		{Name: "task-queue", Run: func(q db.Q, now int64) error { return lc.Env.SweepTaskQueue(now) }},
		{Name: "task-holds", Run: func(q db.Q, now int64) error { return lc.Env.SweepHolds(now) }},
		{Name: "said-and-stopped", Run: func(db.Q, int64) error { return lc.Env.SweepSaidAndStopped() }},
		{Name: "subscriptions", Run: func(q db.Q, now int64) error { return subs.Sweep() }},
		{Name: "wait-for", Run: func(q db.Q, now int64) error { return wait.Sweep(q, now) }},
		{Name: "schedules", Run: func(q db.Q, now int64) error { return sched.Sweep(now) }},
		{Name: "apply-settings", Run: func(q db.Q, now int64) error { return apply.Sweep(tk, now) }},
		{Name: "session-mode", Run: func(q db.Q, now int64) error { return modes.Sweep(tk, now) }},
		{Name: "cli-restarts", Run: func(q db.Q, now int64) error { return updated.Sweep(tk, now) }},
		{Name: "heal", Run: healer.Sweep},
		{Name: "repos", Run: func(q db.Q, _ int64) error { return RecheckRepos(q, cfg.Home, lc.Env, cfg.Log) }},
		{Name: "proposal-held", Run: func(q db.Q, now int64) error {
			return held.SweepHeld(heldPorts(tk, q, healPorts{lc: lc, home: cfg.Home}))
		}},
		{Name: "desks", Run: func(db.Q, int64) error { return desks.Run() }},
		{Name: "workspace-moves", Run: func(db.Q, int64) error {
			if m := p.wsMover(cfg); m != nil {
				return m.Sweep()
			}
			return nil
		}},
		{Name: "workspace-copies", Run: func(db.Q, int64) error {
			if c := p.workspaceCopies(cfg); c != nil {
				return c.Sweep()
			}
			return nil
		}},
		{Name: "work-copies", Run: p.workCopies(cfg)},
		{Name: "origins", Run: p.origins(cfg)},
	}
}

func helperRoom(cfg Config, lc *Lifecycle, agent string, task int64) (string, bool, hold.Reason) {
	if task == 0 || cfg.Nodes == nil {
		return localHelperRoom(lc, agent)
	}
	placer, ok := cfg.Nodes.Placer.(interface {
		RoomForTask(string, int64) (string, string, hold.Reason, error)
	})
	if !ok {
		return localHelperRoom(lc, agent)
	}
	if why := lc.Env.Paused(); len(why) > 0 {
		return why.Text(), false, hold.Reason{}
	}
	node, why, busy, err := placer.RoomForTask(agent, task)
	if err != nil {
		return err.Error(), false, hold.Reason{}
	}
	if why != "" {
		return why, placement.CountsAsFull(busy), busy
	}
	why, full := lc.Launch.HelperRoomOn(lc.Env.DB, agent, localNode(cfg.Nodes.Self, node))
	return why, full, hold.Reason{}
}

// localHelperRoom is helperRoom where no device is picked for the task: the load gate, then the accounts here.
func localHelperRoom(lc *Lifecycle, agent string) (string, bool, hold.Reason) {
	if held := lc.Gate.Held(""); len(held) > 0 {
		var busy hold.Reason
		if held.First().IsBusy() {
			busy = held.First()
		}
		return held.Text(), held.First().Kind == hold.CPULimit, busy
	}
	why, full := lc.Launch.HelperRoomOn(lc.Env.DB, agent, "")
	return why, full, hold.Reason{}
}

func helperRoomNew(cfg Config, lc *Lifecycle, agent, device string) (string, bool, hold.Reason) {
	if cfg.Nodes == nil {
		return helperRoom(cfg, lc, agent, 0)
	}
	placer, ok := cfg.Nodes.Placer.(interface {
		RoomForNewTask(string, string) (string, string, hold.Reason, error)
	})
	if !ok {
		return helperRoom(cfg, lc, agent, 0)
	}
	if why := lc.Env.Paused(); len(why) > 0 {
		return why.Text(), false, hold.Reason{}
	}
	node, why, busy, err := placer.RoomForNewTask(agent, device)
	if err != nil {
		return err.Error(), false, hold.Reason{}
	}
	if why != "" {
		return why, placement.CountsAsFull(busy), busy
	}
	why, full := lc.Launch.HelperRoomOn(lc.Env.DB, agent, localNode(cfg.Nodes.Self, node))
	return why, full, hold.Reason{}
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
		Start: func(a string) (bool, string) {
			ok, why := tk.Lifecycle.WakeAgent(q, a)
			if !ok && why == tick.WakePending {
				return false, "" // still going on: held, looked at again next tick, not a failed start
			}
			return ok, why
		},
	}
}

// waitDecider raises a stuck wait to the founder as a decision.
type waitDecider struct{ lc *Lifecycle }

func (w waitDecider) RaiseDecision(q db.Q, who, text, source string) error {
	_, err := w.lc.Env.RaiseDecision(q, who, text, source, "", 0, 0)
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
	env  *supervisor.Env
	home string
}

func (s settingsPorts) SwitchTarget(q db.Q, agent string, names []string) (map[string]string, error) {
	return team.SwitchTarget(q, s.home, agent, names)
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

// timeboxPorts is tick.TimeboxPorts over the board, and the supervisor's background bookkeeping.
type timeboxPorts struct {
	p   *Parts
	env *supervisor.Env
}

func (t timeboxPorts) TaskDoing(q db.Q, task *db.Task) bool {
	state, err := db.TaskState(q, task)
	return err == nil && state == "doing"
}

func (t timeboxPorts) OwnerWaits(q db.Q, agent string) bool {
	row, err := db.GetAgentState(q, agent)
	if err == nil && row != nil && row.StopNeeded() {
		return true
	}
	if t.p.needsYou()(agent) != nil {
		return true
	}
	_, stopped := t.env.SaidThenStopped(q, agent)
	return stopped
}

func (t timeboxPorts) StoppedOnTask(q db.Q, agent string, tid, now int64) (bool, error) {
	stopped, err := t.env.StoppedOnTask(q, agent, now)
	return stopped != nil && stopped.Task.ID == tid, err
}

func (t timeboxPorts) Try(q db.Q, c db.Chase, why string, now int64) (db.Permit, bool, error) {
	return t.env.Try(q, c, why, now)
}
func (t timeboxPorts) Listens(q db.Q, agent string) bool { return t.env.Listens(q, agent) }
func (t timeboxPorts) SendNotice(q db.Q, agent, text string, _ db.Permit) bool {
	sent, err := t.env.TypeNotice(q, agent, text)
	return err == nil && sent
}
func (t timeboxPorts) TellAbout(q db.Q, to, agent string, tid int64, text string, permit db.Permit, now int64) error {
	return t.env.TellAbout(q, to, agent, tid, text, permit, now)
}
func (t timeboxPorts) NoticeTarget(q db.Q, to, agent string) string {
	return t.env.NoticeTarget(q, to, agent)
}
func (t timeboxPorts) SendBatch(q db.Q, agent, text string, _ db.Permit) error {
	_, err := t.env.AskNotice(q, agent, text, "timebox")
	return err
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
	from, _ := workrows.BgJobsSince(q, agent)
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
