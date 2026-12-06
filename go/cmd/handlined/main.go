// Command handlined is the Go daemon: one binary, its version the git sha it was built from.
package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/accounts/usagepoll"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/data/homeinit"
	"github.com/handline/handline/go/internal/compose"
	"github.com/handline/handline/go/internal/daemon"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/internal/webtab"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/sessiontoken"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// resolveHome refuses the default home unless it was asked for: this daemon does not yet guard the real
// home against a build that is not the installed one, so nothing starts on it by accident. -home naming the
// real home is refused the same way.
func resolveHome(flagHome string, allowReal bool) (string, error) {
	if flagHome != "" {
		if !allowReal && isRealHome(flagHome) {
			return "", fmt.Errorf("-home %s is the real handline home (-allow-real-home starts on it)", flagHome)
		}
		return flagHome, nil
	}
	if !allowReal {
		return "", fmt.Errorf("-home is required while the daemon is in development (-allow-real-home uses %s)", paths.Home())
	}
	return paths.Home(), nil
}

// realPath is p with links followed, through its nearest ancestor that exists.
func realPath(p string) string {
	p = filepath.Clean(p)
	for rest := ""; ; {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, rest)
		}
		rest, p = filepath.Join(filepath.Base(p), rest), parent
	}
}

// isRealHome is whether p is, or is inside, the user's ~/.handline, by the account's home directory and not the
// test root's stand-in for it.
func isRealHome(p string) bool {
	u, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	p, real := realPath(p), realPath(filepath.Join(u, ".handline"))
	return p == real || strings.HasPrefix(p, real+string(filepath.Separator))
}

// missingTools logs, one line each, which of the tools agents are run with this machine lacks; daemon.status serves the same list.
func missingTools(claude string) {
	for _, m := range reads.MissingTools(claude) {
		log.Printf("handlined: %s not found: no agent can start (%s)", m.Tool, m.Fix)
	}
}

// fromParts gives the daemon what the composed parts serve: why a queued line waits, the sleep lock, the session methods (on ccfg as
// OnOpen leaves it), the wait before the database closes, and the agents' context figures.
func fromParts(cfg *daemon.Config, parts *compose.Parts, ccfg *compose.Config) {
	cfg.Delivery = parts.Delivery()
	cfg.KeepAwake = parts.KeepAwake
	cfg.Session = func() *sessionrpc.Env { return parts.SessionRPC(*ccfg) }
	cfg.BeforeClose = parts.Wait
	cfg.Context = parts.Context
	cfg.ChatPort = parts.ChatPort
	cfg.PromptChanged = parts.RefreshView
	if cfg.Screens != nil {
		cfg.Screens.Changed = parts.RefreshView
	}
	cfg.OnPrompts = parts.SetPrompts
	cfg.Held = parts.HeldPorts
}

// shareLoad has the daemon and the agent views read one process tracker: the daemon serves its load, the views carry its servers, and
// the load gate and the memory cap read its machine and each agent's memory. The
// daemon's web tabs are the tick's too, whose held retire lets go of a tab.
func shareLoad(cfg *daemon.Config, ccfg *compose.Config) {
	cfg.Load = &procload.Tracker{Home: ccfg.Home, Log: func(s string) { log.Print(s) }}
	ccfg.Servers, ccfg.Machine, ccfg.AgentsMemory = cfg.Load.ServersOf, cfg.Load.LatestMachine, cfg.Load.AgentsMemory
	cfg.Screens = &screenpipe.Hub{}
	ccfg.Screens = cfg.Screens.Sources
	cfg.WebTabs = webtab.New()
	ccfg.Gone = cfg.WebTabs.Gone
}

func main() {
	home := flag.String("home", "", "the handline home (required while the daemon is in development)")
	allowReal := flag.Bool("allow-real-home", false, "with no -home, use the default home, which a running install uses")
	db := flag.String("db", "", "database file (default: <home>/db.sqlite)")
	sock := flag.String("socket", "", "local socket (default: <home>/daemon.sock)")
	listen := flag.String("listen", "", "address for the network listener; off when empty. With no -cert, :PORT binds the VPN interface address (100.64.0.0/10)")
	cert := flag.String("cert", "", "certificate for the network listener (with -key); with neither it serves plain HTTP, on a VPN interface or loopback only")
	key := flag.String("key", "", "private key for the network listener")
	serveFDs := flag.String("serve-fds", "", "comma-separated file descriptors of connections already open (socketpairs "+
		"made by the parent, for a run where no socket can be bound); each is served and no socket file is made")
	web := flag.String("web", "", "the built web UI to serve on the listener's own origin; empty serves none")
	addressesHome := flag.String("addresses-home", "", "the home whose network_addresses the network listener serves, when not -home's (a cluster engine follows its Mac's own daemon)")
	advertise := flag.String("advertise", "", "the host:port a pairing code names, when it differs from -listen (a host name, or a proxy in front)")
	serveNetFDs := flag.String("serve-net-fds", "", "like -serve-fds, but each connection is served as one of the network listener's "+
		"(past TLS), so it is unpaired until a device token says otherwise; needs -listen")
	claude := flag.String("claude", "", "the claude binary the usage poll and the plan reads run: with it the daemon builds its agent side (the lifecycle, the session methods, the supervisor's ports, and with -terminal-tick the policy tick); empty runs none")
	terminalTick := flag.Bool("terminal-tick", true, "run the policy tick over the terminal agents too, reading their sessions from <config dir>/sessions/<pid>.json (it wakes, closes, restarts and hands off their sessions); the tick needs -claude and also reads every account's usage and token log. Off also stops the stream's watcher, which runs without -claude too")
	notifiedNeedsYou := flag.Bool("notification-needs-you", true, "with -claude: a permission prompt Claude Code's Notification hook reports as unanswered raises the agent's needs-you card, until the agent moves on")
	founderTyped := flag.Bool("founder-typed", true, "with -claude and -turns-from-hooks: the founder's own messages to a terminal agent are typed into its terminal as its person's prompt (it answers with hl say); one that cannot be typed then, and everything else, goes through the peer inbox. -founder-typed=false sends them all through the inbox")
	turnsFromHooks := flag.Bool("turns-from-hooks", true, "tell whether a terminal agent is mid-turn or has background work from its hooks and transcript instead of its screen; the screen is still read where no hook has said")
	showVersion := flag.Bool("version", false, "print the git sha this binary was built from")
	exitWithStdin := flag.Bool("exit-with-stdin", false, "stop when stdin closes: the app that started this daemon holds the other end of a pipe, so its quit, crash or kill -9 stops the daemon too (agents keep running in their terminals)")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Sha)
		return
	}
	paths.UseCarriedTools()
	if agent := leaveAgentSession(); agent != "" {
		log.Printf("handlined: started from %s's session; dropped its agent variables", agent)
	}
	homeDir, err := resolveHome(*home, *allowReal)
	if err != nil {
		log.Fatalf("handlined: %v", err)
	}
	if m, ok := joined.Of(homeDir); ok && m.Version != version.Sha {
		if kept := runner.KeptBuild(homeDir, m.Version); kept != "" && !sameFile(kept) { // the master's build it took
			log.Printf("handlined: the master runs Handline %s, which this home keeps: starting on it", m.Version)
			startAgain(kept)
		}
	}
	if err := homeinit.Setup(homeDir, paths.HlExe(), func(f string, a ...any) { log.Printf("handlined: "+f, a...) }); err != nil {
		log.Printf("handlined: setting the home up failed (run `hl init` to see why): %v", err)
	}
	if m, ok := joined.Of(homeDir); ok {
		door := func() *runner.Door { // read again at each heartbeat: an address can change
			d, err := daemon.OwnDoor(daemon.Config{Home: homeDir, Listen: *listen, CertFile: *cert, KeyFile: *key, Advertise: *advertise,
				AddressesHome: *addressesHome})
			if err != nil {
				log.Printf("handlined: no network door, so this machine is not made the master: %v", err)
			}
			return d
		}
		if exe, again := runRunner(homeDir, accountsHome(), *db, *sock, *claude, m, door, *exitWithStdin); again {
			startAgain(exe)
		}
		return
	}
	cfg := daemon.Config{Home: homeDir, DBFile: *db, SocketFile: *sock, Listen: *listen, CertFile: *cert, KeyFile: *key, Log: log.Printf,
		WebDir: *web, Advertise: *advertise, AddressesHome: *addressesHome, EnsureFounderKey: sessiontoken.New(homeDir).EnsureFounderKey, BoardCopy: true,
		Watch: *terminalTick} // a board's changes reach the stream with or without the agent side (-claude)
	work, stopWork := context.WithCancel(context.Background()) // the tick runs only while work is not done
	tickEnded := make(chan struct{})                           // closed once the tick has returned, or is not to run
	cfg.StopWork = func() {
		stopWork()
		<-tickEnded
	}
	var tracker *turns.Tracker
	if *turnsFromHooks {
		tracker = &turns.Tracker{Log: log.Printf}
		cfg.Turns = tracker
	}
	var tk *compose.Tick                                     // the policy tick, once built
	releaseAwake, handOverAwake := func() {}, func() {}      // the sleep lock taken at start: let go with no tick, or bridged at stop
	var startTick func(stop context.Context) <-chan struct{} // set when the policy tick is on: runs it until stop is done, answers when it has returned
	if *claude != "" {
		missingTools(*claude)
		cfg.Claude = *claude
		if *founderTyped && !*turnsFromHooks {
			log.Printf("handlined: founder chat goes through the inbox: -founder-typed takes effect only with -turns-from-hooks")
		}
		ccfg := compose.Config{Home: homeDir, Log: log.Printf, CLI: *claude, NotifiedNeedsYou: *notifiedNeedsYou, FounderTyped: *founderTyped && *turnsFromHooks}
		if root, _ := paths.Getenv("TEST_ROOT"); root != "" {
			// a scratch daemon (a live run): its agents' hl and hooks reach it, not the real home's daemon
			ccfg.Env = []string{"HANDLINE_HOME=" + homeDir, "HANDLINE_TEST_ROOT=" + root}
		}
		if tracker != nil {
			ccfg.Turns = tracker
		}
		shareLoad(&cfg, &ccfg)
		parts := compose.New(ccfg)
		parts.HoldAwake()
		releaseAwake, handOverAwake = parts.ReleaseAwake, parts.HandOverAwake
		fromParts(&cfg, parts, &ccfg)
		cfg.Transcripts = true
		cfg.OnOpen = func(db *sql.DB, env *supervisor.Env, runners *nodes.Registry) {
			parts.Bind(db, env)
			if err := compose.RetryStartStalls(db, log.Printf); err != nil {
				log.Printf("clearing the start and wake stalls to try again: %v", err)
			}
			ccfg.DB, ccfg.Nodes = db, runners
			env.Ports = parts.SupervisorPorts(parts.Lifecycle(ccfg, compose.LifecycleConfig{Env: env}))
			parts.SettlePeerSends(env.Ports.Agents)
			if *terminalTick {
				startTick = func(stop context.Context) <-chan struct{} {
					compose.CheckRepos(db, homeDir, env, log.Printf) // with the tick that would start the agents
					tk = parts.Tick(ccfg, compose.TickConfig{Stop: stop.Done(), Why: func() string { return causeOf(stop) }, Terminals: *terminalTick})
					return tk.Start()
				}
			}
		}
	}
	if cfg.DBFile == "" {
		cfg.DBFile = paths.DBFile(homeDir)
	}
	if cfg.SocketFile == "" && *serveFDs == "" && *serveNetFDs == "" {
		cfg.SocketFile = paths.SocketFile(homeDir)
	}
	descriptors := func(flagName, list string) []int {
		var fds []int
		for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' }) {
			n, err := strconv.Atoi(f)
			if err != nil {
				log.Fatalf("handlined: -%s: %q is not a descriptor", flagName, f)
			}
			fds = append(fds, n)
		}
		return fds
	}
	fds, netFDs := descriptors("serve-fds", *serveFDs), descriptors("serve-net-fds", *serveNetFDs)
	d, err := daemon.Start(cfg)
	if err != nil {
		log.Fatalf("handlined: %v", err)
	}
	for _, fd := range fds {
		if err := d.ServeFile(os.NewFile(uintptr(fd), "inherited")); err != nil {
			log.Fatalf("handlined: fd %d: %v", fd, err)
		}
	}
	for _, fd := range netFDs {
		if err := d.ServeNetFile(os.NewFile(uintptr(fd), "inherited")); err != nil {
			log.Fatalf("handlined: fd %d: %v", fd, err)
		}
	}
	defer housekeeping.DumpStacksOnUSR1()() // kill -USR1 <pid>: every goroutine's stack, in the err log
	// kill -USR2 <pid>: a CPU profile of the next 30 s, under the home's logs
	defer housekeeping.ProfileCPUOnUSR2(filepath.Join(homeDir, "logs"), func(s string) { log.Print(s) })()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *exitWithStdin {
		ctx = untilClosed(ctx, os.Stdin)
	}
	<-d.Checked() // the owner's other machines were asked whether one is master above this one: no timer fires before
	tickCtx, stopTick := context.WithCancel(ctx)
	context.AfterFunc(work, stopTick)
	devRestart := make(chan struct{}) // closed when the tick ended by itself: dev mode found a changed executable
	if startTick != nil && work.Err() == nil && !closed(d.StartAgain()) {
		done := startTick(tickCtx)
		go func() {
			<-done
			if tk.Restarting() {
				close(devRestart)
			}
			close(tickEnded)
		}()
	} else {
		releaseAwake() // no tick would ever let it go
		close(tickEnded)
	}
	select {
	case <-ctx.Done():
	case <-devRestart:
	case <-d.StartAgain():
	}
	stopTick()
	<-tickEnded // the tick in hand finishes before the database closes: a wake or a close is not cut off in the middle
	handOverAwake()
	d.Stop(daemon.StopLimit, os.Stderr, ctx.Err() != nil, os.Exit)
	if ctx.Err() != nil {
		return
	}
	if tk != nil && tk.Restarting() { // the lock and the database are given up, as a clean exit gives them up
		if err := tk.Restart(); err != nil {
			log.Fatalf("handlined: dev-mode restart: %v", err)
		}
	}
	if closed(d.StartAgain()) {
		startAgain("")
	}
}

// closed is whether c is closed.
func closed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// startAgain runs exe ("" for this executable) with the same arguments, in this process; another exe is a build its hl beside it
// serves (HANDLINE_BIN). It returns only when that fails.
func startAgain(exe string) {
	var err error
	env := os.Environ()
	if exe == "" {
		exe, err = os.Executable()
	} else {
		env = append(slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "HANDLINE_BIN=") }),
			"HANDLINE_BIN="+filepath.Join(filepath.Dir(exe), "hl"))
	}
	if err == nil {
		log.Printf("handlined: starting again as what this machine is now")
		err = syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), env)
	}
	log.Fatalf("handlined: start again: %v", err)
}

// sameFile is whether path is this executable.
func sameFile(path string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	a, errA := os.Stat(exe)
	b, errB := os.Stat(path)
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// causeOf names what ended ctx ("terminated signal received", "stdin closed"), "" while it runs.
func causeOf(ctx context.Context) string {
	if c := context.Cause(ctx); c != nil {
		return c.Error()
	}
	return ""
}

// untilClosed is ctx, also done once r reads to its end: the owner's end of the pipe is gone, so the daemon stops as it does on SIGTERM.
func untilClosed(ctx context.Context, r io.Reader) context.Context {
	ctx, cancel := context.WithCancelCause(ctx)
	go func() {
		io.Copy(io.Discard, r)
		log.Print("handlined: stdin closed, so the app that owns this daemon is gone: stopping")
		cancel(errors.New("stdin closed"))
	}()
	return ctx
}

// leaveAgentSession drops the agent variables a daemon started from an agent's session inherits, and names that agent ("" for none).
func leaveAgentSession() string {
	agent, _ := paths.Getenv("AGENT")
	for _, k := range []string{"HANDLINE_AGENT", "HANDLINE_ACCOUNT"} {
		os.Unsetenv(k)
	}
	return agent
}

// accountsHome is HANDLINE_ACCOUNTS_HOME, the home whose account folders a runner's sessions log in with when not its own: a cluster
// engine uses its Mac's own logins. A variable, not a flag: a runner starting again on an older master build keeps its arguments.
func accountsHome() string {
	h, _ := paths.Getenv("ACCOUNTS_HOME")
	if h == "" {
		return ""
	}
	if abs, err := filepath.Abs(h); err == nil {
		return abs
	}
	return h
}

// runRunner is a home that joined a master: runner mode, which keeps no board. The board it ran alone on is set aside first, unchanged.
// door is where it would serve as master; accounts is the home whose logins it uses ("" for its own). again is true when it must start
// again on exe: "" (made the master), or the master's build.
func runRunner(home, accounts, dbFile, sock, claude string, m joined.Master, door func() *runner.Door, exitWithStdin bool) (exe string, again bool) {
	single := lock.TakeSingleton(home, "daemon")
	if single == nil {
		log.Fatalf("handlined: another daemon holds this home: not starting a second")
	}
	defer single.Release()
	if dbFile == "" {
		dbFile = paths.DBFile(home)
	}
	if err := daemon.SetBoardAside(home, dbFile, time.Now()); err != nil {
		log.Fatalf("handlined: set the board aside for the master: %v", err)
	}
	if sock == "" {
		sock = paths.SocketFile(home)
	}
	sessiontoken.New(home).EnsureFounderKey()
	tm, ok := agenthost.Current(home).(runner.Terminals)
	if !ok {
		log.Fatalf("handlined: the terminal host %s cannot run a runner's sessions", agenthost.TerminalName(home))
	}
	if claude == "" {
		claude, _ = exec.LookPath("claude") // the one its agents run: a runner is not started with -claude
	}
	var meter runner.Meter
	if claude != "" {
		meter = &usagepoll.Meter{Home: cmp.Or(accounts, home), Claude: claude}
	}
	r, err := runner.Start(runner.Config{Home: home, AccountsHome: accounts, Socket: sock, Sha: version.Sha, Master: m, Term: tm, Log: log.Printf, Meter: meter,
		DBFile: dbFile, Door: door})
	if err != nil {
		log.Fatalf("handlined: runner: %v", err)
	}
	log.Printf("handlined: runner mode: no board; the master is %s", m.Addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if exitWithStdin {
		ctx = untilClosed(ctx, os.Stdin)
	}
	select {
	case <-ctx.Done():
	case <-r.Promoted():
	case <-r.Again():
		exe = r.AgainExe()
	}
	r.Close()
	single.Release() // before the start again, which takes it as master
	return exe, ctx.Err() == nil
}
