// The runner side of handlined: a home that joined a master runs as its runner, and starts again as what the machine is now.
package main

import (
	"cmp"
	"context"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/accounts/usagepoll"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/internal/daemon"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// installedExe (HANDLINE_INSTALLED_EXE) is the handlined this process started as before it started again on another build.
const installedExe = "INSTALLED_EXE"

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
		if _, ok := paths.Getenv(installedExe); !ok {
			if self, err := os.Executable(); err == nil {
				env = append(env, "HANDLINE_"+installedExe+"="+self)
			}
		}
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

// runnerMeter reads the usage of home's accounts: a Claude one's by running claude, a Codex one's from its own files with none.
func runnerMeter(home, claude string) runner.Meter {
	if claude == "" {
		claude, _ = exec.LookPath("claude") // the one its agents run: a runner is not started with -claude
	}
	return &usagepoll.Meter{Home: home, Claude: claude}
}

// runRunner is a home that joined a master: runner mode, which keeps no board. The board it ran alone on is set aside first, unchanged.
// door is where it would serve as master; accounts is the home whose logins it uses ("" for its own). again is true when it must start
// again on exe: "" (made the master), or the master's build.
func runRunner(home, accounts, dbFile, sock, claude, listen string, m joined.Master, door func() *runner.Door, exitWithStdin bool) (exe string, again bool) {
	single := lock.TakeSingleton(home, "daemon")
	if single == nil {
		log.Fatalf("handlined: another daemon holds this home: not starting a second")
	}
	defer single.Release()
	if dbFile == "" {
		dbFile = paths.DBFile(home)
	}
	if err := daemon.SetBoardAside(home, dbFile, time.Now()); err != nil {
		log.Fatalf("handlined: set the board aside for the main computer: %v", err)
	}
	if sock == "" {
		sock = paths.SocketFile(home)
	}
	sessiontoken.New(home).EnsureFounderKey()
	tm, ok := agenthost.Current(home).(runner.Terminals)
	if !ok {
		log.Fatalf("handlined: the terminal host %s cannot run a runner's sessions", agenthost.TerminalName(home))
	}
	r, err := runner.Start(runner.Config{Home: home, AccountsHome: accounts, Socket: sock, Sha: version.Sha, Master: m, Term: tm, Log: log.Printf, Meter: runnerMeter(cmp.Or(accounts, home), claude),
		DBFile: dbFile, Door: door, Listen: listen, MacAsks: true})
	if err != nil {
		log.Fatalf("handlined: runner: %v", err)
	}
	log.Printf("handlined: runner mode: no board; the main computer is %s", m.Addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if exitWithStdin {
		ctx = untilClosed(ctx, os.Stdin)
	}
	left := false
	select {
	case <-ctx.Done():
	case <-r.Promoted():
	case <-r.Again():
		exe = r.AgainExe()
	case <-r.Left():
		left = true
	}
	r.Close()
	if left {
		exe, _ = paths.Getenv(installedExe) // off the master's build it took, back to the one installed
		if err := runner.Leave(home, exe); err != nil {
			log.Fatalf("handlined: the cluster that removed this machine is not all dropped from this home: %v", err)
		}
	}
	single.Release() // before the start again, which takes it as master
	return exe, ctx.Err() == nil
}
