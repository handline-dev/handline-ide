package nodes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/pause"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
)

// A runner's heartbeat (runner.Beat, docs/several-machines.md section 1 item 4): a runner the master has not heard from for
// OfflineAfter is offline; after the reclaim time (ReclaimKey, ReclaimS
// by default) offline, its sessions are taken back.
const (
	OfflineAfter = 60 * time.Second
	ReclaimKey   = "node_reclaim_s"
	ReclaimS     = 30 * 60
	// BatteryKey is the battery switch: a Mac whose heartbeat says it went on battery is switched Off, and back On when it is
	// plugged in again. Off by default.
	BatteryKey = "node_battery_switch"
	// MoveOfferKey is the Move offer: a project's row offers a move while its machine runs full and another has room (off by default).
	MoveOfferKey = "move_offer"
	// MoveOfferDefault is the Move offer's default: off.
	MoveOfferDefault = false
)

// heard is a runner's newest heartbeat and when it came, with the board's account for each of its account folders, by folder.
type heard struct {
	beat     runner.Beat
	at       time.Time
	accounts map[string]string
}

// Heard is node's newest heartbeat and when it came; ok false when none came since this master started.
func (r *Registry) Heard(node string) (b runner.Beat, at time.Time, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.beats[node]
	return h.beat, h.at, ok
}

// Hear keeps b as node's newest heartbeat, heard at at.
func (r *Registry) Hear(node string, b runner.Beat, at time.Time) {
	accounts := r.boardAccounts(node, b)
	r.mu.Lock()
	r.beats[node] = heard{beat: b, at: at, accounts: accounts}
	h := r.busy[node]
	if h == nil {
		h = &procload.Hour{}
		r.busy[node] = h
	}
	h.Add(at.Unix(), b.Load.CPU)
	r.mu.Unlock()
}

// BusyHour is node's busy share over the hour before now, from its heartbeats; ok false when none came in it.
func (r *Registry) BusyHour(node string, now time.Time) (float64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.busy[node]; h != nil {
		return h.Share(now.Unix())
	}
	return 0, false
}

// MinutesAtOrOver is how many minutes of the hour before now node was at or over pct busy, from its heartbeats.
func (r *Registry) MinutesAtOrOver(node string, now time.Time, pct float64) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.busy[node]; h != nil {
		return h.MinutesAtOrOver(now.Unix(), pct)
	}
	return 0
}

// boardAccounts is, by account folder, the board's account for each one b names (AccountFor): an email is one account on every machine.
// A folder logged in as an email the board has no account for gets one on the owner's runner; on another person's, and where one cannot
// be found or made, it is left out. A folder named as in node's heartbeat before keeps its account.
func (r *Registry) boardAccounts(node string, b runner.Beat) map[string]string {
	r.mu.Lock()
	before := r.beats[node]
	r.mu.Unlock()
	was := map[string]string{}
	for _, a := range before.beat.Accounts {
		was[a.Name] = a.Email
	}
	var role string
	if err := r.DB.QueryRow("SELECT p.role FROM nodes n JOIN people p ON p.id = n.person WHERE n.id = ?", node).Scan(&role); err != nil &&
		!errors.Is(err, sql.ErrNoRows) {
		r.log("nodes: %s: whose machine it is cannot be read, so its new emails make no account: %v", node, err)
	}
	out := make(map[string]string, len(b.Accounts))
	for _, a := range b.Accounts {
		if board := before.accounts[a.Name]; board != "" && was[a.Name] == a.Email {
			out[a.Name] = board
			continue
		}
		board := a.Name
		var err error
		if r.AccountFor != nil {
			board, err = r.AccountFor(a.Email, a.Name, role == "owner")
		}
		if err != nil {
			r.log("nodes: %s: no account for its folder %s: %v", node, a.Name, err)
		}
		if board != "" {
			out[a.Name] = board
		}
	}
	return out
}

// Accounts is, by board account, the config dir of each account logged in on node (its login not refused), in the master's home's terms (a launch built here
// makes its paths node's): what an agent there starts on (lifecycle.DevicesPort). Two folders logged in as one email give one account.
func (r *Registry) Accounts(node string) map[string]string {
	r.mu.Lock()
	h := r.beats[node]
	r.mu.Unlock()
	out := map[string]string{}
	for _, a := range h.beat.Accounts {
		if board := h.accounts[a.Name]; board != "" && !a.LoginFailed && a.Dir != "" && filepath.IsLocal(a.Dir) && out[board] == "" {
			out[board] = filepath.Join(r.Home, a.Dir)
		}
	}
	return out
}

// NoLogin is why no agent starts on machine, a runner whose heartbeat names no Claude login: the words the app shows.
func NoLogin(machine string) string { return "no Claude login on " + machine }

// AccountsWhy is why none of agent's accounts can start on node (StartsOn), "" when one can.
func (r *Registry) AccountsWhy(agent, node string) string {
	if r.StartsOn == nil || r.StartsOn(agent, node) {
		return ""
	}
	r.mu.Lock()
	h, heard := r.beats[node]
	r.mu.Unlock()
	if heard && len(h.beat.Accounts) == 0 {
		return NoLogin(r.nodeName(node))
	}
	return "none of its accounts can start there"
}

// LoggedIn is, by board account, the runners whose newest heartbeat names it logged in (its login not refused), by node id.
func (r *Registry) LoggedIn() map[string][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string][]string{}
	for node, h := range r.beats {
		for _, a := range h.beat.Accounts {
			if board := h.accounts[a.Name]; board != "" && !a.LoginFailed && !slices.Contains(out[board], node) {
				out[board] = append(out[board], node)
			}
		}
	}
	for _, nodes := range out {
		slices.Sort(nodes)
	}
	return out
}

// DeviceOf is the runner agent's session runs on, else the one it would open on now (Placer.Next); "" for the master
// (lifecycle.DevicesPort).
func (r *Registry) DeviceOf(agent string) string {
	node, err := r.sessionNode(agent)
	if err != nil {
		r.log("nodes: %s: its session's machine cannot be read, so its account is chosen as this machine's: %v", agent, err)
		return ""
	}
	r.mu.Lock()
	heard := len(r.beats) > 0
	r.mu.Unlock()
	if node == "" && heard && r.Placer != nil { // with no runner heard from, every session opens here
		node = r.Placer.Next(agent)
	}
	if node == r.Self {
		return ""
	}
	return node
}

// Online is whether node is the master or has sent a heartbeat within OfflineAfter.
func (r *Registry) Online(node string) bool {
	if node == r.Self {
		return true
	}
	_, at, ok := r.Heard(node)
	return ok && r.Now().Sub(at) <= OfflineAfter
}

// Gone is whether node has been offline for OfflineAfter: not heard from for that long, counted from this master's start when it has
// heard nothing from it since. The master's own machine is never gone.
func (r *Registry) Gone(node string) bool {
	if node == r.Self {
		return false
	}
	_, at, ok := r.Heard(node)
	if !ok {
		at = r.started
	}
	return r.Now().Sub(at) > OfflineAfter
}

// SetOff is why a machine set to Off takes no new session.
const SetOff = "it is set to Off"

// IsOn is whether node's switch is On. The master's own machine with no row yet is On.
func (r *Registry) IsOn(node string) (bool, error) {
	var on bool
	err := r.DB.QueryRowContext(context.Background(), "SELECT working FROM nodes WHERE id = ?", node).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) && node == r.Self {
		return true, nil
	}
	return on, err
}

// Takes is "" when a new session may open on node now, else why not: its person set it to Off, or it is offline or on another Handline
// version than the master.
func (r *Registry) Takes(node string) string {
	on, err := r.IsOn(node)
	if err != nil && node == r.Self { // a failed read holds nothing
		return ""
	}
	if err != nil {
		return "it is not a machine of this master"
	}
	if node == r.Self {
		if !on {
			return SetOff
		}
		return ""
	}
	b, _, _ := r.Heard(node)
	switch {
	case !r.Online(node):
		return "it is offline"
	case b.Version == "":
		return "it has not sent its heartbeat yet"
	case r.Version != "" && b.Version != r.Version && b.BuildRefused != "":
		return fmt.Sprintf("it runs Handline %s, not the master's %s, and refused the master's build: %s", short(b.Version), short(r.Version), b.BuildRefused)
	case r.Version != "" && b.Version != r.Version && r.offer(node, b) != nil:
		return fmt.Sprintf("it runs Handline %s, not the master's %s: it is starting again on the master's build", short(b.Version), short(r.Version))
	case r.Version != "" && b.Version != r.Version:
		return fmt.Sprintf("it runs Handline %s, not the master's %s: update to take work", short(b.Version), short(r.Version))
	case !on:
		return SetOff
	}
	return ""
}

func short(sha string) string {
	if len(sha) > 9 {
		return sha[:9]
	}
	if sha == "" {
		return "?"
	}
	return sha
}

// heartbeat is node.heartbeat: the newest beat is kept, in memory and as the node row's last_seen. The answer names the sessions the
// runner holds that the master no longer places there (it reclaimed them, or opened the agent elsewhere): the runner puts what they
// left on a rescue branch and stops them.
func (r *Registry) heartbeat(c *rpc.Conn, p map[string]any) (any, error) {
	node := r.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.heartbeat is a runner's own call, on its link", "node", "")
	}
	leave, err := r.enter()
	if err != nil {
		return nil, err
	}
	defer leave()
	raw, err := json.Marshal(p)
	var b runner.Beat
	if err != nil || json.Unmarshal(raw, &b) != nil {
		return nil, rpc.BadRequestError("the heartbeat is a runner's beat", "beat", rpc.InvalidParams)
	}
	now := r.Now()
	accounts := r.boardAccounts(node, b)
	r.mu.Lock()
	before, had := r.beats[node]
	r.beats[node] = heard{beat: b, at: now, accounts: accounts}
	opening := map[string]bool{}
	for a := range r.opening[node] {
		opening[a] = true
	}
	r.mu.Unlock()
	var addr, fp any
	if b.Door != nil {
		addr, fp = b.Door.Addr, b.Door.FP
	}
	if _, err := r.DB.Exec("UPDATE nodes SET last_seen = ?, door = ?, door_fp = ? WHERE id = ?", now.Unix(), addr, fp, node); err != nil {
		return nil, err
	}
	for _, a := range b.Accounts {
		if board := accounts[a.Name]; board != "" && a.Reading != nil && r.Reading != nil {
			r.Reading(board, *a.Reading)
		}
	}
	if !had || before.beat.Battery != b.Battery {
		if err := r.battery(node, b.Battery); err != nil {
			return nil, err
		}
	}
	placed := map[string]string{}
	rs, err := r.DB.Query("SELECT agent, handle FROM node_sessions WHERE node = ?", node)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var a, h string
		if rs.Scan(&a, &h) == nil {
			placed[a] = h
		}
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return nil, err
	}
	stop := []string{}
	for _, s := range b.Sessions {
		if placed[s.Agent] != s.Handle && !opening[s.Agent] {
			stop = append(stop, s.Agent)
		}
	}
	reply := map[string]any{"stop": stop}
	if b.Origins != nil {
		if err := team.KeepOrigins(r.DB, node, team.Lent, b.Origins); err != nil {
			r.log("nodes: %s: its folders' origins not kept: %v", node, err)
		}
	}
	if folders, err := team.FoldersOn(r.DB, node, team.Lent); err != nil {
		r.log("nodes: %s: its folders not read: %v", node, err)
	} else {
		reply["folders"] = folders
	}
	r.updMu.Lock() // an Update's timeout sees this answer's hand-over whole, or none of it
	defer r.updMu.Unlock()
	if b.Version == r.Version {
		r.mu.Lock()
		delete(r.updates, node)
		r.mu.Unlock()
	} else if offer := r.offer(node, b); offer != nil {
		reply["build"] = offer
	}
	u, appHanded := r.appUpdate(node, b)
	if u != nil {
		reply["app_update"] = u
	}
	if owner, err := r.ownerNode(node); err != nil {
		return nil, err
	} else if owner { // only the owner's machines can be made the master, so only they look for one
		if reply["doors"], err = Doors(r.DB); err != nil {
			return nil, err
		}
	}
	if reply["build"] != nil || appHanded {
		r.handOver(node)
	}
	return reply, nil
}

// ownerNode is whether node is a machine of the owner.
func (r *Registry) ownerNode(node string) (bool, error) {
	var role string
	err := r.DB.QueryRow("SELECT p.role FROM nodes n JOIN people p ON p.id = n.person WHERE n.id = ?", node).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return role == "owner", err
}

// Doors is the owner's machines that have a door, in the order they joined (the master's own first): where a runner looks for the
// master once the one it knew is gone, and whom a master asks at its start whether one outranks it.
func Doors(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]runner.NodeDoor, error) {
	rs, err := q.Query(`SELECT n.id, n.door, COALESCE(n.door_fp, '') FROM nodes n JOIN people p ON p.id = n.person
		WHERE p.role = 'owner' AND n.door IS NOT NULL AND n.door != '' ORDER BY n.joined_at, n.id`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []runner.NodeDoor{}
	for rs.Next() {
		var d runner.NodeDoor
		if err := rs.Scan(&d.Node, &d.Addr, &d.FP); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rs.Err()
}

// Reclaimed is a session the sweep took back from a runner: the task it was on and the comment that task was given.
type Reclaimed struct {
	Agent, Node string
	Task        int64
	Comment     string
}

// Sweep takes back the sessions of each runner offline past reclaimS (Reclaim).
func (r *Registry) Sweep(reclaimS int64) ([]Reclaimed, error) {
	now := r.Now()
	type gone struct {
		node string
		why  string
	}
	var todo []gone
	rs, err := r.DB.Query("SELECT DISTINCT node FROM node_sessions")
	if err != nil {
		return nil, err
	}
	var held []string
	for rs.Next() {
		var n string
		if rs.Scan(&n) == nil {
			held = append(held, n)
		}
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return nil, err
	}
	for _, n := range held {
		_, at, ok := r.Heard(n)
		if !ok {
			at = r.started // heard of since this master started, or offline from then
		}
		if off := now.Sub(at) - OfflineAfter; off >= time.Duration(reclaimS)*time.Second {
			todo = append(todo, gone{n, fmt.Sprintf("offline since %s", at.Add(OfflineAfter).Format("15:04"))})
		}
	}
	var out []Reclaimed
	for _, g := range todo {
		got, err := r.Reclaim(g.node, g.why)
		out = append(out, got...)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// Reclaim takes back node's sessions, why it was: each leaves node_sessions, so its terminal reads gone and the lifecycle starts its
// agent again by the usual placement; it is not resumed (its conversation is on that machine), and the task it was on is given a comment
// naming the commit last pushed on its branch.
func (r *Registry) Reclaim(node, why string) ([]Reclaimed, error) { return r.reclaim(node, why, nil) }

// ReclaimOf takes back node's sessions of agents (their keys) as Reclaim does, why it was: a workspace moved off node while it was offline.
func (r *Registry) ReclaimOf(node, why string, agents []string) ([]Reclaimed, error) {
	if len(agents) == 0 {
		return nil, nil
	}
	return r.reclaim(node, why, agents)
}

// reclaim takes back node's sessions of only (keys), all of them for nil.
func (r *Registry) reclaim(node, why string, only []string) ([]Reclaimed, error) {
	b, _, _ := r.Heard(node)
	last := map[string]runner.BeatSession{}
	for _, s := range b.Sessions {
		last[s.Agent] = s
	}
	var out []Reclaimed
	for _, a := range r.agentsOn(node) {
		key := a
		if r.local != nil {
			key = r.local().AgentCaller(a).Key
		}
		if only != nil && !slices.Contains(only, key) {
			continue
		}
		rec := Reclaimed{Agent: key, Node: node, Comment: reclaimComment(r.nodeName(node), why, r.startsOn(key, node), last[a])}
		if err := r.takeBack(a, node, &rec); err != nil {
			return out, fmt.Errorf("reclaim %s from %s: %w", a, node, err)
		}
		r.forget(a)
		r.log("nodes: %s: %s taken back (%s)", node, a, why)
		out = append(out, rec)
	}
	return out, nil
}

// takeBack drops agent's session on node and gives its task rec's comment, in one transaction.
func (r *Registry) takeBack(agent, node string, rec *Reclaimed) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM node_sessions WHERE agent = ? AND node = ?", agent, node); err != nil {
		return err
	}
	if err := db.ForgetResume(tx, rec.Agent); err != nil {
		return err
	}
	if rec.Task, err = db.DoingTask(tx, rec.Agent); err != nil {
		return err
	}
	if rec.Task != 0 {
		if _, err := db.AddComment(tx, rec.Task, "daemon", rec.Comment); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Registry) nodeName(node string) string {
	if name, err := db.NodeName(r.DB, node, sysres.MachineName()); err == nil && name != "" {
		return name
	}
	return node
}

// startsOn is where agent's next session starts once taken back from node: "" when on node again (its workspace's machine), else that
// machine's name; the master's for a workspace kept on none.
func (r *Registry) startsOn(agent, node string) string {
	machine, err := r.machineOf(agent)
	switch {
	case err == nil && machine == node:
		return ""
	case machine == "":
		return r.nodeName(r.Self)
	}
	return r.nodeName(machine)
}

// reclaimComment is the comment a reclaimed session's task is given: where it starts again (on, "" for the machine it was taken from).
func reclaimComment(machine, why, on string, s runner.BeatSession) string {
	var at string
	switch {
	case s.Branch == "":
		at = "No branch of it was pushed from there."
	case s.Pushed == "":
		at = fmt.Sprintf("Nothing on %s was pushed from there yet.", s.Branch)
	default:
		at = fmt.Sprintf("The last commit pushed from there is %s on %s; the work goes on from it.", short(s.Pushed), s.Branch)
	}
	again := fmt.Sprintf("it starts again there when %s is back.", machine)
	if on != "" {
		again = fmt.Sprintf("it starts again on %s when that machine can take it.", on)
	}
	return strings.Join([]string{fmt.Sprintf("Taken back from %s (%s); %s", machine, why, again), at}, " ")
}

// accountHere is the board's account for account, an account folder on node, as node's newest heartbeat names it, "" when it has none
// (another person's own account); named is false when that heartbeat names no such folder, whose usage then waits for the next one:
// under the folder's own name it could land on another email's account.
func (r *Registry) accountHere(node, account string) (board string, named bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.beats[node]
	for _, a := range h.beat.Accounts {
		if a.Name == account {
			return h.accounts[account], true
		}
	}
	return "", false
}

// batteryMark, with a node id after it, is the cursor kept while the battery switch has that machine Off.
const batteryMark = "battery_off:"

// battery is the battery switch, when it is on: node gone on battery is switched Off from On, and back On once plugged in, unless its
// person switched it meanwhile. That the switch set it is kept on the board (the battery_off:<node> cursor), so a restart keeps it.
func (r *Registry) battery(node string, on bool) error {
	if r.BatterySwitch == nil || !r.BatterySwitch() {
		return nil
	}
	mark := batteryMark + node
	from, to := 1, 0
	if !on {
		switched, err := db.Cursor(r.DB, mark)
		if err != nil || switched == 0 {
			return err
		}
		from, to = 0, 1
	}
	res, err := r.DB.ExecContext(context.Background(), "UPDATE nodes SET working = ? WHERE id = ? AND working = ? AND device IS NOT NULL", to, node, from)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	switch {
	case on && n > 0:
		err = db.SetCursor(r.DB, mark, r.Now().Unix())
	case !on:
		err = db.ClearCursor(r.DB, mark)
	}
	if n > 0 {
		r.log("nodes: %s: on %s, so switched %s", node, map[bool]string{true: "battery", false: "power"}[on], map[int]string{0: "Off", 1: "On"}[to])
		if r.BatterySwitched != nil {
			r.BatterySwitched(to == 1)
		}
	}
	return err
}

// PersonSwitched is told that node's person switched it: the battery switch no longer puts it back On when plugged in.
func (r *Registry) PersonSwitched(node string) error { return db.ClearCursor(r.DB, batteryMark+node) }

// SilentAfter is how long a runner may be away (no link) before it reads silent: a master that just started, a runner asleep a moment or
// one taking the master's new build comes back first.
const SilentAfter = 2 * time.Minute

// WaitFor is why a wake waits for node before it starts a closed agent whose terminal is there, "" when node can start it now or is this
// machine: its person switched it Off, it is offline, none of the agent's accounts can start there, or it takes no session now.
func (r *Registry) WaitFor(agent, node string) string {
	if node == "" || node == r.Self {
		return ""
	}
	on, err := r.IsOn(node)
	switch {
	case err != nil:
		return "it is not a machine of this master"
	case !on:
		return SetOff
	case !r.IsLinked(node):
		return "it is offline"
	}
	if why := r.AccountsWhy(agent, node); why != "" {
		return why
	}
	return r.Takes(node)
}

// Away is the machine agent's session is on while that machine is offline, and since when (its last heartbeat and OfflineAfter, or this
// master's start and OfflineAfter when it has heard none since, as Sweep counts); "" while the session is on this machine, on one online,
// or nowhere.
func (r *Registry) Away(agent string) (machine string, since time.Time) {
	node, err := r.sessionNode(agent)
	if err != nil || node == "" || node == r.Self || r.Online(node) {
		return "", time.Time{}
	}
	_, at, ok := r.Heard(node)
	if !ok {
		at = r.started
	}
	if r.Now().Before(at.Add(OfflineAfter)) { // a master that just started has not heard its runners yet
		return "", time.Time{}
	}
	return r.nodeName(node), at.Add(OfflineAfter)
}

// AwayWords is why agent's work cannot go on while a machine cannot run it, in that machine's words: its session's machine offline
// ("MacBook Air is offline since 00:54", Away), or its next session's machine that cannot take it (Placer.Held); "" when neither.
func (r *Registry) AwayWords(agent string) string {
	if machine, since := r.Away(agent); machine != "" {
		return machine + " is offline since " + since.Local().Format("15:04")
	}
	if r.Placer != nil {
		return pause.MachineWhy(r.Placer.Held(agent))
	}
	return ""
}

// Silent is whether node has been silent, not online or not linked, for SilentAfter at least, and since when (its last heartbeat, or this
// master's start when it has heard none since): a master that just started, or a runner asleep a moment, comes back first. This machine
// never is.
func (r *Registry) Silent(node string) (since time.Time, silent bool) {
	if node == "" || node == r.Self || (r.Online(node) && r.IsLinked(node)) {
		return time.Time{}, false
	}
	_, at, ok := r.Heard(node)
	if !ok || at.Before(r.started) {
		at = r.started
	}
	return at, r.Now().Sub(at) >= SilentAfter
}

// NodeName is the name a person gave node ("" is this machine), its id when it has none.
func (r *Registry) NodeName(node string) string {
	if node == "" {
		node = r.Self
	}
	return r.nodeName(node)
}
