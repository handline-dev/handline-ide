package nodes

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
)

// A runner's heartbeat (runner.Beat, docs/several-machines.md section 1 item 4): a runner the master has not heard from for
// OfflineAfter is down (State). Its sessions stay its own however long it is away: they are taken back only when a person moves their
// workspace off it, or revokes it.
const OfflineAfter = 60 * time.Second

// heard is a runner's newest heartbeat and when it came, with the board's account for each of its account folders, by folder: its name,
// and the key its row had then, as a name may since be another account's (live).
type heard struct {
	beat     runner.Beat
	at       time.Time
	eventID  int64 // newest board event committed before this heartbeat was handled
	accounts map[string]string
	keys     map[string]string
}

func cliFactsDiffer(before, after runner.Beat) bool {
	if !maps.Equal(before.Has.CLIVersions, after.Has.CLIVersions) || !maps.Equal(before.Has.CLIUpdates, after.Has.CLIUpdates) || !maps.Equal(before.Has.CLIInstalls, after.Has.CLIInstalls) {
		return true
	}
	return !slices.EqualFunc(before.Accounts, after.Accounts, func(a, b runner.BeatAccount) bool {
		return a.Name == b.Name && a.Vendor == b.Vendor && a.LoginFailed == b.LoginFailed && slices.Equal(a.Models, b.Models)
	})
}

// removedKey is, in heard.keys, the key of a folder whose account was removed: no row has it.
const removedKey = "removed"

// live is h's accounts without those removed since, now being the board's account keys by name; nil before a first heartbeat.
func (h heard) live(now map[string]string) map[string]string {
	if h.accounts == nil {
		return nil
	}
	out := make(map[string]string, len(h.accounts))
	for folder, acct := range h.accounts {
		if now[acct] == h.keys[folder] {
			out[folder] = acct
		}
	}
	return out
}

// accountKeys is the key of each account of the board, by name.
func (r *Registry) accountKeys() map[string]string {
	keys, err := team.AccountKeys(r.DB)
	if err != nil {
		r.log("nodes: the accounts cannot be read, so no runner's count: %v", err)
	}
	return keys
}

// Heard is node's newest heartbeat and when it came; ok false when none came since this master started. The master's own is made now (Own).
func (r *Registry) Heard(node string) (b runner.Beat, at time.Time, ok bool) {
	if node == r.Self {
		if r.Own == nil {
			return b, at, false
		}
		return r.Own(), r.Now(), true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.beats[node]
	return h.beat, h.at, ok
}

// HeardNodes is every runner heard from since this master started, and the master itself, sorted.
func (r *Registry) HeardNodes() []string {
	r.mu.Lock()
	out := []string{r.Self}
	for node := range r.beats {
		if node != r.Self {
			out = append(out, node)
		}
	}
	r.mu.Unlock()
	slices.Sort(out)
	return out
}

// LoadOn is node's load and sessions as its newest heartbeat says, the rest of which the master's own leaves out (OwnLoad).
func (r *Registry) LoadOn(node string) runner.Beat {
	if node == r.Self && r.OwnLoad != nil {
		return r.OwnLoad()
	}
	b, _, _ := r.Heard(node)
	return b
}

// Hear keeps b as node's newest heartbeat, heard at at over a link: a test's runner, which has none of its own, reads linked (with no
// link to call it over).
func (r *Registry) Hear(node string, b runner.Beat, at time.Time) {
	eventID := r.beatEventID()
	h := r.boardAccounts(node, b)
	h.at = at
	h.eventID = eventID
	r.mu.Lock()
	if _, ok := r.links[node]; !ok {
		r.links[node] = nil
	}
	r.keep(node, h)
	r.mu.Unlock()
	r.keepAuthor(node, b.Author)
}

func (r *Registry) beatEventID() int64 {
	id, err := db.NewestEventID(r.DB)
	if err != nil {
		r.log("nodes: cannot order heartbeat after board events: %v", err)
	}
	return id
}

// LoginRecovered reports whether a heartbeat handled after the failed turn confirms its folder's login.
func (r *Registry) LoginRecovered(node, acct, folder string, failureID int64) bool {
	const failed = false
	return r.loginReported(node, acct, folder, failureID, failed)
}

// AccountLoginFailed reports the refused login of the folder that the session uses.
func (r *Registry) AccountLoginFailed(node, acct, folder string, failureID int64) bool {
	const failed = true
	return folder != "" && r.loginReported(node, acct, folder, failureID, failed)
}

func (r *Registry) loginReported(node, acct, folder string, failureID int64, failed bool) bool {
	r.mu.Lock()
	heartbeat := r.beats[node]
	r.mu.Unlock()
	if heartbeat.beat.Wire < runner.WireLoginRecovery || heartbeat.eventID < failureID {
		return false
	}
	accounts := heartbeat.live(r.accountKeys())
	for _, login := range heartbeat.beat.Accounts {
		if (folder == "" || login.Name == folder) && accounts[login.Name] == acct && login.LoginFailed == failed {
			return true
		}
	}
	return false
}

// keepFolderReads keeps what b says of its folders: what each is cloned from, and how many of its branches are only there.
func (r *Registry) keepFolderReads(c *rpc.Conn, node string, b runner.Beat) error {
	return r.onCurrentLink(c, node, func(q db.Q) error {
		if b.Origins != nil {
			if err := team.KeepOrigins(q, node, b.Origins); err != nil {
				return err
			}
		}
		if b.Unpushed != nil {
			return team.KeepUnpushed(q, node, b.Unpushed)
		}
		return nil
	})
}

func (r *Registry) onCurrentLink(c *rpc.Conn, node string, write func(db.Q) error) error {
	tx, err := r.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	r.mu.Lock()
	current := r.links[node] == c.Root()
	r.mu.Unlock()
	if !current {
		return rpc.Refused("node.heartbeat is a runner's own call, on its link", "node", "")
	}
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// keep makes now node's newest heartbeat, and adds its CPU to node's hour and its minute (Devices) when it carries a reading; r.mu is held.
func (r *Registry) keep(node string, now heard) {
	r.beats[node] = now
	b, at := now.beat, now.at
	// A quitting app leaves its version in app.json but clears its channel.
	if b.App != nil && b.App.Channel != "" && r.AppReported != nil {
		r.AppReported(node, b.App.Version, b.App.Update)
	}
	if b.Load.CPU != nil {
		r.measured(node, at.Unix(), *b.Load.CPU, b.Load.Cores)
	}
}

// Measured keeps pct, the share busy of node, a machine of cores cores, read at at (epoch seconds): what its hour and its minutes
// (Devices) are made of. The master's own comes with each sample of its processes, a runner's with each heartbeat.
func (r *Registry) Measured(node string, at int64, pct float64, cores int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.measured(node, at, pct, cores)
}

// measured is Measured with r.mu held.
func (r *Registry) measured(node string, at int64, pct float64, cores int) {
	h := r.busy[node]
	if h == nil {
		h = &procload.Hour{}
		r.busy[node] = h
	}
	h.Add(at, pct)
	r.Devices.Add(node, at, pct, cores)
}

// BusyHour is node's busy share over the hour before now (Measured); ok false when nothing was read in it.
func (r *Registry) BusyHour(node string, now time.Time) (float64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.busy[node]; h != nil {
		return h.Share(now.Unix())
	}
	return 0, false
}

// boardAccounts is b with, by account folder, the board's account for each one it names (AccountFor): an email is one account on every machine.
// A folder a login the master started made keeps the account it was made for, and its owner (loginOf); one logged in as an email the
// board has no account for gets one, kept for the person whose machine node is; where that person or an account cannot be found or made, it is left out. A folder named as in node's heartbeat before keeps its account,
// but one with no email (another vendor's than Claude), whose account may be gone and its name another's. A login left by an account
// removed is the account its email has on the board now, else none: no account is made for it, nor takes it by its name.
func (r *Registry) boardAccounts(node string, b runner.Beat) heard {
	r.mu.Lock()
	before := r.beats[node]
	r.mu.Unlock()
	was := map[string]string{}
	for _, a := range before.beat.Accounts {
		was[a.Name] = a.Email
	}
	var person string
	var id int64
	if err := r.DB.QueryRowContext(context.Background(), "SELECT p.id FROM nodes n JOIN people p ON p.id = n.person WHERE n.id = ? AND p.removed_at IS NULL", node).Scan(&id); err == nil {
		person = actor.Key(actor.Person, id)
	} else if !errors.Is(err, sql.ErrNoRows) {
		r.log("nodes: %s: whose machine it is cannot be read, so its new emails make no account: %v", node, err)
	}
	left, err := team.LogoutsLeft(r.DB, node)
	if err != nil {
		r.log("nodes: %s: the logins left there cannot be read: %v", node, err)
	}
	keys := r.accountKeys()
	out := heard{beat: b, accounts: make(map[string]string, len(b.Accounts)), keys: map[string]string{}}
	for _, a := range b.Accounts {
		had := ""
		if a.Email != "" && was[a.Name] == a.Email {
			had = before.accounts[a.Name]
		}
		waits := slices.Contains(left, a.Name) // to be logged out there
		gone := had != "" && keys[had] != before.keys[a.Name]
		if had != "" && !gone && !waits {
			out.accounts[a.Name], out.keys[a.Name] = had, before.keys[a.Name]
			continue
		}
		f := team.MachineFolder{Email: a.Email, Folder: a.Name, Vendor: a.Vendor}
		if !waits && !gone {
			f.Person, f.LoginOf = person, r.loginOf(node, person, a)
		}
		board := a.Name
		var err error
		if r.AccountFor != nil {
			board, err = r.AccountFor(f)
		}
		if err != nil {
			r.log("nodes: %s: no account for its folder %s: %v", node, a.Name, err)
		}
		switch {
		case board != "":
			key, err := paths.AccountKeyIn(r.DB, board)
			if err != nil {
				r.log("nodes: %s: the account of its folder %s cannot be read: %v", node, a.Name, err)
				continue
			}
			out.accounts[a.Name], out.keys[a.Name] = board, key
			if waits {
				if err := team.LoggedOutThere(r.DB, node, a.Name); err != nil {
					r.log("nodes: %s: its folder %s: %v", node, a.Name, err)
				}
			}
		case waits || gone: // kept as a removed account's while heartbeats name it, so none of them makes an account for it
			out.accounts[a.Name], out.keys[a.Name] = a.Name, removedKey
		}
	}
	return out
}

// loginOf is the board account a login the master started on node made folder a for, "" for none. The runner marks such a folder
// (BeatAccount.MasterLogin), and the master knows the login when it began it since it started, or the account is kept for the machine's
// person: a folder of the right name alone, which any machine can make, claims no one's account. A folder of another vendor than Claude
// has no email to tell whose login it holds: it is the account's whose login folder there it is (team.LoginFolder).
func (r *Registry) loginOf(node, person string, a runner.BeatAccount) string {
	if a.Vendor != "" {
		acct, err := team.AccountOfLoginFolder(r.DB, node, a.Name)
		if err != nil {
			r.log("nodes: %s: the account its folder %s was logged in for cannot be read: %v", node, a.Name, err)
		}
		return acct
	}
	if !a.MasterLogin {
		return ""
	}
	r.mu.Lock()
	began := r.logins[node+"/"+a.Name]
	r.mu.Unlock()
	if began {
		return a.Name
	}
	if person == "" {
		return ""
	}
	kept, err := team.KeptFor(r.DB, a.Name, person)
	if err != nil {
		r.log("nodes: %s: whose account %s is cannot be read: %v", node, a.Name, err)
	}
	if !kept {
		return ""
	}
	return a.Name
}

// Accounts is, by board account, the config dir of each account logged in on node (its login not refused), in the master's home's terms (a launch built here
// makes its paths node's): what an agent there starts on (lifecycle.DevicesPort). Two folders logged in as one email give one account.
// nil while node has sent no heartbeat since this master started.
func (r *Registry) Accounts(node string) map[string]string {
	r.mu.Lock()
	h := r.beats[node]
	r.mu.Unlock()
	if h.accounts == nil { // its hello alone, or nothing yet
		return nil
	}
	accounts := h.live(r.accountKeys())
	out := map[string]string{}
	for _, a := range h.beat.Accounts {
		if board := accounts[a.Name]; board != "" && !a.LoginFailed && a.Dir != "" && filepath.IsLocal(a.Dir) && out[board] == "" {
			out[board] = filepath.Join(r.Home, a.Dir)
		}
	}
	return out
}

// Models is, by board account, every model that account can run on node, as its newest heartbeat names them; an account whose list
// it did not read is left out.
func (r *Registry) Models(node string) map[string][]string {
	r.mu.Lock()
	h := r.beats[node]
	r.mu.Unlock()
	if h.accounts == nil {
		return nil
	}
	accounts := h.live(r.accountKeys())
	out := map[string][]string{}
	for _, a := range h.beat.Accounts {
		if board := accounts[a.Name]; board != "" && !a.LoginFailed && out[board] == nil {
			out[board] = a.Models
		}
	}
	return out
}

// loginsMoved tells LoginMoved each board account logged in on a runner in only one of before and now (Accounts).
func (r *Registry) loginsMoved(before, now map[string]string) {
	if r.LoginMoved == nil {
		return
	}
	for a := range before {
		if now[a] == "" {
			r.LoginMoved(a)
		}
	}
	for a := range now {
		if before[a] == "" {
			r.LoginMoved(a)
		}
	}
}

// Why is why an agent cannot start on a machine: Text in words said of the machine, Kind what the app pairs with its fix, Vendor whose
// login or CLI it is about, and Account the account it is about, with what keeps the agent off it in Cause (team.AccountOff) and Detail, and
// Workspace the one whose rule does. The zero Why stops nothing.
type Why struct{ Kind, Text, Vendor, Account, Cause, Workspace, Detail, Model, Old string }

// The kinds of Why the registry gives.
const (
	WhyLogin   = "login"   // no login of the agent's vendor there, or each one refused
	WhyAccount = "account" // logged in there, but on no account the agent may start on now (paused, another person's, its workspace's rule)
	WhyVersion = "version"
)

// AccountsWhy is why none of agent's accounts can start on node (StartsOn), an agent of vendor; the zero Why when one can. b and heard are
// node's newest heartbeat (Heard).
func (r *Registry) AccountsWhy(agent, vendor, node string, b runner.Beat, heard bool) Why {
	where := node
	if node == r.Self { // StartsOn's name for this machine
		where = ""
	}
	if r.StartsOn == nil {
		return Why{}
	}
	ok, off := r.StartsOn(agent, where)
	if ok {
		return Why{}
	}
	vendor = cmp.Or(vendor, team.DefaultVendor)
	title := strings.ToUpper(vendor[:1]) + vendor[1:]
	login := Why{Kind: WhyLogin, Text: "no " + title + " login", Vendor: vendor}
	for _, a := range b.Accounts {
		switch {
		case cmp.Or(a.Vendor, team.DefaultVendor) != vendor:
		case a.LoginFailed:
			login.Text = title + " login refused"
		default:
			login.Text = ""
		}
		if login.Text == "" {
			break
		}
	}
	if !heard || login.Text == "" {
		return Why{Kind: WhyAccount, Text: "none of its accounts can start there", Account: off.Account, Cause: off.Cause, Detail: off.Why, Model: off.Model}
	}
	return login
}

// LoggedIn is, by board account, the runners whose newest heartbeat names it logged in (its login not refused), by node id.
func (r *Registry) LoggedIn() map[string][]string {
	keys := r.accountKeys()
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string][]string{}
	for node, h := range r.beats {
		accounts := h.live(keys)
		for _, a := range h.beat.Accounts {
			if board := accounts[a.Name]; board != "" && !a.LoginFailed && !slices.Contains(out[board], node) {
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
	node, err := r.SessionNode(agent)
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

// State is whether a machine is up: Up once heard since this master started and while it was last heard within OfflineAfter (its
// heartbeat, its hello, or its link's end, so a runner restarting comes back before it reads down); when down, Since is when it was last
// heard, this master's start when it has heard nothing of it since, and Why is offline, not linked once its link ended, or not heard. A
// reader that must not act on a master that just started, whose runners have yet to dial it, asks Away. The master's own machine is
// always up. A call over its link needs the link itself as well (Takes).
type State struct {
	Up    bool
	Since time.Time
	Why   string
}

// The Why of a machine that is down.
const (
	DownOffline   = "offline"
	DownNotLinked = "not linked"
	DownNotHeard  = "not heard since this main computer started"
)

// State is node's State now: the one answer to whether a machine is up.
func (r *Registry) State(node string) State {
	if node == "" || node == r.Self {
		return State{Up: true}
	}
	r.mu.Lock()
	h, heard := r.beats[node]
	_, linked := r.links[node]
	lost := r.lost[node]
	r.mu.Unlock()
	last := h.at
	if !heard {
		last = r.started
	}
	if !linked && lost.After(last) {
		last = lost
	}
	if heard && r.Now().Sub(last) <= OfflineAfter {
		return State{Up: true}
	}
	why := DownOffline
	switch {
	case !heard:
		why = DownNotHeard
	case !linked:
		why = DownNotLinked
	}
	return State{Since: last, Why: why}
}

// DownFor is how long s has been down at now: 0 while up.
func (s State) DownFor(now time.Time) time.Duration {
	if s.Up {
		return 0
	}
	return now.Sub(s.Since)
}

// Away is whether s is down at now as a machine that is gone, not one a master that just started has yet to hear: a machine not heard
// since this master started is away once that start is OfflineAfter old.
func (s State) Away(now time.Time) bool {
	return !s.Up && (s.Why != DownNotHeard || s.DownFor(now) > OfflineAfter)
}

// Takes is none when a new session may open on node now, else the reason not: it is down or its link is not back yet
// (hold.DeviceOffline), or its Handline is too old or too new for the master's (hold.DeviceUnfit, VersionWhy).
// The one answer to whether a machine can take a session, whatever the agent: placement adds the agent's accounts, its CLI and the
// machine's load.
func (r *Registry) Takes(node string) hold.Reason {
	device := func(kind hold.Kind, cause string) hold.Reason {
		return hold.Reason{Kind: kind, Device: node, Name: r.nodeName(node), Cause: cause}
	}
	if node == r.Self {
		return hold.Reason{}
	}
	if known, err := team.NodeKnown(r.DB, node); err != nil || !known {
		return device(hold.DeviceUnfit, "it is not a machine of this main computer")
	}
	b, _, _ := r.Heard(node)
	switch {
	case !r.State(node).Up || !r.IsLinked(node):
		return device(hold.DeviceOffline, r.unreachable(node))
	case b.Version == "":
		return device(hold.DeviceOffline, "it has not sent its heartbeat yet")
	}
	if why := r.VersionWhy(node); why != "" {
		reason := device(hold.DeviceUnfit, why)
		reason.Version = hold.VersionOlder
		if b.MinWire > runner.Wire {
			reason.Version = hold.VersionNewer
		}
		return reason
	}
	return hold.Reason{}
}

// NotAnswering is why a machine heard within OfflineAfter has no link: its heartbeat reached this master, but its Handline is not
// connected now, so it is not offline and only reopening Handline there brings it back.
const NotAnswering = "it is not answering: reopen Handline on it"

// unreachable is why node, which has no live link or has not been heard, takes nothing now: not answering while it was heard lately,
// else offline.
func (r *Registry) unreachable(node string) string {
	if r.State(node).Up {
		return NotAnswering
	}
	return "it is offline"
}

// VersionWhy is why node takes no session for the Handline its newest heartbeat names: one whose wire does not meet the master's
// (runner.Compatible); "" for any other version, on the master's own, and before a heartbeat.
func (r *Registry) VersionWhy(node string) string {
	if node == r.Self {
		return ""
	}
	b, _, _ := r.Heard(node)
	switch {
	case b.Version == "" || b.Version == r.Version || runner.Compatible(b.Wire, b.MinWire):
		return ""
	case b.MinWire > runner.Wire:
		return fmt.Sprintf("it runs Handline %s, too new for this main computer: update the main computer for it to take work", short(b.Version))
	case b.BuildRefused != "":
		return fmt.Sprintf("it runs Handline %s, too old for this main computer, and refused the main computer's build: %s", short(b.Version), b.BuildRefused)
	case r.offer(node, b) != nil && b.App.MayInstall():
		return fmt.Sprintf("it runs Handline %s, too old for this main computer: it starts again on the main computer's build once no agent turn runs there", short(b.Version))
	case r.appBehind(b) != "" && b.App.MayInstall():
		return fmt.Sprintf("it runs Handline %s, too old for this main computer: it updates by itself once no agent turn runs there", short(b.Version))
	}
	return fmt.Sprintf("it runs Handline %s, too old for this main computer: update it to take work", short(b.Version))
}

// WireWhy is why node cannot do what (a phrase: "log in another person's account") that needs wire, its call's runner.Wire*: its newest
// heartbeat names an older Wire. "" when it speaks wire, and on the master's own.
func (r *Registry) WireWhy(node string, wire int, what string) string {
	if node == r.Self {
		return ""
	}
	if b, _, _ := r.Heard(node); b.Wire >= wire {
		return ""
	}
	return fmt.Sprintf("%s runs a Handline too old to %s: update it first", r.nodeName(node), what)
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
	eventID := r.beatEventID()
	newest := r.boardAccounts(node, b)
	newest.at = now
	newest.eventID = eventID
	accounts := newest.live(r.accountKeys())
	loggedIn := r.Accounts(node)
	r.mu.Lock()
	if r.links[node] != c.Root() {
		r.mu.Unlock()
		return nil, rpc.Refused("node.heartbeat is a runner's own call, on its link", "node", "")
	}
	before := r.beats[node]
	r.keep(node, newest)
	opening := map[string]bool{}
	for a := range r.opening[node] {
		opening[a] = true
	}
	r.mu.Unlock()
	if r.afterBeatKeep != nil {
		r.afterBeatKeep(c)
	}
	var addr, fp, signer *string
	if b.Door != nil {
		addr, fp, signer = &b.Door.Addr, &b.Door.FP, &b.Door.Signer
	}
	if err := r.onCurrentLink(c, node, func(q db.Q) error { return db.KeepNodeBeat(q, node, now.Unix(), addr, fp, signer) }); err != nil {
		return nil, err
	}
	for _, a := range b.Accounts {
		if board := accounts[a.Name]; board != "" && a.Reading != nil && r.Reading != nil {
			r.Reading(board, *a.Reading, now)
		}
	}
	r.loginsMoved(loggedIn, r.Accounts(node))
	r.dropRemoved(node, b)
	if r.CLIVersions != nil {
		r.CLIVersions(node, b.Has.CLIVersions)
	}
	if r.CLIFactsChanged != nil && cliFactsDiffer(before.beat, b) {
		r.CLIFactsChanged(node)
	}
	if r.GitHubChanged != nil && !slices.Equal(before.beat.GitHub, b.GitHub) {
		r.GitHubChanged()
	}
	r.logOutLeft(node, retryLogout)
	if f := b.TakeOverFailed; f != nil && r.TakeOverFailed != nil {
		r.TakeOverFailed(node, f.Why, f.At)
	}
	placed := map[string]placedSession{}
	rs, err := r.DB.QueryContext(context.Background(), "SELECT agent, handle, session FROM node_sessions WHERE node = ?", node)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var a string
		var session placedSession
		if rs.Scan(&a, &session.handle, &session.session) == nil {
			placed[a] = session
		}
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return nil, err
	}
	stop := []string{}
	for _, s := range b.Sessions {
		if !placed[s.Agent].matches(s) && !opening[s.Agent] {
			stop = append(stop, s.Agent)
		}
	}
	again := r.noteWorks(c, node, b.Sessions)
	if r.CopiesChanged != nil && r.PullReach(node) != "" && !slices.Equal(commitsOf(before.beat), commitsOf(b)) {
		r.CopiesChanged() // after noteWorks: a re-read must find the work
	}
	meter := r.meterFolders(node, b, accounts)
	reply := map[string]any{"stop": stop, "meter": meter, "wire": runner.Wire, "min_wire": runner.MinWire, "rescue_held": r.noteRescues(c, node, b.Rescued),
		"cellular_limit": r.cellularLimit(node)}
	addWorkAgain(reply, again)
	r.sayReach(reply)
	if key, known := r.LoginOwnerOf(node); known {
		reply["login_owner"] = key
	}
	if asks := r.readAsks(meter, accounts); len(asks) > 0 {
		reply["read"] = asks
	}
	if name, _, err := db.Meta(r.DB, db.ClusterNameKey); err == nil && name != "" {
		reply["cluster"] = name
	}
	if gone := r.goneAgents(b.Jobs); len(gone) > 0 {
		reply["forget_jobs"] = gone
	}
	if err := r.keepFolderReads(c, node, b); err != nil {
		return nil, err
	}
	if folders, err := team.FoldersOn(r.DB, node); err != nil {
		r.log("nodes: %s: its folders not read: %v", node, err)
	} else {
		reply["folders"] = folders
	}
	if err := r.putRunning(reply, node); err != nil {
		return nil, err
	}
	if r.sayUpdate(reply, node, b) && r.PressAsked != nil {
		r.PressAsked(node)
	}
	return reply, nil
}

// sayUpdate adds to a heartbeat's answer to node, last heard as b, the update it is to take, and hands over the Updates and the press
// the answer names; whether it handed over a press.
func (r *Registry) sayUpdate(reply map[string]any, node string, b runner.Beat) (pressHanded bool) {
	r.updMu.Lock() // an Update's timeout sees this answer's hand-over whole, or none of it
	defer r.updMu.Unlock()
	pressed := r.askPressed(node, b)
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
	if reply["build"] != nil || appHanded {
		if pressed {
			r.pressHanded(node)
		}
		r.handOver(node)
		return pressed
	}
	return false
}

// sayData adds to a heartbeat's answer what a machine that keeps the team's data needs to take over: the logins, the doors, the copy
// holders and what was asked and answered of shared devices. An answer with no copy holders is a machine that keeps none, which drops what it held.
// An owner's machine is told the doors all the same, to find the main computer after a move.
func (r *Registry) sayData(reply map[string]any, node string) error {
	holds, err := r.Holds(node)
	if err != nil {
		return err
	}
	owner, err := r.ownerNode(node)
	if err != nil {
		return err
	}
	if holds || owner {
		if reply["doors"], err = r.BoardDoors(); err != nil {
			return err
		}
	}
	if !holds {
		return nil
	}
	reply["promotion_logins"] = r.promotionLogins(node)
	reply["share_approvals"] = owners.Shares(protected.New(r.Home))
	reply["copy_holders"], err = r.CopyHolders()
	return err
}

// sayReach adds the ways to reach this machine to a heartbeat's answer: its relay keys, and the doors it serves now.
func (r *Registry) sayReach(reply map[string]any) {
	if keys := r.relayKeys(); len(keys) > 0 {
		reply["relay_keys"] = keys
	}
	if r.Door == nil {
		return
	}
	if addrs, fp := r.Door(); len(addrs) > 0 {
		reply["master_door"] = map[string]any{"addrs": addrs, "fp": fp}
	}
}

// commitsOf is the commit each session of b reports, in the beat's order.
func commitsOf(b runner.Beat) []string {
	var out []string
	for _, s := range b.Sessions {
		if s.Work != nil {
			out = append(out, s.Agent+" "+s.Work.SHA)
		}
	}
	slices.Sort(out)
	return out
}

func (r *Registry) relayKeys() []string {
	if r.RelayKeys == nil {
		return nil
	}
	return r.RelayKeys()
}

// goneAgents is each of keys that is no longer an agent on the board; one that cannot be read now is left for a later beat.
func (r *Registry) goneAgents(keys []string) []string {
	var gone []string
	for _, k := range keys {
		ws, _, err := paths.AgentNamed(r.DB, k)
		if err != nil {
			r.log("nodes: whether %s is still an agent not read: %v", k, err)
			continue
		}
		if ws == "" {
			gone = append(gone, k)
		}
	}
	return gone
}

// meterFolders is the account folders of node's beat b whose usage its runner reads, so each board account is read by one machine: the
// master reads the ones logged in on it (Polled), and any other is read by the machine up that joined first with it logged in, its login
// not refused, in its first folder. A folder whose login was refused is still read by its own runner, which is how a new login there is
// seen. An account of a vendor whose CLI keeps its limits in its own files (team.LocalLimits) is read by every machine it is logged in
// on: each has only the figures of the turns taken there. nil, when the machines cannot be read, leaves the runner reading every folder.
func (r *Registry) meterFolders(node string, b runner.Beat, accounts map[string]string) []string {
	order, err := team.NodesByJoin(r.DB)
	if err != nil {
		r.log("nodes: %s: the machines' order cannot be read, so it reads the usage of all its accounts: %v", node, err)
		return nil
	}
	if !slices.Contains(order, node) {
		order = append(order, node)
	}
	r.mu.Lock()
	beats := make(map[string]heard, len(r.beats))
	for n, h := range r.beats {
		beats[n] = h
	}
	r.mu.Unlock()
	keys := r.accountKeys()
	reader := map[string]string{} // board account -> the node that reads it
	for _, n := range order {
		h, ok := beats[n]
		boards := h.live(keys)
		if n == node {
			h, ok, boards = heard{beat: b}, true, accounts
		}
		if !ok || (n != node && !r.State(n).Up) {
			continue
		}
		for _, a := range h.beat.Accounts {
			if board := boards[a.Name]; board != "" && !a.LoginFailed && reader[board] == "" {
				reader[board] = n
			}
		}
	}
	out := []string{}
	taken := map[string]bool{}
	for _, a := range b.Accounts {
		board := accounts[a.Name]
		switch {
		case board == "":
		case a.LoginFailed, team.LocalLimits(a.Vendor):
			out = append(out, a.Name)
		case r.Polled != nil && r.Polled(board):
		case reader[board] == node && !taken[board]:
			taken[board] = true
			out = append(out, a.Name)
		}
	}
	return out
}

// readAsks is, by account folder, when a person asked to read the board account of each folder the runner reads (meter): its poller
// reads that folder first, and the reading reaches the board with a later heartbeat. nil reads all, which the asks then are not of.
func (r *Registry) readAsks(meter []string, accounts map[string]string) map[string]int64 {
	if r.AskedAt == nil || meter == nil {
		return nil
	}
	out := map[string]int64{}
	for _, f := range meter {
		if board := accounts[f]; board != "" {
			if at := r.AskedAt(board); at != 0 {
				out[f] = at
			}
		}
	}
	return out
}

// promotionLogins names the physical runner config directory for each of the
// board's account folders. The runner already knows the home paths.
func (r *Registry) promotionLogins(node string) map[string]string {
	dirs := make(map[string]string)
	for name, config := range r.Accounts(node) {
		folder, folderErr := paths.AccountFolderIn(r.DB, name)
		rel, pathErr := filepath.Rel(r.Home, config)
		if folderErr == nil && pathErr == nil && folder != "" {
			dirs[folder] = rel
		}
	}
	return dirs
}

// LoginOwnerOf tells a runner about its own person's sign-in.
func (r *Registry) LoginOwnerOf(node string) (string, bool) {
	_, person, err := db.NodeShare(r.DB, node)
	if err != nil || !person.Valid {
		return "", false
	}
	key := actor.Key(actor.Person, person.Int64)
	if account, ok := accountsrv.PersonAccount(r.Home, key); ok {
		return accountsrv.LoginOwnerKey(account.Email), true
	}
	same, err := db.SameNodePerson(r.DB, node, r.Self)
	if err != nil {
		return "", false
	}
	if same {
		return accountsrv.LoginOwnerOf(r.Home), true
	}
	return "", true
}

// ownerNode is whether node is a machine of an owner.
func (r *Registry) ownerNode(node string) (bool, error) {
	var person int64
	err := r.DB.QueryRowContext(context.Background(), "SELECT person FROM nodes WHERE id = ? AND person IS NOT NULL", node).Scan(&person)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && owners.Is(r.Home, actor.Key(actor.Person, person)), err
}

// Doors is the owners' machines that have a door, in the order they joined (the master's own first): where apps look for the master
// once the one they knew is gone. home's protected store says who is an owner.
func Doors(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, home string) ([]runner.NodeDoor, error) {
	return doorsOf(q, func(_, person string) (bool, error) { return owners.Is(home, person), nil })
}

// BoardDoors is the doors of every machine that keeps the team's data and can take it over (Holds), whoever owns it: where a runner
// looks for the master, and whom a master asks whether one outranks it.
func (r *Registry) BoardDoors() ([]runner.NodeDoor, error) {
	return doorsOf(r.DB, func(node, _ string) (bool, error) { return r.Holds(node) })
}

func doorsOf(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, keep func(node, person string) (bool, error)) ([]runner.NodeDoor, error) {
	rs, err := q.Query(`SELECT n.id, n.door, COALESCE(n.door_fp, ''), COALESCE(n.door_signer, ''), n.person FROM nodes n
		WHERE n.person IS NOT NULL AND n.door IS NOT NULL AND n.door != '' ORDER BY n.joined_at, n.id`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var all []runner.NodeDoor
	var people []string
	for rs.Next() {
		var d runner.NodeDoor
		var person int64
		if err := rs.Scan(&d.Node, &d.Addr, &d.FP, &d.Signer, &person); err != nil {
			return nil, err
		}
		all, people = append(all, d), append(people, actor.Key(actor.Person, person))
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return nil, err
	}
	out := []runner.NodeDoor{} // keep reads the database, so only once the rows are closed
	for i, d := range all {
		if ok, err := keep(d.Node, people[i]); err != nil {
			return nil, err
		} else if ok {
			out = append(out, d)
		}
	}
	return out, nil
}

// Reclaimed is a session taken back from a runner: the task it was on and the comment that task was given.
type Reclaimed struct {
	Agent, Node string
	Task        int64
	Comment     string
}

// Reclaim takes back node's sessions, why it was (a device revoked): each leaves node_sessions, so its terminal reads gone and the
// lifecycle starts its agent again by the usual placement; it is not resumed (its conversation is on that machine), and the task it was
// on is given a comment saying so.
func (r *Registry) Reclaim(node, why string) ([]Reclaimed, error) {
	return r.reclaim(node, why, nil, nil, reclaimComment)
}

// ReclaimOf takes back node's sessions of agents (their keys) as Reclaim does, why it was: a workspace moved off node while it was
// offline. pushed, when set, is what the remote holds of a task's work now, a sentence added to its comment ("" for none).
func (r *Registry) ReclaimOf(node, why string, agents []string, pushed func(task int64) string) ([]Reclaimed, error) {
	if len(agents) == 0 {
		return nil, nil
	}
	return r.reclaim(node, why, agents, pushed, reclaimComment)
}

// StopUnshared takes back node's sessions of agents (their keys) once the machine no longer shares with their person: their tasks
// are told that the work goes on when a person moves it, since nothing starts it again by itself. An agent with no session there, a
// session already ended, counts as taken. A session whose person the machine still allows is refused: it is not this call's to take.
func (r *Registry) StopUnshared(node string, agents []string) ([]Reclaimed, error) {
	unshared, err := r.UnsharedOn(node)
	if err != nil {
		return nil, err
	}
	// Every agent is judged before any is taken, so a refusal leaves all of them as they were.
	rows := make([]*Unshared, len(agents))
	for i, key := range agents {
		for j := range unshared {
			if unshared[j].Agent == key {
				rows[i] = &unshared[j]
			}
		}
		if rows[i] == nil {
			if on, err := r.sessionKeyOn(node, key); err != nil {
				return nil, err
			} else if on {
				return nil, rpc.Refused(r.nodeName(node)+" still shares with the person "+addr.Ref(key)+" runs for", "still_shared", "")
			}
		}
	}
	var out []Reclaimed
	for i, key := range agents {
		row := rows[i]
		if row == nil {
			continue
		}
		if node == r.Self {
			got, err := r.stopHere(node, row)
			out = append(out, got...)
			if err != nil {
				return out, err
			}
			continue
		}
		release, err := r.Fence(row.session)
		if err != nil {
			return out, err
		}
		got, err := r.reclaim(node, "it is no longer shared with the person it runs for", []string{key}, nil, unsharedComment)
		release()
		out = append(out, got...)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// stopHere ends a session running on the master's own machine for a person its Share no longer allows, and tells its task that a person
// moves the work: what StopUnshared does for a runner's session, by closing the session here (StopLocal) since none is in node_sessions.
func (r *Registry) stopHere(node string, row *Unshared) ([]Reclaimed, error) {
	if r.StopLocal == nil {
		return nil, errors.New("sessions on the main computer's own machine cannot be stopped here")
	}
	if ok, why := r.StopLocal(row.session); !ok {
		return nil, fmt.Errorf("%s: %s", addr.Ref(row.Agent), why)
	}
	rec := Reclaimed{Agent: row.Agent, Node: node, Task: row.Task,
		Comment: unsharedComment(r.nodeName(node), "it is no longer shared with the person it runs for", "", "")}
	if rec.Task != 0 {
		if _, err := db.AddComment(r.DB, rec.Task, "daemon", rec.Comment); err != nil {
			return nil, err
		}
	}
	r.log("nodes: %s: %s stopped (no longer shared with the person it runs for)", node, row.Agent)
	return []Reclaimed{rec}, nil
}

// unsharedComment is the comment of a task whose session was taken back from a machine that stopped sharing: no machine starts it again
// by itself.
func unsharedComment(machine, why, _, _ string) string {
	return fmt.Sprintf("Taken back from %s (%s); its work continues when a person moves it.", machine, why)
}

// reclaim takes back node's sessions of only (keys), all of them for nil.
// say words the comment each task is given, from the machine, why, where it starts again and what the remote holds.
func (r *Registry) reclaim(node, why string, only []string, pushed func(task int64) string, say func(machine, why, on, pushed string) string) ([]Reclaimed, error) {
	var out []Reclaimed
	agents, err := r.agentsOn(node)
	if err != nil {
		return nil, fmt.Errorf("reclaim from %s: %w", node, err)
	}
	for _, a := range agents {
		key := a
		if r.local != nil {
			key = r.local().AgentCaller(a).Key
		}
		if only != nil && !slices.Contains(only, key) {
			continue
		}
		task, err := db.DoingTask(r.DB, key)
		if err != nil {
			return out, fmt.Errorf("reclaim %s from %s: %w", a, node, err)
		}
		var at string
		if pushed != nil && task != 0 {
			at = pushed(task)
		}
		machine, on := r.nodeName(node), r.startsOn(key, node)
		rec := Reclaimed{Agent: key, Node: node, Task: task, Comment: say(machine, why, on, at)}
		if err := r.takeBack(a, node, &rec, say(machine, why, on, "")); err != nil {
			return out, fmt.Errorf("reclaim %s from %s: %w", a, node, err)
		}
		r.forget(a)
		r.log("nodes: %s: %s taken back (%s)", node, a, why)
		out = append(out, rec)
	}
	return out, nil
}

// takeBack drops agent's session on node and gives rec's task its comment, in one transaction. A task taken up since rec's was read
// gets bare, the comment that says nothing of its work.
func (r *Registry) takeBack(agent, node string, rec *Reclaimed, bare string) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := DropTaskSession(tx, agent, node); err != nil {
		return err
	}
	if err := sessionstate.ForgetConversation(tx, rec.Agent); err != nil {
		return err
	}
	if task, err := db.DoingTask(tx, rec.Agent); err != nil {
		return err
	} else if task != rec.Task {
		rec.Task, rec.Comment = task, bare
	}
	if rec.Task != 0 {
		if _, err := db.AddComment(tx, rec.Task, "daemon", rec.Comment); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DropTaskSession removes the old placement in the caller's transaction.
func DropTaskSession(tx *sql.Tx, agent, node string) error {
	if _, err := tx.ExecContext(context.Background(), "DELETE FROM node_sessions WHERE agent = ? AND node = ?", agent, node); err != nil {
		return err
	}
	// The runner's terminal handle goes with the session, and so does the turn it was in.
	handle, err := db.Terminal(tx, agent)
	if err != nil || !strings.HasPrefix(handle, term.RunnerHandle(node, "")) {
		return err
	}
	return sessionstate.Dropped(tx, agent, "its session was taken off its machine")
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

// reclaimComment is the comment a reclaimed session's task is given: where it starts again (on, "" for the machine it was taken from),
// then pushed, what the remote holds of its work.
func reclaimComment(machine, why, on, pushed string) string {
	again := fmt.Sprintf("it starts again there when %s is back.", machine)
	if on != "" {
		again = fmt.Sprintf("it starts again on %s when that machine can take it.", on)
	}
	said := fmt.Sprintf("Taken back from %s (%s); %s", machine, why, again)
	if pushed != "" {
		said += " " + pushed
	}
	return said
}

// accountHere is the board's account for account, an account folder on node, as node's newest heartbeat names it, "" when it has none
// (another person's own account); named is false when that heartbeat names no such folder, whose usage then waits for the next one:
// under the folder's own name it could land on another email's account.
func (r *Registry) accountHere(node, account string) (board string, named bool) {
	r.mu.Lock()
	h := r.beats[node]
	r.mu.Unlock()
	for _, a := range h.beat.Accounts {
		if a.Name == account {
			return h.live(r.accountKeys())[account], true
		}
	}
	return "", false
}

// WaitFor is why a wake waits for node before it starts a closed agent whose terminal is there, "" when node can start it now or is this
// machine: it takes no session now (Takes), or none of the agent's accounts can start there.
func (r *Registry) WaitFor(agent, node string) string {
	if node == "" || node == r.Self {
		return ""
	}
	if why := r.Takes(node); !why.None() {
		return why.Cause
	}
	vendor := team.DefaultVendor
	if r.VendorOf != nil {
		vendor = r.VendorOf(agent)
	}
	b, _, heard := r.Heard(node)
	return r.AccountsWhy(agent, vendor, node, b, heard).Text
}

// Away is the machine agent's session is on while that machine is away (State.Away), and since when it was last heard; "" while the
// session is on this machine, on one up or not yet heard by a master that just started, or nowhere.
func (r *Registry) Away(agent string) (machine string, since time.Time) {
	node, err := r.SessionNode(agent)
	if err != nil || node == "" || node == r.Self {
		return "", time.Time{}
	}
	st := r.State(node)
	if !st.Away(r.Now()) {
		return "", time.Time{}
	}
	return r.nodeName(node), st.Since
}

// AwayWords is why agent's work cannot go on while a machine cannot run it, in that machine's words: its session's machine down
// ("MacBook Air is offline since 00:54", Away), or its next session's machine that cannot take it (Placer.Held); "" when neither.
func (r *Registry) AwayWords(agent string) string {
	if _, offline := r.Offline(agent); offline {
		if machine, since := r.Away(agent); machine != "" {
			return machine + " is offline since " + since.Local().Format("15:04")
		}
	}
	if r.Placer != nil {
		return r.Placer.Held(agent).Machine().Clause()
	}
	return ""
}

// NodeName is the name a person gave node ("" is this machine), its id when it has none.
func (r *Registry) NodeName(node string) string {
	if node == "" {
		node = r.Self
	}
	return r.nodeName(node)
}
