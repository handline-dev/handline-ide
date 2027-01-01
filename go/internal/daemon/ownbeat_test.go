package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
)

// aloneMaster is a master with no other machine, whose one CLI is claude, with bob closed and ann mid-turn here, at a CPU limit of 50%.
// burn samples its load after five seconds at pct of the whole machine.
func aloneMaster(t *testing.T, refresh ...func()) (d *Daemon, burn func(pct float64)) {
	t.Helper()
	dir, err := os.MkdirTemp("", "hl") // short: a socket's path is bounded
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	used, at := 0.0, int64(1000)
	// The daemon samples at its start and each few seconds, by the real clock: its first sample is held to the end, so only burn's count.
	var held atomic.Bool
	holding, release := make(chan struct{}), make(chan struct{})
	table := func() ([]procload.Raw, error) {
		if held.CompareAndSwap(false, true) {
			close(holding)
			<-release
			return nil, errors.New("the test is over")
		}
		return []procload.Raw{{PID: 900, PPID: 1, CPUSecs: used, Start: 1, Cmd: "burn"}}, nil
	}
	var refreshAgents func()
	if len(refresh) > 0 {
		refreshAgents = refresh[0]
	}
	d, err = Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"), Auth: fakeAuth{home: dir}, RefreshAgents: refreshAgents,
		Load: &procload.Tracker{
			Table:   table,
			Listen:  func() ([]procload.Listener, error) { return nil, nil },
			Machine: func() (sysres.Machine, error) { return sysres.Machine{}, nil },
			Disk:    func(string) (int64, int64, error) { return 0, 0, nil },
		}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	t.Cleanup(func() { close(release) })
	<-holding
	storetest.Exec(t, d.db, "INSERT OR IGNORE INTO nodes(id, joined_at) VALUES(?, 1)", d.nodes.Self)
	for _, q := range []sqltext.SQL{
		"UPDATE nodes SET cpu_limit_pct = 50",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/shop', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1), (2, 1, 'ann', 'p1', 1)",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a2', 'RUNNING', 1, 'hl-a2')",
	} {
		storetest.Exec(t, d.db, q)
	}
	burn = func(pct float64) {
		t.Helper()
		at += 5
		used += 5 * pct / 100 * float64(runtime.NumCPU())
		if err := d.load.Sample(at); err != nil {
			t.Fatal(err)
		}
	}
	burn(0) // the first sample has nothing to measure CPU from
	return d, burn
}

func TestMasterRefreshesAgentsAfterItsNewCLILook(t *testing.T) {
	var current atomic.Pointer[Daemon]
	seen := make(chan string, 10)
	d, _ := aloneMaster(t, func() {
		if daemon := current.Load(); daemon != nil {
			seen <- daemon.ownLook().versions["claude"]
		}
	})
	current.Store(d)
	bin := filepath.Join(d.cfg.Home, "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'Claude 1.0.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.lookAgain()
	for len(seen) > 0 {
		<-seen
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'Claude 22.0.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.lookAgain()
	select {
	case version := <-seen:
		if version != "22.0.0" {
			t.Fatalf("view refreshed before the new look: %q", version)
		}
	default:
		t.Fatal("no agent refresh after the new look")
	}
}

func TestCLIActionChangesTellNodesAndRefreshAgents(t *testing.T) {
	var refreshed atomic.Int64
	d, _ := aloneMaster(t, func() { refreshed.Add(1) })
	var before int
	if err := d.db.QueryRow("SELECT COUNT(*) FROM stream_log WHERE type='nodes.changed'").Scan(&before); err != nil {
		t.Fatal(err)
	}
	d.cliUpdates().Changed("r1", "codex")
	var after int
	if err := d.db.QueryRow("SELECT COUNT(*) FROM stream_log WHERE type='nodes.changed'").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before+1 || refreshed.Load() == 0 {
		t.Fatalf("events %d -> %d, refreshes %d", before, after, refreshed.Load())
	}
}

// On a cluster of one machine no heartbeat writes a row, so the look made while node.status is followed tells what stops its agents: once
// when its CPU limit, an account's pause or a session changes it, and never while it is the same.
func TestTheMastersBlockersChangingTellNodesChangedOnce(t *testing.T) {
	d, burn := aloneMaster(t)
	var paused atomic.Bool
	d.nodes.StartsOn = func(string, string) (ok bool, off team.AccountOff) {
		if paused.Load() {
			return false, team.AccountOff{Cause: team.OffPaused, Why: "paused", Account: "acct"}
		}
		return true, team.AccountOff{}
	}
	read := func() string {
		var kinds []string
		for _, b := range d.readsEnv().NodeBlockers(d.nodes.Self, []string{"a1", "a2"}).([]placement.Blocker) {
			kinds = append(kinds, b.Kind+" "+strings.Join(b.Agents, ","))
		}
		return strings.Join(kinds, "; ")
	}
	told := func() (n int) {
		t.Helper()
		if err := d.db.QueryRow("SELECT COUNT(*) FROM stream_log WHERE type = 'nodes.changed'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// tells checks that the next look tells want times, the one after it nothing, and that a reader then reads row.
	tells := func(what string, want int, row string) {
		t.Helper()
		before := told()
		d.lookAgain()
		if n := told() - before; n != want {
			t.Fatalf("%s: told %d times, want %d", what, n, want)
		}
		if got := read(); got != row {
			t.Fatalf("%s: the row reads %q, want %q", what, got, row)
		}
		d.lookAgain()
		if n := told() - before; n != want {
			t.Fatalf("%s: told again with nothing changed", what)
		}
	}
	burn(90)
	if got := read(); got != "load " {
		t.Fatalf("at its CPU limit: %q", got)
	}
	tells("nothing since the read", 0, "load ")
	burn(10)
	tells("back under its CPU limit", 1, "")
	paused.Store(true)
	tells("the account paused", 1, "login a1")
	storetest.Exec(t, d.db, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, 'hl-a1')")
	tells("bob's session opened", 1, "login ")
	storetest.Exec(t, d.db, "UPDATE agent_state SET closed_at = 5 WHERE agent = 'a1'")
	tells("bob's session closed", 1, "login a1")
	paused.Store(false)
	tells("the account resumed", 1, "")

	paused.Store(true)
	read()
	paused.Store(false)
	tells("changed and back between two looks, with a read in between", 1, "")
}

// The level the master's own sampler reads reaches its placement: under memory pressure a machine under its CPU limit is busy, and a
// normal level again tells that it no longer is.
func TestTheMastersMemoryPressureIsItsLoad(t *testing.T) {
	d, burn := aloneMaster(t)
	var level atomic.Int32 // set before the next sample: the daemon's own sampler is held in its first
	d.load.Machine = func() (sysres.Machine, error) { return sysres.Machine{Pressure: int(level.Load())}, nil }
	rows := func() (out string) {
		for _, b := range d.readsEnv().NodeBlockers(d.nodes.Self, []string{"a1", "a2"}).([]placement.Blocker) {
			if b.Kind == placement.BlockLoad {
				out += b.Text
			}
		}
		return out
	}
	level.Store(2)
	burn(10)
	if got := rows(); got != "Under memory pressure" {
		t.Fatalf("at warning: %q", got)
	}
	level.Store(1)
	burn(10)
	if got := rows(); got != "" {
		t.Fatalf("normal again: %q", got)
	}
}
