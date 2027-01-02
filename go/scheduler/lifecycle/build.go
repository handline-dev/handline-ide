package lifecycle

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/handline/handline/go/accounts/usage"
	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/scheduler/access"
	"github.com/handline/handline/go/scheduler/worktreelock"
)

// Site is where a launch runs, as the caller's process knows it: the daemon builds the launch for a terminal that is not its own, so
// nothing about the caller is read from the daemon's process.
type Site struct {
	Cwd string
	// Env is the caller's environment, which the session's starts from.
	Env map[string]string
	// Binary is the vendor's binary found on the caller's PATH; "" asks the driver.
	Binary string
	// RunnerCLIs are the binaries a runner reported at its launch; nil for this machine's own.
	RunnerCLIs map[string]RunnerCLI
	NodeName   string
	// HlExe is the hl the vendor's hooks call.
	HlExe string
	// Handle and WorktreeID are the terminal the caller runs in ("" for none).
	Handle, WorktreeID string
	// PID is the caller's process, which becomes the session.
	PID int
	// Node is the runner the launch runs on, where Cwd is, "" for this machine. What a launch does to the machine it runs on is the
	// runner's (the session's proof, Handline's hooks, a resumed session's copy, the worktree's origin/HEAD), so it is not done here.
	Node string
	// Warn is told what the person at the terminal should read; nil drops it.
	Warn       func(string)
	codexMCP   string // a runner writes this in the account directory on its own machine
	codexSetup bool
}

type RunnerCLI struct {
	Path, Version string
}

func (s *Site) warn(format string, a ...any) {
	if s.Warn != nil {
		s.Warn(fmt.Sprintf(format, a...))
	}
}

// Build is the argv and environment ready to hand to execve for agent. extra are the caller's own arguments, force overrides the usage
// wall, account is a destination someone already chose. A launch that must not go ahead is a *Refusal.
func (l *Launcher) Build(site *Site, agent string, extra []string, force bool, account string) (argv []string, env map[string]string, err error) {
	drv, err := l.checkAgent(agent)
	if err != nil {
		return nil, nil, err
	}
	own := extra
	extra = vendorResume(drv, extra)
	resuming := drv.IsResume(extra)
	m, acct, err := l.chooseAccount(site.Node, agent, resuming, account)
	if err != nil {
		return nil, nil, err
	}
	defer func() { // a refusal past the hold lets the slot go now, not when the look-back ends
		if err != nil {
			if derr := l.dropHold(agent, err); derr != nil {
				err = errors.Join(err, derr)
			}
		}
	}()
	if err := l.checkAccount(drv, agent, acct); err != nil {
		return nil, nil, err
	}
	l.prepareSite(site, drv, acct, resumeID(own), resuming)
	if err := l.carryChats(site, drv, agent, acct, resuming); err != nil {
		return nil, nil, err
	}
	if err := l.mayRun(site, m, agent, acct, force); err != nil {
		return nil, nil, err
	}
	argv, confined, err := l.launchArgs(site, m, drv, agent, extra, resuming)
	if err != nil {
		return nil, nil, err
	}
	env, err = l.launchEnv(site, m, drv, agent, acct, confined)
	if err != nil {
		return nil, nil, err
	}
	if drv.Name() == "codex" && site.Node == "" && codex.HasLaunchProfiles(argv) {
		argv = team.WithCodexProfile(argv, l.Home, env["CODEX_HOME"], site.Cwd, agent, site.codexMCP, func(msg string) {
			site.warn("%s", msg)
		})
	}
	return argv, env, nil
}

// checkAgent is the driver of a registered agent, once the session token store is there.
func (l *Launcher) checkAgent(agent string) (cli.Agent, error) {
	if l.Tokens == nil {
		// Without the key store nothing would be hidden from the session and no proof or key recorded for it: a wiring that forgot it must not fail open.
		return nil, errors.New("launch has no session token store")
	}
	l.Tokens.EnsureKeyFolders()
	// Its folder is by key: one not looked up would read memory from a folder sessions may write.
	if key, err := paths.AgentKeyIn(l.Q, agent); err != nil {
		return nil, err
	} else if key == "" {
		return nil, refuse("%s is not registered: no agent row has it", agentName(l.Q, agent))
	}
	drv, err := l.Ports.Vendors.ForAgent(agent)
	if err != nil {
		return nil, refuse("%s: %v", agentName(l.Q, agent), err)
	}
	return drv, nil
}

// chooseAccount is the machine the launch runs on and the account it runs on there, held for it; a launch with no account is refused.
func (l *Launcher) chooseAccount(node, agent string, resuming bool, account string) (machine, string, error) {
	if why := l.leftOut(agent, account); why != "" {
		return machine{}, "", refuse("%s: account '%s' %s", agentName(l.Q, agent), l.Ports.Usage.Label(account), why)
	}
	m := l.machineAt(node)
	acct, err := l.place(m, agent, resuming, account)
	if err != nil {
		return machine{}, "", err
	}
	if acct == "" {
		if resuming && l.Ports.CurrentAccount(l.Q, agent) == "" {
			return machine{}, "", refuse("%s has no recorded session to resume", agentName(l.Q, agent))
		}
		r := refuse("%s: %s", agentName(l.Q, agent), l.noRoom(m, agent))
		r.noAccount = true
		return machine{}, "", r
	}
	return m, acct, nil
}

// checkAccount refuses an account that is not registered, has no config dir or belongs to another vendor than the agent's.
func (l *Launcher) checkAccount(drv cli.Agent, agent, acct string) error {
	// Its config dir is by its row: one with no row would point the session at an empty folder that is no account.
	if key, err := paths.AccountKeyIn(l.Q, acct); err != nil {
		return fmt.Errorf("account %s: %w", acct, err)
	} else if key == "" {
		return refuse("account '%s' is not registered: no account row has it", l.Ports.Usage.Label(acct))
	}
	// Without its config dir the session would run on whatever account the environment names, the user's own at worst.
	if _, err := team.AccountConfigDir(l.Home, acct); err != nil {
		return refuse("account '%s': %v", l.Ports.Usage.Label(acct), err)
	}
	// The last line before an exec: whatever chose this account, a session is this vendor's binary pointed at that account's credentials.
	if theirs := l.Ports.Vendors.AccountVendor(acct); theirs != drv.Name() {
		return refuse("%s is a %s agent and account '%s' is a %s account - refusing to start it there.", agentName(l.Q, agent), drv.Name(), l.Ports.Usage.Label(acct), theirs)
	}
	return nil
}

// prepareSite readies this machine for the session: the resumed session copied under its account, and Handline's hooks installed.
func (l *Launcher) prepareSite(site *Site, drv cli.Agent, acct, session string, resuming bool) {
	if resuming && site.Node == "" {
		if err := carrySession(l.Home, acct, session, drv.ResumeFile); err != nil {
			site.warn("warning: the session %s resumes is under another account and could not be copied to %s: %v", session, acct, err)
		}
	}

	if hooks := drv.Hooks(); hooks != nil && site.Node == "" {
		// An unreadable settings file is doctor's to report, not a reason not to start.
		if hooks.EnsureShared() == nil {
			// A wanted event added after the shared settings were last installed would otherwise sit uninstalled for good: every launch is
			// where install gets the chance to catch up.
			if hooks.Missing() {
				if err := hooks.Install(site.HlExe); err != nil {
					site.warn("warning: Handline's own hooks are behind and could not be installed (%v) - run `hl init` from outside an agent's sandbox", err)
				} else {
					team.RelinkAll(l.Home, func(s string) { site.warn("%s", s) }) // a file installed for the first time reaches the accounts before this session starts
				}
			}
			if err := hooks.AllowHomeSocket(); err != nil {
				site.warn("warning: agents' sandbox cannot reach Handline's socket and it could not be allowed (%v) - run `hl init` from outside an agent's sandbox", err)
			}
		}
	}
}

// mayRun refuses an account that is not logged in where the launch runs, or is at its limit for agent without force (UsagePort.Wall).
func (l *Launcher) mayRun(site *Site, m machine, agent, acct string, force bool) error {
	p := l.Ports
	if !l.loggedInOn(m, acct) {
		if site.Node != "" {
			r := refuse("account '%s' is not logged in%s.\nA human logs in there once (Handline never touches credentials).", p.Usage.Label(acct), l.onRunner(site.Node))
			r.noAccount = true
			return r
		}
		login, _ := p.Accounts.LoginCommand(acct)
		r := refuse("account '%s' is not logged in.\nA human has to do this once (Handline never touches credentials):\n\n  %s\n", p.Usage.Label(acct), login)
		r.noAccount = true
		return r
	}
	if w := p.Usage.Wall(acct, agent); w != nil && !force {
		reset := "None"
		if w.Reset != 0 {
			reset = fmt.Sprint(w.Reset)
		}
		return refuse("account '%s' is at %d%% of the %s limit - refusing to start.\nresets at %s; use --force to override", p.Usage.Label(acct), w.Pct, w.Label, reset)
	}
	// A stale reading not at the wall does not block a launch: the session about to start is the only thing that writes a fresh one.
	if st := p.Usage.Read(acct); st.Exists && st.Stale {
		age := "unknown age"
		if st.AgeS != nil {
			age = fmt.Sprintf("%ds", int(*st.AgeS))
		}
		site.warn("warning: account '%s' usage is %s old and may be out of date; the daemon will ask the endpoint about it on its next tick.", acct, age)
	}
	return nil
}

// launchBase is what a launch reads of the agent before its access is worked out.
type launchBase struct {
	exe, effort, preamble, memoryDir, chosen string
	version                                  *string
	cfg                                      team.Config
	mcpArg, mode                             []string
}

// readBase reads the vendor binary, the agent's settings, its context and memory folder, and its permission mode.
func (l *Launcher) readBase(site *Site, drv cli.Agent, agent string) (launchBase, error) {
	var b launchBase
	b.exe = site.Binary
	if site.RunnerCLIs != nil {
		installed := site.RunnerCLIs[drv.Name()]
		if installed.Path == "" {
			return b, refuse("cannot find %s on PATH on %s", drv.Name(), site.NodeName)
		}
		b.exe, b.version = installed.Path, &installed.Version
	}
	if b.exe == "" {
		b.exe = drv.Binary()
	}
	if b.exe == "" {
		return b, refuse("cannot find %s on PATH", drv.Name())
	}

	cfg, err := l.Roster.Read(agent)
	if err != nil {
		return b, err
	}
	b.cfg = cfg
	// Always pass effort explicitly: left unset it comes from whatever the environment carries.
	b.effort = l.effortOf(cfg)
	// The effort setting's Check at an agent is team.FieldProblem; lifecycle reaches no settingsreg, which reaches every agent tool.
	if why := team.FieldProblem("effort", b.effort); why != "" {
		return b, refuse("%s has effort=%s: %s", agentName(l.Q, agent), quote(b.effort), why)
	}
	b.effort = l.Roster.LaunchEffort(drv.Name(), cfg)

	mcpArg, mcpErr := l.mcpConfigArg()
	if mcpErr != "" {
		site.warn("warning: shared mcp config %s, skipping it", mcpErr)
	}
	b.mcpArg = mcpArg

	if b.preamble, err = l.ContextFor(agent); err != nil {
		return b, err
	}
	if b.memoryDir, err = l.MemoryDir(agent); err != nil {
		return b, err
	}
	if err := os.MkdirAll(b.memoryDir, 0o755); err != nil {
		return b, err
	}
	// A vendor with no auto mode never reads `trusted`.
	b.chosen = l.modeOf(agent, cfg)
	if b.chosen == team.DefaultMode {
		b.mode = drv.AutoModeArgv()
	} else {
		b.mode = drv.PermissionModeArgv(b.chosen)
	}
	if b.chosen != team.DefaultMode && len(b.mode) == 0 {
		site.warn("warning: agent '%s' has mode %s, but %s has no such mode - starting it as usual", agent, b.chosen, drv.Name())
	}
	return b, nil
}

// launchArgs is the session's argv: the vendor's launch line for the agent's settings and access, then its mode and the caller's own
// arguments; confined is what the session is kept from.
func (l *Launcher) launchArgs(site *Site, m machine, drv cli.Agent, agent string, extra []string, resuming bool) (argv []string, confined Confined, err error) {
	b, err := l.readBase(site, drv, agent)
	if err != nil {
		return nil, confined, err
	}
	cwd := site.Cwd
	if l.HookWorktree != nil && site.Node == "" {
		if err := l.HookWorktree(cwd, site.HlExe); err != nil {
			return nil, confined, err
		}
	}
	rules, err := access.RulesForLaunch(l.Q, l.Home, agent)
	if err != nil {
		return nil, confined, err
	}
	confined, err = l.Confinement(agent, cwd, drv)
	if err != nil {
		return nil, confined, err
	}
	sandboxed := l.Roster.SandboxOn(agent, b.cfg) || cli.AlwaysSandboxed(drv)
	if why := cli.SandboxRefusal(drv, b.exe, b.version); sandboxed && why != "" {
		if site.NodeName != "" {
			why = "on " + site.NodeName + ", " + why
		}
		return nil, confined, refuse("%s", why)
	}
	var allowWrite, allowDomains []string
	var cacheDir string
	var allowed team.SandboxAllowances
	if sandboxed {
		cfg, err := l.withSandboxGrants(agent, b.cfg, resuming)
		if err != nil {
			return nil, confined, err
		}
		allowed = team.SandboxAllowancesOf(cfg)
		allowWrite = append(l.SandboxAllowWrite(agent), allowed.Writes...)
		allowDomains, cacheDir = team.SandboxDomains(cfg), l.SandboxCacheDir(agent)
		for _, h := range l.remoteHosts(cwd) {
			if !slices.Contains(allowDomains, h) {
				allowDomains = append(allowDomains, h)
			}
			// The GitHub tool is built with Go, and on macOS fails its certificate check in the sandbox without this. Codex takes the same
			// flag as open network, so only Claude gets it from the remote.
			if h == "github.com" && drv.Name() != codex.Vendor {
				allowed.Cert = true
			}
			// A confined session cannot resolve a host for ssh, so its git reaches github.com over https, where the GitHub tool's credential helper signs in when the person has connected GitHub.
			confined.githubOverHTTPS = confined.githubOverHTTPS || h == "github.com"
		}
		if drv.Name() == codex.Vendor {
			confined.Hide = append(confined.Hide, l.codexRolloutDirs(m)...)
		}
	}
	var trusted []string
	if len(b.mode) > 0 && b.chosen == team.DefaultMode {
		trusted = l.TrustedEnvironment(cwd)
	}
	landPush := ""
	if team.Lands(l.held(agent).LandBy, agent) {
		landPush = gitrun.DefaultBranch(cwd) // a runner's folder is asked there
	}
	mcp := team.MCPConfigArgs(b.cfg)
	if drv.Name() == "codex" {
		site.codexSetup = true
		var shared []byte
		if len(b.mcpArg) > 0 {
			shared, _ = os.ReadFile(b.mcpArg[1])
		}
		var own string
		if len(mcp) > 0 {
			own = mcp[1]
		}
		var skipped int
		site.codexMCP, skipped = team.CodexMCPConfig(string(shared), own)
		if skipped > 0 {
			site.warn("warning: %d MCP server configuration(s) cannot be translated to Codex", skipped)
		}
	}
	argv = drv.LaunchArgv(b.exe, cli.LaunchArgs{
		Cwd: cwd, Model: modelOf(b.cfg), Effort: b.effort, Disallowed: l.disallowed(agent),
		MCPArgs:       append(b.mcpArg, mcp...),
		BinaryVersion: b.version, GitDir: confined.gitDir,
		Preamble: b.preamble, Hide: confined.Hide, AskRead: confined.AskRead,
		NoWrite: confined.NoWrite, NoWriteDirs: confined.NoWriteDirs, DenyWrite: confined.DenyWrite,
		MemoryDir: b.memoryDir, Trusted: trusted, Chrome: team.Chrome(b.cfg),
		SandboxOff:  !sandboxed,
		ReadAllow:   []string{filepath.Join(l.Home, "attachments")},
		AlwaysAllow: rules,
		LandPush:    landPush,
		AllowWrite:  allowWrite, AllowDomains: allowDomains, CacheDir: cacheDir, AddDirs: l.otherDesks(agent),
		WeakerNetwork: allowed.Cert, Excluded: allowed.Commands,
		LeanPrompt: leanPrompt,
	})
	return withMode(argv, b.mode, extra), confined, nil
}

// otherDesks is team.Roster.OtherDesks without the folders that are gone (Ports.FolderMissing).
func (l *Launcher) otherDesks(agent string) []string {
	var gone func(string) bool
	if l.Ports.FolderMissing != nil {
		gone = func(folder string) bool { return l.Ports.FolderMissing(agent, expandUser(folder)) }
	}
	return l.Roster.OtherDesks(agent, gone)
}

// Codex groups rollouts by date in a shared account. Keep the pool outside tool calls; Codex itself
// still reads and writes rollouts to resume and record sessions.
func (l *Launcher) codexRolloutDirs(m machine) []string {
	accounts := paths.ListAccounts(l.Home)
	if m.node != "" {
		accounts = slices.Sorted(maps.Keys(m.dirs))
	}
	var dirs []string
	for _, account := range accounts {
		if l.Ports.Vendors.AccountVendor(account) != codex.Vendor {
			continue
		}
		configDir := m.dirs[account]
		if m.node == "" {
			configDir = l.Ports.Vendors.ConfigDir(account)
		}
		if configDir != "" {
			dirs = append(dirs, filepath.Join(configDir, "sessions"), filepath.Join(configDir, "archived_sessions"))
		}
	}
	return dirs
}

// leanPrompt leaves the tools and skills no agent uses out of every session's fixed prompt, which each request pays for.
const leanPrompt = true

// noSilenceReminder keeps the CLI from asking a quiet session what it is doing: no person reads its text, so the answer is spent for nobody.
const noSilenceReminder = true

// withMode adds the permission mode, unless the caller passed its own, then the caller's own arguments.
func withMode(argv, mode, extra []string) []string {
	// The pair goes whole or not at all: a caller's own mode wins, and a lone value left behind would be read as the opening prompt.
	if len(mode) > 0 {
		own := false
		for _, x := range extra {
			if x == mode[0] || strings.HasPrefix(x, mode[0]+"=") {
				own = true
			}
		}
		if !own {
			argv = append(argv, mode...)
		}
	}
	return append(argv, extra...)
}

// LandingEnv marks, in the environment of a workspace's land_by agent's session, that its local checks are a landing run:
// tools/checkgate.py gives such a waiter the next free slot before any other.
const LandingEnv = "HANDLINE_LANDING"

// launchEnv is the session's environment: the person's, set for the account and the vendor, with what this machine's session needs.
func (l *Launcher) launchEnv(site *Site, m machine, drv cli.Agent, agent, acct string, confined Confined) (map[string]string, error) {
	from, err := l.personEnv(agent, site.Env)
	if err != nil {
		return nil, err
	}
	env := l.Ports.Accounts.EnvFrom(from, acct, agent)
	if env == nil {
		env = map[string]string{}
	}
	if site.Node != "" {
		env[team.ConfigDirEnv(drv.Name())] = m.dirs[acct] // the runner's own folder for the account (checked above)
	}
	delete(env, codex.DeniedToolsEnv)
	delete(env, LandingEnv)
	if team.Lands(l.held(agent).LandBy, agent) {
		env[LandingEnv] = "1"
	}
	disallowed := append(strings.Split(DisallowedTools, ","), l.held(agent).Deny...)
	for k, v := range drv.LaunchEnv(cli.LaunchEnvArgs{NoSilenceReminder: noSilenceReminder, Disallowed: disallowed}) {
		env[k] = v
	}
	if site.Node == "" {
		guardElectron(env)
	}
	if site.Node == "" && confined.mainRefs {
		leaveOriginHead(env) // only where origin/HEAD is among the files the session may not write (MainRefFiles)
	}
	seat, err := l.githubSeat(agent, site.Node)
	if err != nil {
		return nil, err
	}
	withGitHubSeat(l.Home, env, seat)
	if confined.githubOverHTTPS {
		githubOverHTTPS(env)
	}
	setGitMaintenanceConfig(env, "maintenance.auto", "false")
	setGitMaintenanceConfig(env, "gc.auto", "0")
	return env, nil
}

// githubOverHTTPS makes the session's git read both ssh forms of a github.com address as https, through its environment and never the
// repository's config, so a repository cloned over ssh still fetches and pushes in the sandbox, where ssh cannot resolve the host.
func githubOverHTTPS(env map[string]string) {
	for _, prefix := range []string{"git@github.com:", "ssh://git@github.com/"} {
		const key = "url.https://github.com/.insteadOf"
		have := false
		n, _ := gitConfigs(env)
		for i := range n {
			have = have || env[fmt.Sprintf("GIT_CONFIG_KEY_%d", i)] == key && env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", i)] == prefix
		}
		if !have {
			appendGitConfig(env, key, prefix)
		}
	}
}

// leaveOriginHead tells the session's git, through its environment and never the repository's config, not to touch origin/HEAD when
// it fetches (remote.origin.followRemoteHEAD never). A session may not write that ref (MainRefFiles); left to itself every fetch
// still tries, and says "error: cannot lock ref" before going on to succeed, which reads as a failure. The setting is added after
// those the environment already carries (GIT_CONFIG_COUNT), once; a count git itself would refuse is left as it is.
func leaveOriginHead(env map[string]string) {
	const key, value = "remote.origin.followRemoteHEAD", "never"
	n, ok := gitConfigs(env)
	if !ok {
		return
	}
	for i := range n {
		if env[fmt.Sprintf("GIT_CONFIG_KEY_%d", i)] == key && env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", i)] == value {
			return // inherited from a session launched the same way
		}
	}
	appendGitConfig(env, key, value)
}

// setGitMaintenanceConfig reuses the last matching option in the inherited
// environment. Git treats these option names as case-insensitive.
func setGitMaintenanceConfig(env map[string]string, key, value string) {
	count, ok := gitConfigs(env)
	if !ok {
		return
	}
	for index := count - 1; index >= 0; index-- {
		if strings.EqualFold(env[fmt.Sprintf("GIT_CONFIG_KEY_%d", index)], key) {
			env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", index)] = value
			return
		}
	}
	appendGitConfig(env, key, value)
}

// keepWhatItStartsWith keeps every session a launch starts: why, whether it resumes the old conversation (then its
// id is the one after --resume), and what it is given. Bookkeeping never blocks a launch.
func (l *Launcher) keepWhatItStartsWith(site *Site, agent string, extra []string, prompt, why, by, launched string, launches ...string) error {
	sid := resumeID(extra)
	resumed := sid != ""
	text, err := db.GetHandoff(l.Q, agent)
	if err != nil {
		return err
	}
	// what it is given is the handoff and the daemon's record under it (ContextFor), so the chat's handoff shows both
	if where, err := l.where(agent, text); err != nil {
		site.warn("hl launch: could not read where %s was: %v", agent, err)
	} else {
		text = strings.TrimSpace(text + "\n\n" + where)
	}
	if why == "" {
		why = "launch"
	}
	changed, lines, err := l.whatChanged(agent)
	if err != nil {
		site.warn("hl launch: could not read what changed for %s: %v", agent, err)
	}
	if from, to := l.ToolMoved(agent); from != to && !resumed {
		if err := l.noteToolMoved(agent, from, to); err != nil {
			site.warn("hl launch: could not keep that %s moved to %s: %v", agent, to, err)
		}
	}
	// who made the settings change is said once, by this start: a later change made on disk is not theirs. A change written after the
	// launch read its flags is not one it starts with: who made it stays, so the tick restarts for it.
	if l.flagsAsLaunched(agent, launched) {
		if err := db.SetMeta(l.Q, db.SettingsByMeta(agent), ""); err != nil {
			site.warn("hl launch: could not clear who changed %s's settings: %v", agent, err)
		}
	}
	changedLines := ""
	if len(lines) > 0 {
		b, _ := json.Marshal(lines)
		changedLines = string(b)
	}
	_, err = db.NoteSessionStart(l.Q, agent, why, resumed, sid, text, prompt, by, changed, changedLines, launches...)
	if err != nil {
		site.warn("hl launch: could not keep how %s was started: %v", agent, err)
	}
	return nil
}

// noteToolMoved keeps that agent's new conversation starts on tool to, moved from from, by who changed its settings.
func (l *Launcher) noteToolMoved(agent, from, to string) error {
	by, _, err := db.Meta(l.Q, db.SettingsByMeta(agent))
	if err != nil {
		return err
	}
	_, err = db.AddEvent(l.Q, agent, team.ToolMovedKind, db.KV{K: "from", V: from}, db.KV{K: "to", V: to}, db.KV{K: "by", V: by})
	return err
}

// Prepared is a launch ready to become the agent: the command line and the whole environment, as KEY=VALUE.
type Prepared struct {
	Launch     string
	Argv       []string
	Env        []string
	CodexMCP   string
	CodexSetup bool
	// Hold is set for a Chat session: hl launch runs Argv under the holder instead of becoming it.
	Hold *Hold
}

// Hold is what the holder of a Chat session is given: its socket, the lines that open the session, and what names the one answer it never keeps.
type Hold struct {
	Socket string
	Init   []string
	Secret string
}

// place is ChooseAccount and the hold of the slot it chose (wake_reserved, source launch) as one step under placeMu.
func (l *Launcher) place(m machine, agent string, resuming bool, account string) (string, error) {
	defer l.Placing()()
	acct := l.chooseOn(m, agent, resuming, account)
	if acct == "" {
		return "", nil
	}
	return acct, holdOn(l.Q, agent, acct, db.KV{K: "source", V: "launch"})
}

// holdOn holds a slot on acct for agent (wake_reserved), which usage counts until its Stop or a release. The agent gets its row first:
// the held slots are counted from agent_state.
func holdOn(q db.Q, agent, acct string, extra ...db.KV) error {
	if err := db.EnsureAgentState(q, agent); err != nil {
		return err
	}
	_, err := db.AddEventFor(q, agent, acct, "wake_reserved", append([]db.KV{{K: "account", V: acct}}, extra...)...)
	return err
}

// refused is err, with a refusal kept as launch_refused first.
func (l *Launcher) refused(agent string, err error) error {
	var r *Refusal
	if errors.As(err, &r) {
		if _, aerr := db.AddEvent(l.Q, agent, LaunchRefusedKind, db.KV{K: "why", V: r.Msg}, db.KV{K: "no_account", V: r.noAccount}); aerr != nil {
			return aerr
		}
	}
	return err
}

// dropHold lets a launch's slot go (hold_dropped) because it will not start.
func (l *Launcher) dropHold(agent string, why error) error {
	_, err := db.AddEvent(l.Q, agent, usage.HoldDroppedKind, db.KV{K: "why", V: why.Error()})
	return err
}

// Prepare builds the launch for site and keeps what it starts with (the session start, the handoff taken, the terminal, the account and
// the fingerprint); the caller locks the worktree and execs. It returns only a *Refusal, or an error when the launch cannot be built.
func (l *Launcher) Prepare(site *Site, agent string, extra []string, force bool, promptFile, account, why, by string) (got *Prepared, err error) {
	l.logouts.starting.RLock() // HoldLogout waits for this launch to be kept
	defer l.logouts.starting.RUnlock()
	if err := l.refuseOthersPane(site, agent); err != nil {
		return nil, err
	}
	// The record is read before Build reads the same settings into the command line: a change written in between is then one the record
	// lacks, which the tick applies, never one the record shows and the session lacks.
	rec, recErr := l.startRecord(agent, resumeID(extra) != "")
	argv, env, err := l.Build(site, agent, append([]string(nil), extra...), force, account)
	if err != nil {
		return nil, l.refused(agent, err) // Build let its own hold go
	}
	defer func() { // Build held a slot: a launch that fails past it lets the slot go
		if err != nil {
			if derr := l.dropHold(agent, err); derr != nil {
				err = errors.Join(err, derr)
			}
		}
	}()
	if site.Node == "" && !l.Tokens.Record(agent, site.PID) { // the proof this session is the agent's; before anything is used up
		return nil, l.refused(agent, refuse("the session of %s could not be recorded, so it is not started", agent))
	}
	prompt, tookPrompt := TakePrompt(promptFile)
	if promptFile != "" && !tookPrompt {
		return nil, l.refused(agent, refuse("the launch prompt is no longer available"))
	}
	wakeID := ""
	if tookPrompt {
		wake, lookupErr := db.WakeLaunchOf(l.Q, agent)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if wake != nil && filepath.Clean(promptFile) == wakePromptPath(l.Home, agent, wake.ID) {
			wakeID = wake.ID
		}
	}
	if promptFile == "" && resumeID(extra) == "" {
		if prompt, err = l.handLaunchPrompt(agent); err != nil {
			return nil, err
		}
	}
	launch := rand.Text()
	env["HANDLINE_LAUNCH"] = launch
	err = l.keepWhatItStartsWith(site, agent, extra, prompt, why, by, rec, launch)
	if err != nil {
		return nil, err // only the waiting handoff's read fails a launch; the rest of the bookkeeping warns
	}
	prepared := []db.KV{{K: "prompted", V: prompt != ""}, {K: "launch", V: launch}, {K: "node", V: site.Node}, {K: "resumes", V: resumeID(extra)}, {K: "account", V: env["HANDLINE_ACCOUNT"]}}
	if wakeID != "" {
		prepared = append(prepared, db.KV{K: "wake", V: wakeID})
	}
	if _, err := db.AddEvent(l.Q, agent, db.SessionPreparedKind, prepared...); err != nil {
		return nil, err
	}
	hold, err := l.chatHold(site, agent, prompt)
	if err != nil {
		return nil, err
	}
	runsChat := hold != nil
	if err := db.SetRunsChat(l.Q, agent, runsChat); err != nil {
		return nil, err
	}
	if hold != nil {
		argv = l.chatArgv(agent, argv)
		l.chatEnv(agent, env)
	} else if prompt != "" {
		drv, err := l.Ports.Vendors.ForAgent(agent)
		if err != nil {
			return nil, err
		}
		argv = append(argv, drv.PromptArgv(prompt)...)
	}
	if promptFile == "" {
		// A launch nobody is waiting on consumed the handoff Build put in the system prompt. The daemon's own wake passes a prompt file and
		// clears the row itself once the session has started, because a launch that dies must leave it for the fallback launch.
		if err := db.SetHandoff(l.Q, agent, ""); err != nil {
			return nil, err
		}
	}
	l.recordTerminal(site, agent, env["HANDLINE_ACCOUNT"], rec, recErr)
	if site.Node == "" {
		// The session names the branch its work merges into from origin/HEAD, so one that names no branch is given the repository's
		// default; one that names a branch is the repository's own word and stays. A runner's worktree is made with it.
		gitrun.NameOriginHead(site.Cwd)
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	flat := make([]string, 0, len(keys))
	for _, k := range keys {
		flat = append(flat, k+"="+env[k])
	}
	return &Prepared{Launch: launch, Argv: argv, Env: flat, Hold: hold, CodexMCP: site.codexMCP, CodexSetup: site.codexSetup}, nil
}

// refuseOthersPane refuses a launch from a pane the daemon opened for another agent: the pane is that agent's terminal, not ours to take.
func (l *Launcher) refuseOthersPane(site *Site, agent string) error {
	if l.Ports.PaneAgent == nil {
		return nil
	}
	handle := site.Handle
	if handle == "" {
		return nil
	}
	if owner := l.Ports.PaneAgent(handle); owner != "" && owner != agent {
		return fmt.Errorf("terminal %s was opened for %s; %s cannot be launched in it", handle, owner, agent)
	}
	return nil
}

// InOwnPane is whether process pid runs in the terminal the daemon opened for agent: the pane is stamped for exactly that agent, and pid
// is the pane's process or descends from it, by the kernel's word. What a caller says of itself proves neither.
func (l *Launcher) InOwnPane(agent, handle string, pid int) bool {
	if agent == "" || handle == "" || l.Tokens == nil || l.Ports.PaneAgent == nil || l.Ports.PanePid == nil ||
		l.Ports.PaneAgent(handle) != agent {
		return false
	}
	pane := l.Ports.PanePid(handle)
	for depth := 0; depth < 64 && pane > 1 && pid > 1; depth++ { // a process whose parent is gone hangs under pid 1, not the pane
		if pid == pane {
			return true
		}
		p, ok := l.Tokens.Lookup(pid)
		if !ok {
			return false
		}
		pid = p.PPid
	}
	return false
}

// handLaunchPrompt starts the first turn of a fresh session a person launched: without one it sits at an empty prompt, and the daemon
// types nothing to an agent whose task is already in hand.
func (l *Launcher) handLaunchPrompt(agent string) (string, error) {
	handoff, err := db.GetHandoff(l.Q, agent)
	if err != nil {
		return "", err
	}
	if handoff != "" {
		return "This is a fresh session. Your handoff is in your system prompt above; pick the task back up from it.", nil
	}
	tid, held, err := db.CurrentTask(l.Q, agent)
	if err != nil || !held {
		return "", err
	}
	return fmt.Sprintf("This is a fresh session and your context is empty. You hold T%d: read it with `hl task show T%d` and carry on with it.", tid, tid), nil
}

// startRecord is the launch record (launch_parts) of a launch about to be built.
func (l *Launcher) startRecord(agent string, resumed bool) (string, error) {
	rec, err := l.LaunchRecord(agent)
	if resumed { // the resumed conversation keeps the prompt it began with: its record keeps those parts
		var row *db.AgentState
		if row, err = db.GetAgentState(l.Q, agent); err == nil && row != nil {
			rec, err = l.resumeRecord(agent, row.LaunchParts.String)
		}
	}
	return rec, err
}

// flagsAsLaunched says the agent's flags (every part but the prompt parts and the team rules) are still those of the launch record rec;
// false when either cannot be read.
func (l *Launcher) flagsAsLaunched(agent, rec string) bool {
	old := db.LaunchPartsOf(rec)
	if old == nil {
		return false
	}
	now, err := l.FingerprintParts(agent)
	if err != nil {
		return false
	}
	for k, v := range now {
		if slices.Contains(PromptParts, k) || k == rulesPart {
			continue
		}
		var was string
		if json.Unmarshal(old[k], &was) != nil || was != v {
			return false
		}
	}
	return true
}

// worksIn is whether folder, the working folder of the terminal a launch runs in, may be recorded as agent's work folder: a checkout of
// its workspace's repository (the repository itself or another worktree of it). A launch on another machine is not read here, and the
// agent with no workspace folder has nothing to compare with.
func (l *Launcher) worksIn(site *Site, agent, folder string) bool {
	repo := l.Roster.RepoOf(agent)
	if site.Node != "" || repo == "" {
		return true
	}
	if fi, err := os.Stat(repo); err != nil || !fi.IsDir() { // no folder here to compare with
		return true
	}
	if worktreelock.Real(folder) == worktreelock.Real(repo) {
		return true
	}
	common := func(dir string) string {
		r := gitrun.Run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if r.RC != 0 {
			return ""
		}
		return worktreelock.Real(strings.TrimSpace(r.Stdout))
	}
	c := common(folder)
	return c != "" && c == common(repo)
}

// recordTerminal remembers where we are about to become the agent: the terminal, the account, and rec, the launch record startRecord
// read before Build. The host puts the handle in the environment of every terminal it launches, and this is the only moment it can be
// seen. A handle or worktree carrying a control byte is refused, not rewritten.
func (l *Launcher) recordTerminal(site *Site, agent, acct, rec string, recErr error) {
	handle, wt := site.Handle, site.WorktreeID
	if handle != "" && textsafe.HasUnsafe(handle) {
		handle = ""
	}
	if wt != "" && textsafe.HasUnsafe(wt) {
		wt = ""
	}
	if handle == "" && acct == "" {
		return
	}
	err := func() error {
		if handle != "" {
			if wt != "" && !l.worksIn(site, agent, wt) {
				// The terminal's folder is not where the agent works (a home folder the person opened a terminal in): the folder on
				// record stays, and the terminal is recorded without it.
				wt = ""
				if row, err := db.GetAgentState(l.Q, agent); err == nil && row != nil {
					wt = row.Worktree.String
				}
			}
			if err := sessionstate.Terminal(l.Q, agent, handle, wt); err != nil {
				return err
			}
			if recErr != nil {
				return recErr
			}
			if err := db.SetLaunchParts(l.Q, agent, rec); err != nil {
				return err
			}
		}
		if acct != "" {
			return db.SetAccount(l.Q, agent, acct, "")
		}
		return nil
	}()
	if err != nil {
		// Not silent: with no fingerprint on record the daemon relaunches this session at every wake.
		site.warn("hl launch: could not record this launch for %s: %v", agent, err)
	}
}
