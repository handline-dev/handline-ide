package runner

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
)

// heartbeats sends node.heartbeat while the master is reached: at once when the link comes up or the sessions here change, then
// BeatEvery after each answer, so one is in flight at a time and a slow network delays the next instead of stacking them.
func (r *Runner) heartbeats() {
	defer r.wg.Done()
	for r.beatDue(time.After(BeatEvery)) {
		r.sweepDrops()
		if err := r.SendBeat(); err != nil {
			r.cfg.Log("runner: the heartbeat did not reach the main computer: %v", err)
		}
	}
}

// beatDue waits for the next heartbeat, next or beatSoon; false once the runner stops.
func (r *Runner) beatDue(next <-chan time.Time) bool {
	select {
	case <-r.stop:
		return false
	case <-r.beatNow:
		return true
	case <-next:
		return true
	}
}

// SendBeat is one heartbeat, nothing while the master is not reached; one with no answer ends the link, to be dialled again. Its answer names the sessions the master no longer places here:
// their work goes to a rescue branch and they stop. A session whose terminal is gone (the machine restarted) goes the same way first.
func (r *Runner) SendBeat() error {
	r.mu.Lock()
	l, from := r.link, r.linkedTo
	r.mu.Unlock()
	if l == nil {
		return nil
	}
	r.endGone()
	r.beatMu.Lock()
	commit := r.commitBeatVersion()
	beat, sessions := r.beat()
	sentAt := time.Now().Unix()
	got, err := l.Call("node.heartbeat", beat, r.cfg.Waits.Beat)
	if err == nil {
		r.keepApprovals(got["share_approvals"]) // under beatMu, so an older list never lands over a handover's (keepHandover)
		r.keepConversations(l, got["conversations"], sentAt)
	}
	r.beatMu.Unlock()
	if err != nil {
		if e := (*rpc.Error)(nil); !errors.As(err, &e) { // no answer: the network is gone with no word, or the master hangs
			r.endLink(l)
		} else {
			r.sawMaster()
		}
		return err
	}
	again := make(map[string]bool)
	if agents, ok := got["work_again"].([]any); ok {
		for _, value := range agents {
			if agent, ok := value.(string); ok {
				again[agent] = true
			}
		}
	}
	r.commitBeatAnswered(l, commit, again)
	r.sawMaster()
	if failed, ok := beat["take_over_failed"].(map[string]any); ok { // it has it now
		at, _ := rpc.AsInt(failed["at"])
		if err := joined.Told(r.cfg.Home, at); err != nil {
			r.cfg.Log("runner: that the main computer was told of the failed take over was not kept: %v", err)
		}
	}
	r.keepShown(got["shown_ports"])
	if doors, ok := got["doors"]; ok {
		r.keepDoors(doors)
	}
	r.keepMasterDoor(from, got["master_door"])
	if keys, ok := got["relay_keys"]; ok {
		r.keepRelayKeys(keys)
	}
	holders, holds := got["copy_holders"]
	r.unshared.Store(!holds) // only a machine that keeps the team's data is told of the others
	if holds {
		r.keepHolders(holders)
	} else {
		os.Remove(HoldersFile(r.cfg.Home)) // a master that lists none: a list from an earlier one names no one
	}
	r.keepAppUpdate(got["app_update"])
	r.keepCluster(got["cluster"])
	r.unlimited.Store(got["cellular_limit"] == false)
	r.keepRescuesHeld(got["rescue_held"])
	if key, _ := got["login_owner"].(string); key != "" {
		if err := accountsrv.KeepLoginOwner(r.cfg.Home, key); err != nil {
			r.cfg.Log("runner: account ownership could not be kept: %v", err)
		}
	}
	r.keepPromotionLogins(got["promotion_logins"])
	if raw, ok := got["build"]; ok {
		var o BuildOffer
		if b, err := json.Marshal(raw); err == nil && json.Unmarshal(b, &o) == nil {
			r.takeBuild(o)
		}
	}
	r.keepFolders(got["folders"])
	r.keepMeter(got["meter"])
	r.keepAsks(got["read"])
	r.forgetJobs(got["forget_jobs"])
	stop, _ := got["stop"].([]any)
	for _, v := range stop {
		if agent, _ := v.(string); agent != "" {
			if observed, ok := sessions[agent]; ok {
				r.startRescue(agent, observed)
			}
		}
	}
	return nil
}

func (r *Runner) commitBeatVersion() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.commitBeat
}

func (r *Runner) commitBeatAnswered(link *rpc.Link, commit uint64, again map[string]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.link != link || commit <= r.beatKept {
		return
	}
	r.beatKept = commit
	r.workAgain = again
	if r.beatKeptCh != nil {
		close(r.beatKeptCh)
		r.beatKeptCh = nil
	}
}

// keepCluster keeps the cluster's name a heartbeat's answer said with the master, for the removed mark; an answer naming none changes
// nothing.
func (r *Runner) keepCluster(raw any) {
	name, _ := raw.(string)
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.mu.Lock()
	if name == "" || r.cfg.Master.Cluster == name {
		r.mu.Unlock()
		return
	}
	r.cfg.Master.Cluster = name
	token := r.cfg.Master.Token
	r.mu.Unlock()
	if _, err := joined.Update(r.cfg.Home, token, func(m *joined.Master) { m.Cluster = name }); err != nil {
		r.cfg.Log("runner: the team's name was not kept: %v", err)
	}
}

// keepApprovals keeps what a heartbeat's answer told of each device's Share, in the protected store: should this machine take over,
// that is what it knows them by. An answer with none clears it.
func (r *Runner) keepApprovals(raw any) {
	approvals := map[string]owners.ShareRecord{}
	if b, err := json.Marshal(raw); err != nil || raw != nil && json.Unmarshal(b, &approvals) != nil {
		r.cfg.Log("runner: the approvals of shared devices were not read")
		return
	}
	if err := owners.ReplaceShares(protected.New(r.cfg.Home), approvals); err != nil {
		r.cfg.Log("runner: the approvals of shared devices were not kept: %v", err)
	}
}

// keepHandover keeps what the handover's answer told of each device's Share: an approval given since the last heartbeat.
func (r *Runner) keepHandover(got map[string]any) {
	r.beatMu.Lock() // after a heartbeat under way, whose list may be from before the approval
	defer r.beatMu.Unlock()
	r.keepApprovals(got["share_approvals"])
}

// forgetJobs drops the jobs recorded here for each agent a heartbeat's answer named as gone, so they stop proving to be it.
func (r *Runner) forgetJobs(raw any) {
	list, _ := raw.([]any)
	for _, v := range list {
		if agent, _ := v.(string); agent != "" && !r.cfg.Jobs.ForgetJobs(agent) {
			r.cfg.Log("runner: the jobs of %s, no longer an agent, were not forgotten", agent)
		}
	}
}

// keepFolders keeps the workspace folders a heartbeat's answer listed, whose origins the next heartbeats carry; an answer naming none
// (a master that asks for none) leaves them out.
func (r *Runner) keepFolders(raw any) {
	list, ok := raw.([]any)
	var folders []string
	for _, v := range list {
		if f, _ := v.(string); f != "" {
			folders = append(folders, f)
		}
	}
	if ok && folders == nil {
		folders = []string{}
	}
	r.mu.Lock()
	r.folders = folders
	r.mu.Unlock()
}

// origins is what each folder is cloned from (projectdir.Origins), nil when the master asked for none.
func origins(folders []string) map[string]string {
	if folders == nil {
		return nil
	}
	return projectdir.Origins(folders)
}

// originsFresh is how long a runner keeps what its workspaces' folders are cloned from before it reads them again: a remote rarely
// changes, and each read is a git run per folder.
const originsFresh = 5 * time.Minute

// originsNow is origins of folders, and how many branches of each are only here, read again only when the list changed or the last
// read is older than originsFresh.
func (r *Runner) originsNow(folders []string) (map[string]string, map[string]int) {
	r.mu.Lock()
	if r.originsRead.at.After(time.Now().Add(-originsFresh)) && slices.Equal(r.originsRead.of, folders) && (folders == nil) == (r.originsRead.of == nil) {
		got, unpushed := r.originsRead.got, r.originsRead.unpushed
		r.mu.Unlock()
		return got, unpushed
	}
	r.mu.Unlock()
	got := origins(folders)
	var unpushed map[string]int
	if folders != nil {
		unpushed = projectdir.UnpushedOf(folders)
	}
	r.mu.Lock()
	r.originsRead.of, r.originsRead.got, r.originsRead.unpushed, r.originsRead.at = folders, got, unpushed, time.Now()
	r.mu.Unlock()
	return got, unpushed
}

// beatSoon has the next heartbeat go at once.
func (r *Runner) beatSoon() {
	select {
	case r.beatNow <- struct{}{}:
	default:
	}
}

// Beat is this runner's heartbeat now, as node.heartbeat's params.
func (r *Runner) Beat() map[string]any {
	beat, _ := r.beat()
	return beat
}

func (r *Runner) beat() (map[string]any, map[string]session) {
	b := Beat{Version: r.cfg.Sha, Wire: Wire, MinWire: MinWire, Platform: Platform(), Schema: store.LatestVersion(), Boot: bootID(), Accounts: r.accounts(), Has: r.has(), Battery: r.cfg.Battery(), Door: r.door()}
	b.GitHub, b.GitHubUnread = r.githubConnections()
	if s, ok := joined.SetAsideOf(r.cfg.Home); ok {
		b.SetAside = &s
	}
	b.TakeOverFailed = joined.StandingOf(r.cfg.Home).Untold
	if a, ok := r.author.Get(); ok {
		b.Author = &BeatAuthor{Name: a.Name, Email: a.Email}
	}
	b.App = appOf(r.cfg.Home)
	mark := r.cfg.Metered()
	b.Metered, b.LowData = mark != "", mark == MarkLowData
	r.metered.Store(b.Metered)
	b.Jobs = r.cfg.Jobs.JobAgents()
	if r.cleaner != nil {
		b.Running = r.cleaner.Rows()
	}
	if m, err := sysres.ReadUntil(r.stop); err == nil {
		b.Load = LoadOf(m, r.procs)
	}
	r.mu.Lock()
	b.BuildRefused = r.refusedBuild[r.cfg.Master.Version]
	sessions := make(map[string]session, len(r.sessions))
	for a, s := range r.sessions {
		sessions[a] = s
	}
	folders := r.folders
	r.mu.Unlock()
	r.pruneBare(sessions)
	b.Origins, b.Unpushed = r.originsNow(folders)
	b.Rescued = r.rescuedNow()
	for a, s := range sessions {
		bs := BeatSession{Agent: a, Handle: s.Handle, Session: s.Session, Servers: r.procs.ServersOf(a), Ended: r.sessionEnded(a, s, time.Now())}
		if s.Committed != "" && s.Repo != "" {
			bs.Work = &BeatWork{Repo: s.Repo, SHA: s.Committed}
		}
		b.Sessions = append(b.Sessions, bs)
	}
	return toParams(b), sessions
}

// LoadOf is the machine m with the CPU and the agents' memory of procs' newest sample.
func LoadOf(m sysres.Machine, procs *procload.Tracker) Load {
	l := Load{Cores: m.Cores, RAMTotal: m.RAMTotal, RAMFree: m.RAMFree, Pressure: m.Pressure}
	_, rss := procs.AgentsMemory()
	for _, n := range rss {
		l.AgentsRSS += n
	}
	if cpu, agents, ok := procs.Busy(); ok {
		l.CPU, l.AgentsCPU = &cpu, &agents
	}
	return l
}

// endGone puts the work of each session whose terminal is gone (the machine restarted) on a rescue branch and forgets it.
func (r *Runner) endGone() {
	if r.cfg.Term == nil {
		return
	}
	live := r.cfg.Term.ListTerminals()
	if live == nil {
		return
	}
	r.mu.Lock()
	gone := map[string]session{}
	for a, s := range r.sessions {
		if !live[s.Handle] {
			gone[a] = s
		}
	}
	r.mu.Unlock()
	for a, observed := range gone {
		r.startRescue(a, observed)
	}
}

// rescueTries is how many times a rescue is tried before the session is let go, its worktree left on disk as it was.
const rescueTries = 3

// startRescue rescues agent's session beside the heartbeats, which a slow push must not hold up; one rescue an agent at a time.
func (r *Runner) startRescue(agent string, observed session) {
	r.mu.Lock()
	if r.stopped || r.rescuing[agent] {
		r.mu.Unlock()
		return
	}
	r.rescuing[agent] = true
	r.wg.Add(1)
	r.mu.Unlock()
	go func() {
		defer r.wg.Done()
		r.rescue(agent, observed)
		r.mu.Lock()
		delete(r.rescuing, agent)
		r.mu.Unlock()
	}()
}

// rescueNow rescues agent's session at once, waiting for a rescue of it under way, trying it up to rescueTries times; left is
// the worktree whose work is held only here, "" for none.
func (r *Runner) rescueNow(agent string) (left string) {
	for {
		r.mu.Lock()
		if r.stopped {
			r.mu.Unlock()
			return ""
		}
		if !r.rescuing[agent] {
			r.rescuing[agent] = true
			r.mu.Unlock()
			break
		}
		r.mu.Unlock()
		select {
		case <-r.stop:
			return ""
		case <-time.After(100 * time.Millisecond):
		}
	}
	defer func() {
		r.mu.Lock()
		delete(r.rescuing, agent)
		r.mu.Unlock()
	}()
	r.mu.Lock()
	observed, ok := r.sessions[agent]
	r.mu.Unlock()
	for i := 0; ok && i < rescueTries && r.holds(agent); i++ {
		if f := r.rescue(agent, observed); f != "" {
			left = f
		}
	}
	return left
}

// holds is whether agent has a session here.
func (r *Runner) holds(agent string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.sessions[agent]
	return ok
}

// rescue commits what agent's worktree holds that its branch's remote does not, staged or not, on rescue/<agent>-<date> kept in the project (never
// pushed: the main computer copies it), then closes agent's session here and forgets it. Its branch is left
// as it was. left is the worktree whose work is held only here: rescued, not yet copied elsewhere, or not rescued.
func (r *Runner) rescue(agent string, observed session) (left string) {
	unlock := r.lockSession(agent)
	defer unlock()
	r.mu.Lock()
	s, ok := r.sessions[agent]
	r.mu.Unlock()
	if !ok || !s.same(observed) {
		return ""
	}
	var live map[string]bool
	if r.cfg.Term != nil {
		live = r.cfg.Term.ListTerminals()
		if live == nil {
			r.cfg.Log("runner: %s: terminal list unavailable, rescue waits for the next look", agent)
			return s.Folder
		}
	}
	if s.Folder != "" && !s.Rescued {
		where, err := r.rescueBranch(agent, s.Session, s.Folder)
		r.mu.Lock()
		if err != nil {
			r.rescueFails[agent]++
			tries := r.rescueFails[agent]
			r.mu.Unlock()
			if tries < rescueTries {
				r.cfg.Log("runner: %s: the work left in %s was not rescued, again at the next heartbeat: %v", agent, s.Folder, err)
				return ""
			}
			r.cfg.Log("runner: %s: the work left in %s was not rescued after %d tries, so it stays there: %v", agent, s.Folder, tries, err)
			left = s.Folder
			r.mu.Lock()
		} else if where != "" {
			// held only here until the main computer copies it, and never from a removed device: its worktree is kept
			r.cfg.Log("runner: %s: the work left in %s is on %s here, for the main computer to copy over the direct link", agent, s.Folder, where)
			left = s.Folder
		}
		delete(r.rescueFails, agent)
		if cur, ok := r.sessions[agent]; ok && cur.same(s) {
			cur.Rescued = true // rescued once: a close that fails is tried again without another rescue
			r.sessions[agent] = cur
		}
		err = r.save()
		r.mu.Unlock()
		if err != nil {
			r.cfg.Log("runner: %s: %v", agent, err)
		}
	}
	if r.cfg.Term != nil {
		if live[s.Handle] {
			if _, err := r.closeLocked(agent, s.Handle); err != nil {
				r.cfg.Log("runner: %s: its session %s did not stop: %v", agent, s.Handle, err)
			}
			return left
		}
	}
	if err := r.forgetSession(agent, s); err != nil {
		r.cfg.Log("runner: %s: %v", agent, err)
	}
	return left
}

// rescueBranch is where rescue put folder's leftover work, "" when it had none: no change in the tree and no commit its upstream lacks.
// It is kept on a local branch of the repository here, with the tree's changes and the commits no branch here holds (a detached HEAD's),
// and never pushed: the session reports its commit like any other, and the main computer copies it over the direct machine link. The
// rescue commit is made from a scratch index on top of HEAD, so the worktree, its index and its branch stay as they were.
func (r *Runner) rescueBranch(agent, sessionID, folder string) (string, error) {
	if _, err := os.Stat(folder); err != nil {
		return "", nil // the worktree is gone with what it held
	}
	if r.git("-C", folder, "rev-parse", "--verify", "-q", "HEAD") != nil {
		return "", nil // not a repo, or one with no commit: nothing to put it on
	}
	dirty, err := r.gitOut("-C", folder, "status", "--porcelain")
	if err != nil {
		return "", err
	}
	ahead := "1" // no upstream: none of it was pushed
	if r.origin(folder) == "" {
		if ahead, err = r.gitOut("-C", folder, "rev-list", "--count", "HEAD", "--not", "--branches"); err != nil {
			return "", err
		}
	} else if out, err := r.gitOut("-C", folder, "rev-list", "--count", "@{upstream}..HEAD"); err == nil {
		ahead = out
	}
	if dirty == "" && ahead == "0" {
		return "", nil
	}
	commit := "HEAD"
	if dirty != "" {
		if commit, err = r.snapshot(folder); err != nil {
			return "", err
		}
	}
	branch := "rescue/" + agent + "-" + time.Now().Format("20060102-150405")
	if err := r.git("-C", folder, "branch", "--no-track", branch, commit); err != nil {
		return "", err
	}
	r.keepRescuedBranch(agent, sessionID, folder, branch)
	return "the local branch " + branch, nil
}

// snapshot is a commit on HEAD of everything in folder's tree, untracked files too, made through a scratch index.
func (r *Runner) snapshot(folder string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	return gitrun.ScratchCommit(ctx, folder, "HEAD", "Left in its worktree when its session was taken back", nil, gitBase())
}

// accounts is this machine's account folders (AccountsHome's) with the email each Claude one is logged in as, its config dir and its
// reading: a runner keeps no accounts table, so a folder under accounts/ or accounts/.unregistered/ (a name) is an account when its
// .claude.json names one, or, another vendor's, when it holds a credential.
func (r *Runner) accounts() []BeatAccount {
	out := LoggedInAccounts(r.cfg.AccountsHome)
	for i := range out {
		out[i].Reading, out[i].LoginFailed = r.reading(out[i].Name, out[i].Email)
		out[i].Models = team.HeldModels(r.cfg.AccountsHome, out[i].Name)
	}
	return out
}

// LoggedInAccounts is each account folder of home that holds a login.
func LoggedInAccounts(home string) []BeatAccount {
	return loggedInAccounts(home, localConfigOnly)
}

const localConfigOnly, includeExternalConfig = false, true

// OwnLoggedInAccounts is the main computer's inventory, including the
// physical logins it took over from the Mac's own account home.
func OwnLoggedInAccounts(home string) []BeatAccount {
	return loggedInAccounts(home, includeExternalConfig)
}

func loggedInAccounts(home string, own bool) []BeatAccount {
	out := []BeatAccount{}
	for _, name := range AccountFolders(home) {
		if a, ok := accountLogin(home, name, own); ok {
			out = append(out, a)
		}
	}
	return out
}

// loggedInAccount is account folder name of home, ok false when it holds no login.
func loggedInAccount(home, name string) (a BeatAccount, ok bool) {
	return accountLogin(home, name, localConfigOnly)
}

func accountLogin(home, name string, own bool) (a BeatAccount, ok bool) {
	accts := team.Accounts{Home: home}
	dir, err := team.AccountConfigDir(home, name)
	if err != nil {
		return a, false
	}
	a = BeatAccount{Name: name, MasterLogin: accts.MadeByMasterLogin(name)}
	if v := team.AccountVendor(home, name); v != team.DefaultVendor {
		a.Vendor, ok = v, accts.HasCredential(name)
	} else {
		a.Email = accts.Email(name)
		ok = a.Email != ""
	}
	a.Dir, err = filepath.Rel(home, dir)
	if err != nil || !filepath.IsLocal(a.Dir) {
		a.Dir = ""
		return a, own && ok
	}
	return a, ok
}

// AccountFolders is the names of the account folders in home: each under accounts/ and accounts/.unregistered/.
func AccountFolders(home string) []string {
	var out []string
	const registeredFolders, unregisteredFolders = true, false
	add := func(dir string, registered bool) {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				name := e.Name()
				if registered {
					if acct := paths.AccountOfFolder(home, name); acct != "" {
						name = acct
					}
				}
				out = append(out, name)
			}
		}
	}
	add(paths.AccountsDir(home), registeredFolders)
	add(filepath.Join(paths.AccountsDir(home), paths.Unregistered), unregisteredFolders)
	return out
}

// loggedIn is the account folders its heartbeat names: what the runner counts the usage of (node.tokens).
func loggedIn(home string) []string {
	var out []string
	for _, a := range LoggedInAccounts(home) {
		out = append(out, a.Name)
	}
	return out
}

// hasEvery is how long what the machine has is kept before it is looked at again: asking for its simulators takes a second.
const hasEvery = 10 * time.Minute

// ProbeWait is how long one ask of xcode-select or simctl may take: a hung CoreSimulatorService blocks simctl for good, and the heartbeat
// waits on it.
const ProbeWait = 5 * time.Second

// hasKept is what the machine has, as last looked at.
type hasKept struct {
	sync.Mutex
	at  time.Time
	has Has
}

// InstalledCLIs is the agent CLIs this machine can launch: each vendor whose driver names a program that exists, the rule launchCLIs uses.
func InstalledCLIs() []string {
	out := []string{}
	for _, v := range team.KnownVendors() {
		driver, ok := agent.New(v, agent.Host{})
		if !ok {
			continue
		}
		path := driver.Binary()
		if !filepath.IsAbs(path) {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// has is what this machine has for an agent's work.
func (r *Runner) has() Has {
	r.hasKept.Lock()
	defer r.hasKept.Unlock()
	if !r.hasKept.at.IsZero() && time.Since(r.hasKept.at) < hasEvery {
		return r.hasKept.has
	}
	h := Has{CLIs: InstalledCLIs(), Simulators: []string{}}
	h.MCP = mcpPrograms(r.cfg.AccountsHome)
	h.CLIVersions = r.cliVersions()
	h.CLIUpdates = cliupdate.Available(paths.UserHome())
	h.CLIInstalls = cliupdate.Installable()
	if out, err := r.probe("xcode-select", "-p"); err == nil && strings.TrimSpace(string(out)) != "" {
		h.Xcode = true
		if out, err := r.probe("xcrun", "simctl", "list", "devices", "available"); err == nil {
			h.Simulators = simulators(string(out))
		}
	}
	r.hasKept.at, r.hasKept.has = time.Now(), h
	return h
}

// probe is the output of a program asked what the machine has, its whole group killed after Waits.Probe: xcrun's simctl would
// otherwise stay hung and hold the pipe open.
func (r *Runner) probe(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.cfg.Waits.Probe)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = time.Second
	return c.Output()
}

// simulators is the device names simctl list devices lists, once each.
func simulators(out string) []string {
	seen := map[string]bool{}
	list := []string{}
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "--") || strings.HasPrefix(l, "==") {
			continue
		}
		name, _, ok := strings.Cut(l, " (")
		if ok && !seen[name] {
			seen[name] = true
			list = append(list, name)
		}
	}
	return list
}

// mcpPrograms is the MCP servers this machine's accounts have set up (mcpServers in each account's .claude.json) whose program is here.
func mcpPrograms(home string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, name := range AccountFolders(home) {
		dir, err := team.AccountConfigDir(home, name)
		if err != nil {
			continue
		}
		var cfg struct {
			Servers map[string]struct {
				Command string `json:"command"`
				URL     string `json:"url"`
			} `json:"mcpServers"`
		}
		if b, err := os.ReadFile(filepath.Join(dir, ".claude.json")); err != nil || json.Unmarshal(b, &cfg) != nil {
			continue
		}
		for server, c := range cfg.Servers {
			if seen[server] {
				continue
			}
			if _, err := exec.LookPath(c.Command); c.URL != "" || c.Command != "" && err == nil {
				seen[server] = true
				out = append(out, server)
			}
		}
	}
	sort.Strings(out)
	return out
}

// toParams is v as the params of a call: its JSON fields.
func toParams(v any) map[string]any {
	b, _ := json.Marshal(v)
	var p map[string]any
	json.Unmarshal(b, &p)
	return p
}

// panes is each session's pane process here, the root of its agent's processes.
func (r *Runner) panes() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	panes := make(map[string]int, len(r.sessions))
	for a, s := range r.sessions {
		panes[a] = s.Pid
	}
	return panes
}

// Relisten has this machine's listening sockets read at the next sample and waits for it, up to wait; the heartbeat then goes at once
// with what it found. false when the read did not come in time.
func (r *Runner) Relisten(wait time.Duration) bool {
	if !r.procs.Relisten(wait) {
		return false
	}
	r.beatSoon()
	return true
}
