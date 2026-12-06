// Package placement picks the machine an agent's session starts on (docs/several-machines.md sections 6 and 7): on Auto the machine of its
// last session while that has room, else the master's own while it has room, else the device with the most room; on Manual an agent pinned
// to a device starts there.
package placement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/agentload"
	"github.com/handline/handline/go/scheduler/pause"
)

// Key is the setting that says how agents are placed: Auto (the default) places them by load, Manual starts a pinned agent (agents.device)
// on its device and places the others as Auto does.
const (
	Key    = "agent_placement"
	Auto   = "auto"
	Manual = "manual"
)

// Before a machine has an open session to average, a session picked for it counts as one core busy and this much memory.
const newSessionRSS = int64(1) << 30

// Room is a machine's load now: the sessions on it, its cores; the CPU every process uses and its agents' part (percent of the whole machine, the
// load list's figure); its agents' memory, and its free and total memory, in bytes.
type Room struct {
	Sessions, Cores              int
	CPU, AgentsCPU               float64
	AgentsRSS, RAMFree, RAMTotal int64
}

// Limits are what every machine is full at; 0 turns one off. A machine's CPU limit is its own (nodes.cpu_limit_pct).
type Limits struct {
	Sessions   int // most sessions on one machine (host_active_cap)
	RAMFreePct int // least free memory, in percent of all (ram_free_min_pct)
}

// Holds is whether a runner holds a workspace's repo (projects.Syncer.Holds).
type Holds func(node, workspace string) bool

// Placer places agents. Here is the master's own room; Limits the caps.
type Placer struct {
	DB     *sql.DB
	Home   string
	Reg    *nodes.Registry
	Holds  Holds
	Here   func() (Room, error)
	Limits func() Limits
	// Manual is whether placement is Manual (Key); nil is Auto.
	Manual func() bool
	// Linked is whether the master holds a link to a machine now (Registry.IsLinked); nil takes a heartbeat for one.
	Linked func(node string) bool
	Log    func(format string, a ...any)

	mu       sync.Mutex
	reserved map[string]int     // by machine, the sessions picked for it whose terminal is not open yet
	picked   map[string]picking // by agent, its pick until its terminal opens or fails
}

// picking is a pick waiting for its terminal: the machine it opens on, which becomes the agent's once it opens, and why it opens there.
type picking struct {
	node, why string
}

// need is what an agent's session needs of a machine, and what placement goes by.
type need struct {
	agent     string
	workspace string
	cli       string // its vendor's CLI
	pin       string // the device it is pinned to (agents.device), "" for none
	load      agentload.Load
}

// Where is the runner agent's session opens on, "" for this machine (term.Machines.Where), or held: why it opens nowhere, as no machine
// that is On can take it. The pick holds a slot there until Placed.
func (p *Placer) Where(agent string) (node, held string) {
	key, n, err := p.agentNeed(agent) // read before the lock: a load read is not quick
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reserved == nil {
		p.reserved, p.picked = map[string]int{}, map[string]picking{}
	}
	p.release(agent) // a pick before it whose terminal never said
	node, why, nowhere := p.Reg.Self, "", false
	if err == nil {
		node, why, nowhere, err = p.pick(key, n)
	}
	switch {
	case err != nil && p.Reg.Takes(p.Reg.Self) != "":
		p.log("placement: %s: %v - this machine is Off, so it starts nowhere", agent, err)
		return "", heldText("where it starts could not be read")
	case err != nil:
		p.log("placement: %s: %v - it starts here", agent, err)
		node, why = p.Reg.Self, "where it starts could not be read"
	case nowhere:
		p.log("placement: %s: %s - it starts nowhere", agent, why)
		return "", heldText(why)
	case why != "":
		p.log("placement: %s: %s (%s)", agent, why, p.name(node))
	}
	p.reserved[node]++
	p.picked[agent] = picking{node, why}
	if node == p.Reg.Self {
		return "", ""
	}
	return node, ""
}

// Held is why agent's next session can start on no machine now (pause.NowhereOn and placement's reason), "" when one can take it or
// it has a session already, which its work goes to. Only this machine being Off can hold it.
func (p *Placer) Held(agent string) string {
	if p.Reg.Takes(p.Reg.Self) == "" {
		return ""
	}
	key, err := paths.AgentKeyIn(p.DB, agent)
	if err != nil || key == "" {
		return ""
	}
	var terminal sql.NullString
	if p.DB.QueryRowContext(context.Background(), "SELECT terminal FROM agent_state WHERE agent = ?", key).Scan(&terminal) == nil &&
		terminal.String != "" {
		return ""
	}
	return p.nowhere(agent)
}

// CanStart is whether a machine that is On can take agent's next session now (nodes.Registry.OffMachine asks it before a handover).
func (p *Placer) CanStart(agent string) bool { return p.nowhere(agent) == "" }

// nowhere is Held's reason, asked whatever sessions agent has.
func (p *Placer) nowhere(agent string) string {
	key, n, err := p.agentNeed(agent)
	if err != nil || key == "" {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if got, had := p.picked[agent]; had { // as Status: without the agent's own pick
		p.reserved[got.node]--
		defer func() { p.reserved[got.node]++ }()
	}
	_, why, nowhere, err := p.pick(key, n)
	if err != nil || !nowhere {
		return ""
	}
	return heldText(why)
}

func heldText(why string) string { return pause.NowhereOn + ": " + why + "." }

// Next is the runner agent's next session would open on now, "" for this machine (or nowhere); it holds nothing (nodes.Registry.DeviceOf).
func (p *Placer) Next(agent string) string {
	pl, err := p.Status(agent)
	if err != nil {
		p.log("placement: %s: %v - its account is chosen as this machine's", agent, err)
		return ""
	}
	if pl.Device == p.Reg.Self {
		return ""
	}
	return pl.Device
}

// Placement is one agent's row of node.status' placement: where its next session starts (a node id), why ("" when it starts on the machine
// of its last session or the master's own, which has room), and its pin.
type Placement struct {
	Agent  string `json:"agent"`
	Device string `json:"device"`
	Why    string `json:"why"`
	Pin    string `json:"pin,omitempty"`
}

// Status is agent's Placement now, what Devices shows; it holds nothing.
func (p *Placer) Status(agent string) (Placement, error) {
	pl := Placement{Agent: agent, Device: p.Reg.Self}
	key, n, err := p.agentNeed(agent)
	if err != nil || key == "" {
		return pl, err
	}
	pl.Pin = n.pin
	p.mu.Lock()
	defer p.mu.Unlock()
	if got, had := p.picked[agent]; had { // as Where picks: without the agent's own pick before
		p.reserved[got.node]--
		defer func() { p.reserved[got.node]++ }()
	}
	pl.Device, pl.Why, _, err = p.pick(key, n)
	return pl, err
}

// agentNeed is agent's key and need; key "" for one not on the roster, which starts here as before runners.
func (p *Placer) agentNeed(agent string) (string, need, error) {
	key, err := paths.AgentKeyIn(p.DB, agent)
	if err != nil || key == "" {
		return "", need{}, err
	}
	n, err := p.needOf(key)
	return key, n, err
}

// Placed is told whether agent's terminal opened where Where picked (term.Machines.Placed): its slot is given back, and once it opened
// that machine becomes the agent's, wherever it is: agent_state.node says where its session runs, so an agent whose device went away and
// which started here is on this machine, not shown on the one it left. A start on another machine than its last session's says so in its
// chat, with why (a wake that left a runner has cleared that machine, and says it itself).
func (p *Placer) Placed(agent string, ok bool) {
	p.mu.Lock()
	got, had := p.picked[agent]
	p.release(agent)
	p.mu.Unlock()
	if !had || !ok {
		return
	}
	key, err := paths.AgentKeyIn(p.DB, agent)
	var last sql.NullString
	if err == nil && key != "" {
		if err = p.DB.QueryRowContext(context.Background(), "SELECT node FROM agent_state WHERE agent = ?", key).Scan(&last); errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
	}
	if err == nil && key != "" {
		_, err = p.DB.Exec(`INSERT INTO agent_state(agent, state, updated, node) VALUES(?, 'IDLE', strftime('%s', 'now'), ?)
			ON CONFLICT(agent) DO UPDATE SET node = excluded.node`, key, got.node)
	}
	if err == nil && last.String != "" && last.String != got.node {
		_, err = db.AddEvent(p.DB, key, db.MachineMovedKind, db.KV{K: "from", V: p.name(last.String)}, db.KV{K: "to", V: p.name(got.node)},
			db.KV{K: "reason", V: got.why})
	}
	if err != nil {
		p.log("placement: %s: its machine %s was not kept: %v", agent, got.node, err)
	}
}

func (p *Placer) release(agent string) {
	if got, had := p.picked[agent]; had {
		p.reserved[got.node]--
		delete(p.picked, agent)
	}
}

// pick is the machine for agent's next session and why it is placed so ("" when it starts on its last session's machine or this one,
// which has room). held is that no machine can take it: this one is Off and no other that is On can.
func (p *Placer) pick(key string, n need) (node string, why string, held bool, err error) {
	if key == "" {
		return p.Reg.Self, "", false, nil // not on the roster: as before runners, here
	}
	var last sql.NullString
	if err := p.DB.QueryRowContext(context.Background(), "SELECT node FROM agent_state WHERE agent = ?", key).Scan(&last); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", false, err
	}
	l := p.Limits()
	selfOff := p.Reg.Takes(p.Reg.Self) != ""
	var whys []string
	if node, why, ok := p.first(n, last.String, l, selfOff); ok {
		return node, why, false, nil
	} else if why != "" {
		whys = append(whys, why)
	}
	if selfOff {
		whys = append(whys, "this machine is set to Off")
	} else {
		lacks := p.lacks(p.Reg.Self, n, l)
		if lacks == "" {
			return p.Reg.Self, strings.Join(whys, "; "), false, nil
		}
		whys = append(whys, p.about(p.Reg.Self, lacks))
	}
	why = strings.Join(whys, "; ")
	best, kept := p.best(n, l)
	if best != "" {
		return best, why, false, nil
	}
	if !selfOff { // no device has room: this machine, which waits or starts as today
		if kept == "" {
			kept = "no other device has room"
		}
		return p.Reg.Self, why + "; " + kept + ", so it stays here", false, nil
	}
	if least := p.leastOver(n, l); least != "" {
		return least, why + "; " + p.name(least) + " is the least over", false, nil
	}
	if kept == "" {
		kept = "no other device is On"
	}
	return p.Reg.Self, why + "; " + kept, true, nil // nowhere fits and this machine is Off: it waits
}

// first is where the agent's pin on Manual, or else its last session's machine, starts it (ok), or why that machine does not ("" when none
// is named or it is this one, which pick weighs next).
func (p *Placer) first(n need, last string, l Limits, selfOff bool) (node, why string, ok bool) {
	if n.pin == "" || p.Manual == nil || !p.Manual() {
		if last == "" || last == p.Reg.Self {
			return "", "", false
		}
		if lacks := p.lacks(last, n, l); lacks != "" {
			return "", p.about(last, lacks), false
		}
		return last, "", true // a resume keeps its conversation there
	}
	if n.pin == p.Reg.Self && !selfOff {
		return p.Reg.Self, "", true
	}
	lacks := p.lacks(n.pin, n, l)
	if lacks == "" {
		return n.pin, "pinned to " + p.name(n.pin), true
	}
	why = fmt.Sprintf("pinned to %s, which cannot take it now (%s)", p.name(n.pin), lacks)
	if !selfOff {
		return p.Reg.Self, why + ", so it starts here", true
	}
	return "", why, false
}

// best is the other device with the most room for a session needing n, "" for none: one that has the programs the agent's heavy commands
// ran comes first, then the most CPU under its limit, then the most free memory. kept is why another device could not, one that takes
// work first ("" when there is none).
func (p *Placer) best(n need, l Limits) (best, kept string) {
	want := usedPrograms(n.load)
	used, head, free := -1, -1.0, int64(-1)
	keptTakes := false
	for _, d := range p.machines() {
		if d == p.Reg.Self {
			continue
		}
		if lacks := p.lacks(d, n, l); lacks != "" {
			if takes := p.Reg.Takes(d) == ""; kept == "" || takes && !keptTakes {
				kept, keptTakes = p.name(d)+": "+lacks, takes
			}
			continue
		}
		r, err := p.room(d)
		if err != nil {
			continue
		}
		b, _, _ := p.Reg.Heard(d)
		has := 0
		for _, prog := range want {
			if contains(b.Has.Programs, prog) {
				has++
			}
		}
		h := float64(p.cpuLimit(d)) - r.CPU
		if p.cpuLimit(d) == 0 {
			h = 100 - r.CPU
		}
		if has > used || has == used && (h > head || h == head && r.RAMFree > free) {
			best, used, head, free = d, has, h, r.RAMFree
		}
	}
	return best, kept
}

// about is why node lacks room said of it by name: "Mac mini CPU at 92%", "MacBook Air is set to Off", "MacBook Air: codex not installed".
func (p *Placer) about(node, lacks string) string {
	switch {
	case strings.HasPrefix(lacks, "it "):
		return p.name(node) + strings.TrimPrefix(lacks, "it")
	case strings.HasPrefix(lacks, "CPU ") || strings.HasPrefix(lacks, "memory "):
		return p.name(node) + " " + lacks
	}
	return p.name(node) + ": " + lacks
}

// leastOver is the other device that is On and could take n but for its load, the one least over its limits; "" for none. With this
// machine Off and none under its limits, a start goes there rather than wait.
func (p *Placer) leastOver(n need, l Limits) string {
	least, by := "", 0.0
	for _, d := range p.machines() {
		if d == p.Reg.Self || p.unfit(d, n) != "" {
			continue
		}
		r, err := p.room(d)
		if err != nil {
			continue
		}
		if o := over(r, p.cpuLimit(d), l); least == "" || o < by {
			least, by = d, o
		}
	}
	return least
}

// usedPrograms is the programs an agent's heavy commands ran (xcodebuild, gradle): a device that has them is preferred, though an agent
// installs what it lacks.
func usedPrograms(l agentload.Load) []string {
	var out []string
	for _, s := range l.Shapes {
		prog, _, _ := strings.Cut(s.Name, " ")
		if !strings.HasPrefix(prog, "@") && !strings.Contains(prog, ".") { // a script (check.sh, run.py) is the repo's, not the device's
			out = append(out, prog)
		}
	}
	return uniq(out)
}

// Lacks is why agent's session cannot start on node now, "" when it can ("codex not installed"): what node.status shows for each agent.
func (p *Placer) Lacks(agent, node string) string {
	key, err := paths.AgentKeyIn(p.DB, agent)
	if err != nil || key == "" {
		return "not an agent here"
	}
	n, err := p.needOf(key)
	if err != nil {
		return err.Error()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lacks(node, n, p.Limits())
}

// lacks is the first reason node cannot take a session that needs n under l, "" when it can: unfit, or full.
func (p *Placer) lacks(node string, n need, l Limits) string {
	if why := p.unfit(node, n); why != "" {
		return why
	}
	r, err := p.room(node)
	if err != nil {
		return "its sessions could not be counted: " + err.Error()
	}
	return full(r, p.cpuLimit(node), l)
}

// unfit is why node can take no session that needs n whatever its load, "" when it can.
func (p *Placer) unfit(node string, n need) string {
	if why := p.Reg.Takes(node); why != "" {
		return why
	}
	if node == p.Reg.Self {
		return ""
	}
	if p.Linked != nil && !p.Linked(node) {
		return "it is not linked to this master"
	}
	if n.agent != "" {
		if why := p.Reg.AccountsWhy(n.agent, node); why != "" {
			return why
		}
	}
	if p.Holds == nil || !p.Holds(node, n.workspace) {
		return "its project is not there"
	}
	b, _, _ := p.Reg.Heard(node)
	if !contains(b.Has.CLIs, n.cli) {
		return n.cli + " not installed"
	}
	return ""
}

// full is why a machine with r is over its CPU limit (cpu, 0 for none) or l, "" when it has room: "CPU at 92%".
func full(r Room, cpu int, l Limits) string {
	switch {
	case l.Sessions > 0 && r.Sessions >= l.Sessions:
		return fmt.Sprintf("full: %d of %d sessions", r.Sessions, l.Sessions)
	case cpu > 0 && r.CPU >= float64(cpu):
		return fmt.Sprintf("CPU at %d%%", int(r.CPU+0.5))
	case l.RAMFreePct > 0 && r.RAMTotal > 0 && r.RAMFree*100 < int64(l.RAMFreePct)*r.RAMTotal:
		return fmt.Sprintf("memory at %d%% free", r.RAMFree*100/r.RAMTotal)
	}
	return ""
}

// over is how far a machine with r is over its limits, in percent points (a session over the cap counts as one), 0 for under.
func over(r Room, cpu int, l Limits) float64 {
	o := 0.0
	if l.Sessions > 0 && r.Sessions >= l.Sessions {
		o += float64(r.Sessions - l.Sessions + 1)
	}
	if cpu > 0 && r.CPU >= float64(cpu) {
		o += r.CPU - float64(cpu)
	}
	if l.RAMFreePct > 0 && r.RAMTotal > 0 {
		if free := float64(r.RAMFree*100) / float64(r.RAMTotal); free < float64(l.RAMFreePct) {
			o += float64(l.RAMFreePct) - free
		}
	}
	return o
}

// CPULimits are the CPU limits a machine takes (the cpu_limit_pct setting), in percent of the whole machine.
var CPULimits = []int64{25, 50, 75}

// cpuLimit is node's CPU limit in percent of the whole machine (the cpu_limit_pct setting), 0 for none.
func (p *Placer) cpuLimit(node string) int {
	var pct sql.NullInt64
	if err := p.DB.QueryRowContext(context.Background(), "SELECT cpu_limit_pct FROM nodes WHERE id = ?", node).Scan(&pct); err != nil && !errors.Is(err, sql.ErrNoRows) {
		p.log("placement: the CPU limit of %s could not be read: %v", node, err)
	}
	return int(pct.Int64)
}

// machines is this machine and the others of this master, in join order.
func (p *Placer) machines() []string {
	out := []string{p.Reg.Self}
	rs, err := p.DB.Query("SELECT id FROM nodes WHERE id != ? ORDER BY joined_at, id", p.Reg.Self)
	if err != nil {
		p.log("placement: the machines could not be read: %v", err)
		return out
	}
	defer rs.Close()
	for rs.Next() {
		var id string
		if rs.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

// room is node's load now, with the sessions picked for it and not open yet each counted as using what its open sessions use on average:
// the master's from its own sampler, a runner's from its heartbeat and the sessions the master opened there.
func (p *Placer) room(node string) (Room, error) {
	var r Room
	measured := 0 // the sessions the load was measured with
	if node == p.Reg.Self {
		if p.Here != nil {
			var err error
			if r, err = p.Here(); err != nil {
				return r, err
			}
		}
		measured = r.Sessions
	} else {
		b, _, _ := p.Reg.Heard(node)
		r = Room{Cores: b.Load.Cores, CPU: b.Load.CPU, AgentsCPU: b.Load.AgentsCPU, AgentsRSS: b.Load.AgentsRSS, RAMFree: b.Load.RAMFree, RAMTotal: b.Load.RAMTotal}
		if err := p.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM node_sessions WHERE node = ?", node).Scan(&r.Sessions); err != nil {
			return r, err
		}
		measured = len(b.Sessions)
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

func (p *Placer) name(node string) string {
	var name string
	if p.DB.QueryRow("SELECT name FROM nodes WHERE id = ?", node).Scan(&name) != nil {
		return node
	}
	return name
}

// needOf is what the agent keyed key needs: its workspace, its vendor's CLI, its pin and its load.
func (p *Placer) needOf(key string) (need, error) {
	_, id, ok := actor.Parse(key)
	if !ok {
		return need{}, fmt.Errorf("%s is not an agent's key", key)
	}
	var ws int64
	var vendor, pin sql.NullString
	if err := p.DB.QueryRow("SELECT workspace, vendor, device FROM agents WHERE id = ?", id).Scan(&ws, &vendor, &pin); err != nil {
		return need{}, err
	}
	n := need{agent: key, workspace: actor.Key(actor.Workspace, ws), cli: team.DefaultVendor, pin: pin.String}
	if vendor.String != "" {
		n.cli = vendor.String
	}
	var err error
	if n.load, err = agentload.Of(p.DB, key, p.now()); err != nil {
		return need{}, err
	}
	return n, nil
}

func (p *Placer) now() int64 {
	if p.Reg != nil {
		return p.Reg.Now().Unix()
	}
	return time.Now().Unix()
}

// Check is every program an agent's heavy commands ran: what a runner is asked to say it has (nodes.Registry.Check).
func (p *Placer) Check() []string {
	var out []string
	loads, err := agentload.All(p.DB, p.now())
	if err != nil {
		p.log("placement: the agents' loads could not be read: %v", err)
	}
	for _, l := range loads {
		out = append(out, usedPrograms(l)...)
	}
	return uniq(out)
}

func uniq(s []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func (p *Placer) log(format string, a ...any) {
	if p.Log != nil {
		p.Log(format, a...)
	}
}
