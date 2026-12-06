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
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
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

// NoLogin is why no agent starts on a runner whose heartbeat names no Claude login: the words the app shows.
const NoLogin = "no Claude login on this Mac"

// AccountsWhy is why none of agent's accounts can start on node (StartsOn), "" when one can.
func (r *Registry) AccountsWhy(agent, node string) string {
	if r.StartsOn == nil || r.StartsOn(agent, node) {
		return ""
	}
	r.mu.Lock()
	h, heard := r.beats[node]
	r.mu.Unlock()
	if heard && len(h.beat.Accounts) == 0 {
		return NoLogin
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
	r.updMu.Lock() // an Update's timeout sees this answer's hand-over whole, or none of it
	defer r.updMu.Unlock()
	if b.Version == r.Version {
		r.mu.Lock()
		delete(r.updates, node)
		r.mu.Unlock()
	} else if offer := r.offer(node, b); offer != nil {
		reply["build"] = offer
	}
	if u := r.appUpdate(node, b); u != nil {
		reply["app_update"] = u
	}
	if c := r.appChannel(node, b.App); c != nil {
		reply["app_channel"] = c
	}
	if owner, err := r.ownerNode(node); err != nil {
		return nil, err
	} else if owner { // only the owner's machines can be made the master, so only they look for one
		if reply["doors"], err = Doors(r.DB); err != nil {
			return nil, err
		}
	}
	if reply["build"] != nil || reply["app_update"] != nil {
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
func (r *Registry) Reclaim(node, why string) ([]Reclaimed, error) {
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
		rec := Reclaimed{Agent: key, Node: node, Comment: reclaimComment(r.nodeName(node), why, last[a])}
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
	var name string
	if r.DB.QueryRow("SELECT name FROM nodes WHERE id = ?", node).Scan(&name) != nil {
		return node
	}
	return name
}

// reclaimComment is the comment a reclaimed session's task is given.
func reclaimComment(machine, why string, s runner.BeatSession) string {
	var at string
	switch {
	case s.Branch == "":
		at = "No branch of it was pushed from there."
	case s.Pushed == "":
		at = fmt.Sprintf("Nothing on %s was pushed from there yet.", s.Branch)
	default:
		at = fmt.Sprintf("The last commit pushed from there is %s on %s; the work goes on from it.", short(s.Pushed), s.Branch)
	}
	return strings.Join([]string{fmt.Sprintf("Taken back from %s (%s), to start on another machine.", machine, why), at}, " ")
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

// OffMachine is the name of the machine agent's open session runs on (this one when no runner holds it) when its person switched it Off
// and its workspace's machine can take its next session (placement says so), so the session can go on there; "" otherwise.
func (r *Registry) OffMachine(agent string) string {
	var off int
	if r.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM nodes WHERE working = 0").Scan(&off) != nil || off == 0 {
		return "" // the common case, read once: every machine On
	}
	node, err := r.runsOn(agent)
	if err != nil {
		return ""
	}
	if on, err := r.IsOn(node); err != nil || on {
		return ""
	}
	var name string
	var others int
	if r.DB.QueryRowContext(context.Background(), "SELECT (SELECT name FROM nodes WHERE id = ?), (SELECT COUNT(*) FROM nodes WHERE working = 1 AND id != ?)",
		node, node).Scan(&name, &others) != nil || others == 0 {
		return ""
	}
	if r.Placer != nil && !r.Placer.CanStart(agent) {
		return ""
	}
	return name
}

// runsOn is the machine agent's session runs on: the runner whose node_sessions row names it (by name or key), else this one.
func (r *Registry) runsOn(agent string) (string, error) {
	rs, err := r.DB.QueryContext(context.Background(), "SELECT agent, node FROM node_sessions")
	if err != nil {
		return "", err
	}
	defer rs.Close()
	for rs.Next() {
		var a, node string
		if rs.Scan(&a, &node) == nil && (a == agent || r.local != nil && r.local().AgentCaller(a).Key == agent) {
			return node, nil
		}
	}
	return r.Self, rs.Err()
}

// LeaveAfter is how long a closed agent's runner may be away (no link) before a wake starts the agent elsewhere: a master that just
// started, a runner asleep a moment or one taking the master's new build comes back with the agent's conversation.
const LeaveAfter = 2 * time.Minute

// LeaveFor is why a wake should start a closed agent elsewhere than node now, "" when not (yet), and for this machine. Its person switched
// it Off, or none of the agent's accounts can start there, at once; a runner with no link, only once it has been away past
// LeaveAfter. Wait is whether node cannot start it now though it is not left yet.
func (r *Registry) LeaveFor(agent, node string) (why string, wait bool) {
	if node == "" || node == r.Self {
		return "", false
	}
	on, err := r.IsOn(node)
	if err != nil {
		return "it is not a machine of this master", false
	}
	if !on {
		return SetOff, false
	}
	if !r.IsLinked(node) {
		_, at, ok := r.Heard(node)
		if !ok || at.Before(r.started) {
			at = r.started
		}
		if r.Now().Sub(at) < LeaveAfter {
			return "", true
		}
		return "it is offline", false
	}
	if why := r.AccountsWhy(agent, node); why != "" {
		return why, false
	}
	if why := r.Takes(node); why != "" {
		return why, false
	}
	return "", false
}

// Silent is whether node has been silent, not online or not linked, for LeaveAfter at least, and since when (its last heartbeat, or this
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
	return at, r.Now().Sub(at) >= LeaveAfter
}

// Release drops agent's session on node from the master's records, as a reclaim does, why it was: the agent starts again where placement
// puts it, not resumed (its conversation is on that machine).
func (r *Registry) Release(agent, node, why string) error {
	_ = r.Flush(agent) // its note, while the runner can still send it
	b, _, _ := r.Heard(node)
	var last runner.BeatSession
	for _, s := range b.Sessions {
		if s.Agent == agent {
			last = s
		}
	}
	rec := Reclaimed{Agent: agent, Node: node, Comment: reclaimComment(r.nodeName(node), why, last)}
	if err := r.takeBack(agent, node, &rec); err != nil {
		return fmt.Errorf("release %s from %s: %w", agent, node, err)
	}
	r.forget(agent)
	r.log("nodes: %s: %s released (%s)", node, agent, why)
	return nil
}

// NodeName is the name a person gave node ("" is this machine), its id when it has none.
func (r *Registry) NodeName(node string) string {
	if node == "" {
		node = r.Self
	}
	return r.nodeName(node)
}
