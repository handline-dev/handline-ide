// Package placement is where an agent's session starts (docs/several-machines.md section 7): on the machine of its workspace
// (workspaces.machine) and nowhere else, once that machine can take it. An agent on no workspace's roster starts on the master.
package placement

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/sysres"
)

// Before a machine has an open session to average, a session picked for it counts as one core busy and this much memory.
const newSessionRSS = int64(1) << 30

// Room is a machine's load now: the sessions on it, its cores; the CPU every process uses and its agents' part (percent of the whole machine, the
// load list's figure); its agents' memory, and its free and total memory, in bytes; its memory pressure (sysres.Machine.Pressure).
type Room struct {
	Sessions, Cores              int
	CPU, AgentsCPU               float64
	AgentsRSS, RAMFree, RAMTotal int64
	Pressure                     int
}

// Placer places agents.
type Placer struct {
	DB  *sql.DB
	Reg *nodes.Registry
	// Copies says which machines hold a workspace of their own and why one does not yet (wscopy.Copier); nil means only a workspace's own
	// machine holds it.
	Copies Copies
	// Passes is whether a person passes agent's start past its machine's CPU limit now (a force start, a message of theirs waiting); nil
	// is never.
	Passes func(agent string) bool
	// FolderGone is the folder agent works in when this machine no longer has it, "" when it does; nil asks nothing.
	FolderGone func(agent string) string
	Log        func(format string, a ...any)

	mu           sync.Mutex
	reserved     map[string]int    // by machine, the sessions picked for it whose terminal is not open yet
	picked       map[string]string // by agent, the machine of its pick until its terminal opens or fails
	holds        map[string]string // by workspace or agent key, why work starts nothing now (Hold)
	movingAgents map[string]string // agent to workspace, for mutually exclusive moves
	idle         map[string]string // by agent with no task, the machine chosen for its next start until its terminal opens
	updating     map[string]string // by machine and vendor, why no session of that vendor starts there now (HoldVendor)
}

// need is what an agent's session needs: its machine, its workspace (key) and its vendor's CLI.
type need struct {
	agent     string // its key
	helper    bool   // a prospective helper does not own the agent's existing reservation
	machine   string
	workspace string
	cli       string
	anyLogin  bool        // which accounts are logged in there holds nothing (HeldByMachine)
	task      int64       // the open task its session is for, 0 for none
	assigner  string      // who gave that task, while it has no machine of its own (taskAt)
	placed    bool        // its machine was picked for its task, and is kept when its session is asked for
	moves     bool        // the pick also takes an open session there (Relocates)
	wait      hold.Reason // why no device can take its task, whichever machine is named
	home      string      // the machine of its workspace's checkout, the one machine that holds a copy for now (holdsCopy)
	wsName    string      // its workspace's name, for the words of a hold
	wsID      int64       // its workspace's id, 0 for none
	gone      string      // the folder it works in when this machine no longer has it (FolderGone)
}

// Where is the runner agent's session opens on, "" for this machine (term.Machines.Where), or held: why it opens nowhere now, as its
// machine cannot take it. The pick holds a slot there until Placed.
func (p *Placer) Where(agent string) (node string, held hold.Reason) {
	n, err := p.needOf(agent) // read before the lock: a load read is not quick
	p.keepPlaced(n, err)      // the task's one machine, even while it waits there for a login
	passes := p.passes(agent)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reserved == nil {
		p.reserved, p.picked = map[string]int{}, map[string]string{}
	}
	p.release(agent) // a pick before it whose terminal never said
	if why := p.refusal(agent, n, err, passes); !why.None() {
		p.log("placement: %s: %s - it waits", agent, why.Clause())
		return "", why
	}
	p.reserved[n.machine]++
	p.picked[agent] = n.machine
	if n.machine == p.Reg.Self {
		return "", hold.Reason{}
	}
	return n.machine, hold.Reason{}
}

// Held is every reason agent's next session cannot start now, none when its machine can take it or it has a session already, which its
// work goes to. A hold on its workspace (Hold) holds its work in a session too.
func (p *Placer) Held(agent string) hold.List {
	n, err := p.needOf(agent)
	if err != nil {
		return nil
	}
	p.keepPlaced(n, nil) // a start held for its workspace's copy never reaches Where, and the copy is made for the machine the task keeps
	return p.held(agent, n)
}

// HeldByMachine is Held with the logins there left out: a machine that could take agent's session but for an account to start it on does
// not hold it.
func (p *Placer) HeldByMachine(agent string) hold.List {
	n, err := p.needOf(agent)
	if err != nil {
		return nil
	}
	n.anyLogin = true
	return p.held(agent, n)
}

func (p *Placer) held(agent string, n need) hold.List {
	p.mu.Lock()
	why := p.holds[n.agent]
	if why == "" {
		why = p.holds[n.workspace]
	}
	p.mu.Unlock()
	if why != "" {
		return hold.List{moving(why)}
	}
	if n.agent != "" && team.HasTerminal(p.DB, n.agent) {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if why := p.lacksBut(agent, n); !why.None() {
		return hold.List{why}
	}
	return nil
}

// moving is the reason a workspace's agents wait while it moves, why said of it by name ("harbor is moving to MacBook Air").
func moving(why string) hold.Reason { return hold.Reason{Kind: hold.WorkspaceMoving, Cause: why} }

func (p *Placer) passes(agent string) bool { return p.Passes != nil && p.Passes(agent) }

// Next is the runner agent's next session would open on, "" for this machine; it holds nothing (nodes.Registry.DeviceOf).
func (p *Placer) Next(agent string) string {
	n, err := p.needOf(agent)
	if err != nil {
		p.log("placement: %s: %v - its account is chosen as this machine's", agent, err)
		return ""
	}
	if n.machine == p.Reg.Self {
		return ""
	}
	return n.machine
}

// Placed is told whether agent's terminal opened where Where picked (term.Machines.Placed): its slot is given back, and once it opened
// that machine becomes the agent's: agent_state.node says where its session runs.
func (p *Placer) Placed(agent string, ok bool) {
	p.mu.Lock()
	node, had := p.picked[agent]
	p.release(agent)
	if ok {
		if key, err := paths.AgentKeyIn(p.DB, agent); err == nil {
			delete(p.idle, key)
		}
	}
	p.mu.Unlock()
	if !had || !ok {
		return
	}
	key, err := paths.AgentKeyIn(p.DB, agent)
	if err == nil && key != "" {
		err = db.SetNode(p.DB, key, node)
	}
	if err != nil {
		p.log("placement: %s: its machine %s was not kept: %v", agent, node, err)
	}
}

// CannotStart is why agent's machine can start no session of its now, "" when it can or only its CPU limit holds it.
func (p *Placer) CannotStart(agent string) hold.Reason {
	n, err := p.needOf(agent)
	if err != nil {
		return hold.Reason{Kind: hold.DeviceUnfit, Cause: "where it starts could not be read"}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if why := p.lacks(n); !why.IsBusy() {
		return why
	}
	return hold.Reason{}
}

// on is a reason of kind that holds node's sessions, why said of it as a clause to follow its name.
func (p *Placer) on(kind hold.Kind, node, why string) hold.Reason {
	return hold.Reason{Kind: kind, Device: node, Name: p.name(node), Cause: why}
}

// lacksBut is lacks without agent's own pick, which its terminal has not said of yet.
func (p *Placer) lacksBut(agent string, n need) hold.Reason {
	if node, had := p.picked[agent]; had {
		p.reserved[node]--
		defer func() { p.reserved[node]++ }()
	}
	return p.lacks(n)
}

// lacks is why n's machine cannot take its session now, said of the machine by name ("MacBook Air is offline",
// "Mac mini is at its CPU limit"), none when it can.
func (p *Placer) lacks(n need) hold.Reason {
	if n.agent == "" {
		return hold.Reason{} // not on the roster: on the master, as before runners
	}
	if why := p.holds[n.agent]; why != "" {
		return moving(why)
	}
	if why := p.holds[n.workspace]; why != "" && n.workspace != "" {
		return moving(why)
	}
	if !n.wait.None() {
		return n.wait
	}
	node := p.Reg.Self
	if n.machine != "" {
		node = n.machine
	}
	if known, err := team.NodeKnown(p.DB, node); err == nil && !known && node != p.Reg.Self {
		return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: "Its machine was removed"}
	}
	if n.wsID != 0 && !p.hasCopy(n, node) {
		return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: p.copyWait(n, node)}
	}
	if n.gone != "" && node == n.home { // its folder is a path of its workspace's machine
		return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: n.gone + " is not on " + p.name(node)}
	}
	if n.task != 0 {
		if why := p.taskShare(n, node); !why.None() {
			return why
		}
	} else {
		if why := p.unshared(node, n); !why.None() {
			return why
		}
	}
	if cause := p.updating[node+"\x00"+n.cli]; cause != "" {
		return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Name: p.name(node), Cause: cause}
	}
	if why := p.unfit(node, n); !why.None() {
		return why
	}
	if why := p.full(node); why != "" {
		return p.on(hold.CPULimit, node, why)
	}
	return hold.Reason{}
}

// unfit is why node can take no session that needs n whatever its load, none when it can. A login or a CLI missing on this machine holds
// nothing: its launch is refused in words that name the step to take.
func (p *Placer) unfit(node string, n need) hold.Reason {
	if why := p.Reg.Takes(node); !why.None() {
		return why
	}
	if node == p.Reg.Self {
		return p.reasonOf(node, p.ownModelWhy(n))
	}
	b, _, heard := p.Reg.Heard(node)
	return p.reasonOf(node, p.lacking(node, n, b, heard))
}

// ownModelWhy is why this machine's accounts do not have the model of n's agent, the zero Why when they do or nothing says: the one
// thing of its logins that holds it, as a start would only be refused for it at its first turn.
func (p *Placer) ownModelWhy(n need) nodes.Why {
	if n.anyLogin || !team.ListsModels(n.cli) {
		return nodes.Why{}
	}
	const heard = false // this machine sends itself no heartbeat
	if why := p.Reg.AccountsWhy(n.agent, n.cli, p.Reg.Self, runner.Beat{}, heard); why.Cause == team.OffNoModel {
		return why
	}
	return nodes.Why{}
}

// reasonOf is why as the reason node holds a session: no login or none that can start it is NotLoggedIn, any other lack keeps the machine
// from running the agent.
func (p *Placer) reasonOf(node string, why nodes.Why) hold.Reason {
	switch why.Kind {
	case "":
		return hold.Reason{}
	case nodes.WhyLogin:
		r := p.on(hold.NotLoggedIn, node, why.Text)
		r.Vendor = why.Vendor
		return r
	case BlockCLI:
		r := p.on(hold.ToolMissing, node, why.Text)
		r.Vendor = why.Vendor
		return r
	case nodes.WhyAccount:
		r := p.on(hold.NoAccount, node, why.Text)
		r.Account = why.Account
		return r
	}
	return p.on(hold.DeviceUnfit, node, why.Text)
}

// notInstalled ends the reason of a CLI missing on a machine.
const notInstalled = " not installed"

// lacking is why node, were it On and linked, could not run a session that needs n: its version, the CLI or an account to start on. b and heard
// are its newest heartbeat.
func (p *Placer) lacking(node string, n need, b runner.Beat, heard bool) nodes.Why {
	if why := p.Reg.VersionWhy(node); why != "" {
		return nodes.Why{Kind: nodes.WhyVersion, Text: why}
	}
	if !slices.Contains(b.Has.CLIs, n.cli) {
		return nodes.Why{Kind: BlockCLI, Text: n.cli + notInstalled, Vendor: n.cli}
	}
	if n.anyLogin {
		return nodes.Why{}
	}
	why := p.Reg.AccountsWhy(n.agent, n.cli, node, b, heard)
	if why.Cause == team.OffRule {
		why.Workspace = n.workspace
	}
	return why
}

// full is why node is busy (under memory pressure, or at its CPU limit), "" when it has room or none of its agents is mid-turn: a machine
// with no agent working never holds a start, so a program of the person's own never stalls the agents alone.
func (p *Placer) full(node string) string {
	cpu := p.cpuLimit(node)
	working, _ := db.MidTurnOn(p.DB, node, node == p.Reg.Self) // a read that fails counts none working, which holds nothing
	if !working && p.reserved[node] == 0 {
		return ""
	}
	r, err := p.room(node)
	if err != nil {
		return "its load could not be read: " + err.Error()
	}
	if r.Pressure >= sysres.PressureWarning {
		return underPressure
	}
	if r.CPU >= float64(cpu) {
		return atLimit
	}
	return ""
}

// Why a busy machine takes no new session.
const (
	atLimit       = "it is at its CPU limit"
	underPressure = "it is under memory pressure"
)

// CPULimits are the CPU limits a machine takes (the cpu_limit_pct setting), in percent of the whole machine.
var CPULimits = []int64{25, 50, 75, 90}

// cpuLimit is node's CPU limit in percent of the whole machine: its cpu_limit_pct setting, else the default.
func (p *Placer) cpuLimit(node string) int {
	var pct sql.NullInt64
	if err := p.DB.QueryRowContext(context.Background(), "SELECT cpu_limit_pct FROM nodes WHERE id = ?", node).Scan(&pct); err != nil && !errors.Is(err, sql.ErrNoRows) {
		p.log("placement: the CPU limit of %s could not be read: %v", node, err)
	}
	return int(cmp.Or(pct.Int64, config.DefaultCPULimit))
}

// room is node's load now, from its heartbeat, with the sessions picked for it or opened there since each counted as using what its open
// sessions use on average.
func (p *Placer) room(node string) (Room, error) {
	b := p.Reg.LoadOn(node)
	measured := len(b.Sessions) // the sessions the load was measured with
	r := Room{Sessions: measured, Cores: b.Load.Cores, CPU: orIdle(b.Load.CPU), AgentsCPU: orIdle(b.Load.AgentsCPU), AgentsRSS: b.Load.AgentsRSS, RAMFree: b.Load.RAMFree, RAMTotal: b.Load.RAMTotal, Pressure: b.Load.Pressure}
	if node != p.Reg.Self { // a runner's newest heartbeat may be older than a session opened there
		if err := p.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM node_sessions WHERE node = ?", node).Scan(&r.Sessions); err != nil {
			return r, err
		}
	}
	r.Sessions += p.reserved[node]
	extra := r.Sessions - measured
	if extra <= 0 {
		return r, nil
	}
	var cpu float64
	var rss int64
	switch {
	case measured > 0:
		cpu, rss = r.AgentsCPU/float64(measured)*float64(extra), r.AgentsRSS/int64(measured)*int64(extra)
	case r.Cores > 0:
		cpu, rss = 100/float64(r.Cores)*float64(extra), newSessionRSS*int64(extra)
	}
	r.CPU, r.AgentsCPU = r.CPU+cpu, r.AgentsCPU+cpu
	r.AgentsRSS, r.RAMFree = r.AgentsRSS+rss, max(r.RAMFree-rss, 0)
	return r, nil
}

func (p *Placer) name(node string) string { return p.Reg.NodeName(node) }

// Machine is the node id of the machine agent's sessions open on: its workspace's, else the master's.
func (p *Placer) Machine(agent string) string {
	n, _ := p.needWith(agent, withTerminal)
	return n.machine
}

// needOf is what agent's session needs: its machine, the master's for one on no roster or whose workspace names none, and its vendor's CLI.
// The folder is looked at here, outside the placer's lock: a disk that hangs holds up its own agent's start, not every placement.
func (p *Placer) needOf(agent string) (need, error) {
	n, err := p.needWith(agent, withTerminal)
	if err == nil && n.agent != "" && n.home == p.Reg.Self && p.FolderGone != nil {
		n.gone = p.FolderGone(n.agent)
	}
	return n, err
}

// startKind is whether a session's terminal counts in where its start is placed.
type startKind bool

const (
	withTerminal    startKind = false
	withoutTerminal startKind = true
)

// needWith is needOf, with a session's terminal counted (withTerminal) or not (withoutTerminal, a start without it).
func (p *Placer) needWith(agent string, fresh startKind) (need, error) {
	n := need{machine: p.Reg.Self, cli: team.DefaultVendor}
	key, err := paths.AgentKeyIn(p.DB, agent)
	if err != nil || key == "" {
		return n, err
	}
	n.agent = key
	_, id, ok := actor.Parse(key)
	if !ok {
		return n, fmt.Errorf("%s is not an agent's key", key)
	}
	var ws sql.NullInt64
	var machine, wsName, vendor sql.NullString
	of, err := paths.KnowsAs(p.DB, key) // a temp runs its agent's vendor, unless it has its own (team.Roster)
	if err != nil {
		return n, err
	}
	_, ofID, ok := actor.Parse(of)
	if !ok {
		return n, fmt.Errorf("%s is not an agent's key", of)
	}
	err = p.DB.QueryRowContext(context.Background(), string("SELECT a.workspace, w.machine, w.name, COALESCE(CASE WHEN "+team.TempSQL("a")+" THEN a.vendor END, s.vendor) FROM agents a LEFT JOIN workspaces w ON w.id = a.workspace "+
		"LEFT JOIN agents s ON s.id = ? WHERE a.id = ?"), ofID, id).Scan(&ws, &machine, &wsName, &vendor)
	if errors.Is(err, sql.ErrNoRows) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	if ws.Valid {
		n.workspace, n.wsID = actor.Key(actor.Workspace, ws.Int64), ws.Int64
	}
	if machine.String != "" {
		n.machine = machine.String
	}
	n.home, n.wsName = n.machine, wsName.String
	if vendor.String != "" {
		n.cli = vendor.String
	}
	return p.taskMachine(n, fresh)
}

func (p *Placer) log(format string, a ...any) {
	if p.Log != nil {
		p.Log(format, a...)
	}
}

// orIdle is a heartbeat's CPU figure, 0 (idle) when it carries no reading.
func orIdle(pct *float64) float64 {
	if pct == nil {
		return 0
	}
	return *pct
}
