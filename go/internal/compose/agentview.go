package compose

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrows"
	"github.com/handline/handline/go/internal/agentview"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/session"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// rowSessions is what the view knows of the sessions whose rows this daemon writes: with terminals, the terminal agents, whose session is
// the one their session file shows (a status busy is a turn running). Where the hooks have said (turns), they answer busy first: the
// session file still says busy when the Stop hook arrives, so a view written then would stay running.
type rowSessions struct {
	p         *Parts
	terminals bool
}

func (r rowSessions) Structured(string) bool { return r.terminals }

func (r rowSessions) Alive(agent string) bool {
	if !r.terminals {
		return false
	}
	_, _, found := r.p.terminalSession(agent, r.p.localTerminals())
	return found != sessionNone // a session file that cannot be read under a live pid is a session that runs
}

func (r rowSessions) Busy(agent string) bool {
	return r.terminals && r.p.agentState(agent).Busy()
}

// agentView builds the writer of agent_view rows: those of the terminal agents when terminals is on, and it drops the row of an agent
// that is gone.
func (p *Parts) agentView(cfg Config, terminals bool, tu tickUsage) *agentview.Env {
	lc, q, home := p.LC, p.db, cfg.Home
	// facts is the three of the view that weigh the accounts, asked of launch and mover.
	facts := func(launch func() *lifecycle.Launcher, mover func() *lifecycle.Mover) agentview.Facts {
		return agentview.Facts{
			Holds: func(agent string, row *db.AgentState) hold.List {
				list, err := lc.holdsOn(launch(), q, agent, row)
				if err != nil {
					cfg.Log("  agent view: %s: %v", agent, err)
				}
				return list
			},
			LoginStatus: func(agent string, row *db.AgentState) (string, any) {
				why, login := p.loginStatus(cfg, launch(), agent, row)
				if login == nil {
					return why, nil
				}
				return why, login
			},
			SwitchOffer: func(agent string) *agentview.NeedsYou {
				if m := mover(); m != nil {
					return offerOf(m, agent)
				}
				return nil
			},
			ClosedWait: func(agent string, row *db.AgentState) (*db.AccountSwitch, int64) {
				m := mover()
				if m == nil {
					return nil, 0
				}
				wait, until, err := m.ClosedWait(agent, row)
				if err != nil {
					cfg.Log("  agent view: %s: %v", agent, err)
				}
				return wait, until
			},
		}
	}
	live := facts(func() *lifecycle.Launcher { return p.LC.Launch }, func() *lifecycle.Mover { return p.LC.Mover })
	return &agentview.Env{
		Holds: live.Holds, LoginStatus: live.LoginStatus,
		Reading: func() agentview.Facts {
			launch := lc.Launch.Reading()
			var mover *lifecycle.Mover
			if p.LC.Mover != nil {
				mover = p.LC.Mover.Reading(launch)
			}
			return facts(func() *lifecycle.Launcher { return launch }, func() *lifecycle.Mover { return mover })
		},
		PaneRuns: p.paneRuns,
		HeldOn:   func(agent string) any { return p.heldOn(cfg.Nodes, agent) },
		Away:     awayOf(cfg.Nodes),
		Q:        q, Home: home,
		Sessions:    rowSessions{p, terminals},
		Background:  lc.Env,
		Wakes:       lc.Manager,
		Prompts:     &prompts.Env{DB: p.db, Home: home, Now: nowOf(cfg.Now)},
		NeedsYou:    p.needsYou(),
		SwitchOffer: live.SwitchOffer,
		ClosedWait:  live.ClosedWait,
		Agents:      func() []string { return p.tickAgents(terminals) },
		Registered:  func() []string { return paths.ListAgents(home) },
		Config: func(agent string) (string, string, bool) {
			c, err := lc.roster.Read(agent)
			if err != nil {
				return "", "", false
			}
			_, model, effort := team.Parts(c)
			return model, effort, true
		},
		Account: func(agent string) (string, error) { return team.CurrentAccount(q, agent) },
		CacheLeft: func(agent string, now float64) (float64, bool, error) {
			until, ok, err := lc.Manager.CacheUntil(agent)
			return float64(until) - now, ok, err
		},
		CtxPct: func(agent, acct string) *int {
			st := tu.ReadForAgent(agent, acct)
			limit := tu.ContextLimit(agent, st.ModelID, st.ContextWindow)
			if st.TrustedCtxUsed == nil || limit <= 0 {
				return nil
			}
			pct := *st.TrustedCtxUsed * 100 / limit
			return &pct
		},
		Now: func() int64 { return nowOf(cfg.Now)().Unix() },
		Log: func(s string) { cfg.Log("%s", s) },
		Doing: func(agent string) (string, int64, bool) {
			if cfg.Turns == nil || !terminals {
				return "", 0, false
			}
			d := cfg.Turns.Doing(agent)
			if d == nil {
				return "", 0, false
			}
			return d.Text, d.At, true
		},
		Servers: serversOf(cfg),
		Screens: cfg.Screens,
		LimitDialogOwned: func(agent string) bool {
			return p.limitDialogOwned(agent, tu, nowOf(cfg.Now)().Unix())
		},
		Jobs:       func(agent string, now int64) []agentview.Job { return p.backgroundJobs(home, agent, now) },
		ServerJobs: p.serverJobs,
		Subagents: func(agent string, now int64) string {
			if n := lc.Env.SubagentsRunning(agent, now); n > 0 {
				return supervisor.Subagents(n)
			}
			return ""
		},
	}
}

// Holds is every condition that holds agent's next start or delivery now, first the one a person clears first: the pause or no device
// On, its machine (off, offline, unfit, no login, moving, at its CPU limit), the account or slot its wake would land on, then the tasks
// its current task waits on. It reads state at each ask and keeps no wait of its own, so when it is empty the normal start runs as if
// nothing had held it; every start, delivery and view asks this one (a source added to the gate or to the wake wall is in it). A person's
// message passes the pause and the CPU limit (Manager.Holds). row is the agent's state, nil when it has none.
func (lc *Lifecycle) Holds(q db.Q, agent string, row *db.AgentState) (hold.List, error) {
	return lc.holdsOn(lc.Launch, q, agent, row)
}

// holdsOn is Holds with the accounts asked of launch.
func (lc *Lifecycle) holdsOn(launch *lifecycle.Launcher, q db.Q, agent string, row *db.AgentState) (hold.List, error) {
	list, err := lc.Manager.Holds(agent, lc.Gate.Held(agent))
	if err != nil {
		return nil, err
	}
	if row != nil {
		if w := lc.walledWake(launch, q, agent, row); w != nil {
			list = append(list, w.Reason())
		}
	}
	blocked, err := agentview.BlockedBy(q, agent)
	return append(list, blocked...), err
}

// walledWake is what holds back a wake of agent that is due, nil when nothing does or nothing would wake it: the one test the view and the
// healer share.
func (lc *Lifecycle) walledWake(launch *lifecycle.Launcher, q db.Q, agent string, row *db.AgentState) *lifecycle.WakeWait {
	if yes, err := lc.Manager.WouldWake(row); err != nil || !yes {
		return nil
	}
	return launch.WakeWait(q, agent, row)
}

// backgroundJobs is what runs behind agent's prompt, oldest first: its background shells while its footer reports work (the last as many
// as the footer counts), and its subagents still running.
func (p *Parts) backgroundJobs(home, agent string, now int64) []agentview.Job {
	var jobs []agentview.Job
	if has, err := p.LC.Env.HasBackgroundWork(p.db, agent); err == nil {
		shells, _ := (&session.Env{DB: p.db, Home: home}).BackgroundShells(agent, has)
		for _, j := range shells {
			jobs = append(jobs, agentview.Job{Kind: "shell", ID: j.Job, Label: j.Label(), Since: j.Started})
		}
	}
	var running []turns.Job // what its last Stop listed: the ids of its subagents and monitors
	if p.turns != nil {
		running = p.turns.Running(agent)
	}
	from, _ := workrows.BgJobsSince(p.db, agent)
	subs, _ := db.RunningSubagents(p.db, agent, time.Unix(now, 0))
	for _, s := range subs {
		fg := !s.Background
		job := agentview.Job{Kind: "subagent", Label: s.Label(), Since: s.At, Foreground: &fg}
		if i := slices.IndexFunc(running, func(r turns.Job) bool { return r.Type == "subagent" && r.Name == "subagent: "+job.Label }); i >= 0 {
			job.ID = running[i].ID // the call names no id: a listed subagent of the same description is the one
			running = slices.Delete(running, i, i+1)
		}
		jobs = append(jobs, job)
	}
	for _, r := range running {
		if r.Type == "monitor" && r.ID != "" {
			jobs = append(jobs, agentview.Job{Kind: "monitor", ID: r.ID, Label: session.CutLine(strings.TrimPrefix(r.Name, "monitor: "), session.CommandWidth),
				Since: db.BgJobStarted(p.db, agent, from, r.ID)})
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].Since < jobs[j].Since })
	return jobs
}

// limitDialogOpen is whether the usage-limit dialog is on agent's screen.
func (p *Parts) limitDialogOpen(agent string) bool {
	if p.LC == nil || p.LC.term == nil {
		return false
	}
	handle, err := db.Terminal(p.db, agent)
	return err == nil && handle != "" && p.LC.term.UsageLimitOpen(handle)
}

// closeTriesBackS is how long after a close failed the limit dialog goes back to a person: the daemon cannot get past it just now.
const closeTriesBackS = 2 * states.AssumedAccountRecheckS // past the retry a failed close parks for, so it does not flicker

// limitHandled is whether the daemon is dealing with the limit dialog: the tick hands the agent off when its last turn ended on the limit
// or its reading fires a wall, and PerformHandoff does not wait for a turn behind that dialog. Anything else leaves it a person's.
func limitHandled(atLimit bool, t tick.Trigger, closeFailedAgoS int64, closeFailed bool) bool {
	if closeFailed && closeFailedAgoS < closeTriesBackS {
		return false
	}
	return atLimit || (t.Fired && (t.Kind == "usage" || t.Kind == "usage_7d"))
}

// limitDialogOwned is agentview.Env.LimitDialogOwned.
func (p *Parts) limitDialogOwned(agent string, tu tickUsage, now int64) bool {
	if !p.limitDialogOpen(agent) {
		return false
	}
	_, atLimit := tu.limitAt(p.db, agent)
	acct, _ := team.CurrentAccount(p.db, agent)
	st := tu.ReadForAgent(agent, acct)
	t := tick.Evaluate(st.ShortTrusted, st.TrustedCtxUsed, st.LongTrusted, tu.ContextLimit(agent, st.ModelID, st.ContextWindow))
	failedAt, failed, err := db.LastEventTS(p.db, agent, "close_failed")
	return err == nil && limitHandled(atLimit, t, now-failedAt, failed)
}

// agentViewPass is the tick's pass that stores the views.
func agentViewPass(av *agentview.Env) tick.NamedSweep {
	return tick.NamedSweep{Name: "agent-view", Run: func(db.Q, int64) error { return av.Refresh() }}
}

// paneRuns is whether the pane agent's row names is up with something other than its shell in front (agentview.Env.PaneRuns).
func (p *Parts) paneRuns(agent string) bool {
	row, err := db.GetAgentState(p.db, agent)
	if err != nil || row == nil || row.Terminal.String == "" || p.LC == nil || p.LC.term == nil {
		return false
	}
	lister, ok := p.LC.term.Backend.(term.PaneLister)
	if !ok {
		return false
	}
	panes, ok := lister.ListPanes()
	if !ok {
		return false
	}
	for _, pane := range panes {
		if pane.Handle == row.Terminal.String {
			return !pane.Dead && !pane.AtShell()
		}
	}
	return false
}

// serversOf is an agent's servers, lowest port first: this machine's tracker's and those its runner's newest heartbeat names.
func serversOf(cfg Config) func(agent string) []procload.Server {
	if cfg.Nodes == nil {
		return cfg.Servers
	}
	return func(agent string) []procload.Server {
		var here []procload.Server
		if cfg.Servers != nil {
			here = cfg.Servers(agent)
		}
		all := append(here, cfg.Nodes.ServersOf(agent)...)
		slices.SortStableFunc(all, func(a, b procload.Server) int { return cmp.Compare(a.Port, b.Port) })
		return all
	}
}

// awayOf is the machine an agent's session is on while that machine is offline (nodes.Registry.Away), as unix seconds; none without
// runners.
func awayOf(n *nodes.Registry) func(agent string) (string, int64) {
	return func(agent string) (string, int64) {
		if n == nil {
			return "", 0
		}
		machine, since := n.Away(agent)
		return machine, since.Unix()
	}
}

// serverJobs is agentview.Env.ServerJobs: which listed shell job runs each server, read from the agent's terminal's processes.
func (p *Parts) serverJobs(agent string, jobs []agentview.Job, servers []procload.Server) map[int]string {
	handle, err := db.Terminal(p.db, agent)
	if err != nil || handle == "" {
		return nil
	}
	var shells []sessionrpc.RunningJob
	for _, j := range jobs {
		if j.Kind == "shell" && j.ID != "" {
			shells = append(shells, sessionrpc.RunningJob{ID: j.ID, Type: j.Kind, Name: j.Label})
		}
	}
	pids := map[int]int{}
	for _, s := range servers {
		pids[s.Port] = s.PID
	}
	if len(shells) == 0 {
		return nil
	}
	return sessionrpc.ServerJobs(p.db, agent, p.panePid(handle), shells, pids)
}
