package daemon

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/chatport/chatfake"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/clustertest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/workcopy"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// A master and a runner, each with its own home: the runner links itself to the master with its device token; the master opens a
// terminal on it and reads its screen; hl run in that terminal reaches the master as the agent the terminal was opened for, and the
// same hl from a process the runner did not open is refused.
func TestTheMasterDrivesARunnerAndItsAgentsCallsReachTheMasterAsThem(t *testing.T) {
	t.Parallel()
	master, node, home, hl := masterAndRunner(t)
	rn, _ := master.nodes.Runner(node)
	handle, err := rn.Open("bob", home, "cd "+home)
	if err != nil {
		t.Fatal(err)
	}
	screen := func(want string) []string {
		t.Helper()
		var rows []string
		for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if rows, err = rn.Screen(handle, 40, false); err == nil && strings.Contains(strings.Join(rows, "\n"), want) {
				return rows
			}
		}
		t.Fatalf("the screen never showed %q: %q %v", want, rows, err)
		return nil
	}
	if err := rn.Keys(handle, "echo hi-from-$((40+2))", true); err != nil {
		t.Fatal(err)
	}
	t.Logf("runner screen: %q", screen("hi-from-42"))

	if err := rn.Keys(handle, hl+" say human ACK-RUNNER; echo said-$?-$((1+1))", true); err != nil {
		t.Fatal(err)
	}
	t.Logf("runner screen: %q", screen("said-0-2"))
	bob := teamtest.Key(t, master.cfg.Home, "bob")
	var who string
	if err := master.db.QueryRow("SELECT requester FROM requests WHERE body = 'ACK-RUNNER'").Scan(&who); err != nil || who != bob {
		t.Fatalf("the say reached the master as %q (%v), want %s", who, err, bob)
	}

	cmd := exec.Command(hl, "say", "human", "NOT-AN-AGENT")
	cmd.Env = append(os.Environ(), "HANDLINE_HOME="+home, "HANDLINE_AGENT=bob") // it claims to be bob; the runner did not open it
	out, err := cmd.CombinedOutput()
	var n int
	master.db.QueryRow("SELECT COUNT(*) FROM requests WHERE body = 'NOT-AN-AGENT'").Scan(&n)
	if err == nil || n != 0 || !strings.Contains(string(out), "runner") {
		t.Fatalf("a process the runner did not open was forwarded: %v %d %s", err, n, out)
	}
	t.Logf("hl from an unlaunched process: %s", strings.TrimSpace(string(out)))

	if err := rn.Stop("bob"); err != nil {
		t.Fatal(err)
	}
	var left int
	master.db.QueryRow("SELECT COUNT(*) FROM node_sessions").Scan(&left)
	if left != 0 {
		t.Fatal("the stopped session is still kept")
	}
}

// An app connected to the master attaches the terminal of an agent that runs on a runner: the snapshot and the output come from the
// runner's tmux over its link, what the app types reaches it, a resize and a scrollback page reach it, and the styled format reads it.
func TestAnAppAttachesAnAgentsTerminalOnARunnerThroughTheMaster(t *testing.T) {
	t.Parallel()
	master, node, home, _ := masterAndRunner(t)
	rn, _ := master.nodes.Runner(node)
	pane, err := rn.Open("bob", home, "cd "+home)
	if err != nil {
		t.Fatal(err)
	}
	handle := term.RunnerHandle(node, pane)
	bob := teamtest.Key(t, master.cfg.Home, "bob")
	if _, err := master.db.Exec(`INSERT INTO agent_state(agent, state, updated, terminal) VALUES(?, 'IDLE', 0, ?)
		ON CONFLICT(agent) DO UPDATE SET terminal = excluded.terminal`, bob, handle); err != nil {
		t.Fatal(err)
	}
	token, _ := pair(t, master, "app")
	app := helloAs(t, master, token)
	r := app.ask(`{"jsonrpc":"2.0","id":2,"method":"terminal.attach","params":{"terminal":"` + handle + `","format":"bytes","history":10}}`)
	snap, ok := r["result"].(map[string]any)
	if !ok || snap["terminal"] != handle || snap["format"] != "bytes" || snap["cols"] == nil {
		t.Fatalf("attach: %v", r)
	}
	if r := app.askFor(`{"jsonrpc":"2.0","id":3,"method":"input.take","params":{"agent":"bob","request_id":"take-1"}}`, 3); r["result"] == nil {
		t.Fatalf("input.take: %v", r)
	}
	typed := base64.StdEncoding.EncodeToString([]byte("echo relayed-$((40+2))\r"))
	if r := app.askFor(`{"jsonrpc":"2.0","id":4,"method":"terminal.input","params":{"terminal":"`+handle+`","data":"`+typed+`","request_id":"in-1"}}`, 4); r["result"] == nil {
		t.Fatalf("terminal.input: %v", r)
	}
	var seen strings.Builder
	for end := time.Now().Add(hangWait); !strings.Contains(seen.String(), "relayed-42"); {
		if time.Now().After(end) {
			t.Fatalf("the output never came: %q", seen.String())
		}
		m, _ := app.next(time.Until(end))
		if p, _ := m["params"].(map[string]any); m["method"] == "output" && p["terminal"] == handle {
			b, _ := base64.StdEncoding.DecodeString(p["data"].(string))
			seen.Write(b)
		}
	}
	if r := app.askFor(`{"jsonrpc":"2.0","id":5,"method":"terminal.resize","params":{"terminal":"`+handle+`","cols":101,"rows":31,"request_id":"rs-1"}}`, 5); r["result"] == nil {
		t.Fatalf("terminal.resize: %v", r)
	}
	if c, rows, ok := agenthost.Tmux(home).(term.Sizer).Size(pane); !ok || c != 101 || rows != 31 {
		t.Fatalf("the runner's pane is %dx%d", c, rows)
	}
	if r := app.askFor(`{"jsonrpc":"2.0","id":6,"method":"terminal.history","params":{"terminal":"`+handle+`","format":"bytes","before":1000,"limit":10}}`, 6); r["result"] == nil {
		t.Fatalf("terminal.history: %v", r)
	}
	r = app.askFor(`{"jsonrpc":"2.0","id":7,"method":"terminal.attach","params":{"terminal":"`+handle+`","format":"styled"}}`, 7)
	if res, _ := r["result"].(map[string]any); res == nil || !strings.Contains(fmt.Sprint(res["lines"]), "relayed-42") {
		t.Fatalf("styled attach: %v", r)
	}
}

// The machine seam: with bob placed on the runner, the lifecycle's own launch (Spawns.StartIn) opens his terminal there through
// term.Machines; the master reads its screen, types at it and closes it by the handle it recorded, and a terminal of this machine's
// still opens here.
func TestALaunchForAnAgentOnARunnerOpensItsTerminalThere(t *testing.T) {
	t.Parallel()
	master, node, home, _ := masterAndRunner(t)
	t.Cleanup(func() { exec.Command("tmux", "-L", paths.TmuxSocket(master.cfg.Home), "kill-server").Run() })
	tm := term.New(&term.Machines{Local: agenthost.Tmux(master.cfg.Home), Remote: master.nodes.Terminals(),
		Where: func(agent string) (string, string) {
			if agent == "bob" {
				return node, ""
			}
			return "", ""
		}}, claudecode.ScreenFor)
	spawns := &lifecycle.Spawns{Q: master.db, Host: spawnHost{tm}, Delivery: noSession{}}
	ok, said, err := spawns.StartIn("bob", home, "echo launched-$((40+2))")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("StartIn: %v %s", ok, said) // no session confirms here: a runner's session facts come with slice 7
	handle, err := db.Terminal(master.db, "bob")
	if err != nil || !strings.HasPrefix(handle, node+":%") {
		t.Fatalf("bob's terminal is %q (%v), want one on %s", handle, err, node)
	}
	shows := func(want string) []string {
		t.Helper()
		var rows []string
		for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if s := tm.Backend.ReadScreen(handle, 40); s != nil {
				if rows = s.Tail; strings.Contains(strings.Join(rows, "\n"), want) {
					return rows
				}
			}
		}
		t.Fatalf("%s never showed %q: %q", handle, want, rows)
		return nil
	}
	t.Logf("%s: %q", handle, shows("launched-42"))
	if !tm.Alive(handle) {
		t.Fatal("the runner's terminal is not listed alive")
	}
	if ok, why := tm.Send(handle, "echo typed-$((1+1))", true); !ok {
		t.Fatal(why)
	}
	t.Logf("%s: %q", handle, shows("typed-2"))
	if ok, why := tm.CloseTerminal(handle); !ok {
		t.Fatal(why)
	}
	var left int
	master.db.QueryRow("SELECT COUNT(*) FROM node_sessions").Scan(&left)
	if left != 0 || tm.Alive(handle) {
		t.Fatalf("the closed terminal is still there (%d kept)", left)
	}

	here, why := tm.CreateTerminal("true", home, "ann", "ann")
	if !strings.HasPrefix(here, "%") {
		t.Fatalf("a terminal of this machine opened at %q: %s", here, why)
	}
}

// An agent launched on a runner by hl launch there starts with the master's files at the same paths under the runner's home: its
// memory, the shared skills, the MCP config as the master's and the attachment its launch names; the paths it is given are the runner's.
// What it writes to its memory and its handoff note comes back to the master, and a skill changed on the master reaches the runner with
// no relaunch.
func TestAnAgentOnARunnerHasTheMastersFilesAndItsOwnComeBack(t *testing.T) {
	t.Parallel()
	master, node, rhome, hl := masterAndRunner(t)
	mhome := master.cfg.Home
	agentDir := paths.AgentDir(mhome, "bob")
	write := func(path, text string) {
		t.Helper()
		if os.MkdirAll(filepath.Dir(path), 0o755) != nil || os.WriteFile(path, []byte(text), 0o644) != nil {
			t.Fatal("could not write " + path)
		}
	}
	skill := filepath.Join(mhome, "shared", ".claude", "skills", "s", "SKILL.md")
	attached := filepath.Join(mhome, "attachments", "pic.txt")
	write(filepath.Join(agentDir, "memory", "MEMORY.md"), "remember-42")
	write(skill, "skill-v1")
	mcp := `{"mcpServers":{"gone":{"command":"zz-not-on-this-runner"},"web":{"url":"https://x.example/mcp"}}}`
	write(paths.MCPConfig(mhome), mcp)
	codexInstructions := filepath.Join(mhome, "shared", ".codex", "AGENTS.md")
	write(codexInstructions, "codex-instructions-3")
	write(attached, "attached-7")
	var asked map[string]any
	master.nodes.Launch = func(n, agent string, params map[string]any) (*nodes.Launched, error) {
		if n != node || agent != "bob" {
			t.Errorf("launch for %s on %s", agent, n)
		}
		asked = params
		script := "cat $MEM/MEMORY.md " + attached + " " + skill + "; echo; echo up-9 > $MEM/new.md; echo note-5 > " +
			paths.HandoffNoteFile(mhome, "bob", 12) + "; echo at=$MEM; echo launched-$((2+3)); sleep 60"
		return &nodes.Launched{Argv: []string{"/bin/sh", "-c", script}, Env: []string{"MEM=" + filepath.Join(agentDir, "memory")}}, nil
	}
	rn, _ := master.nodes.Runner(node)
	handle, err := rn.Open("bob", rhome, hl+" launch bob")
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if rows, _ = rn.Screen(handle, 40, false); strings.Contains(strings.Join(rows, "\n"), "launched-5") {
			break
		}
	}
	screen := strings.Join(rows, "\n")
	t.Logf("runner screen: %q", rows)
	for _, want := range []string{"remember-42", "attached-7", "skill-v1", "launched-5"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the launched session did not show %s", want)
		}
	}
	if cwd, _ := asked["cwd"].(string); cwd != rhome && !strings.HasSuffix(cwd, rhome) {
		t.Fatalf("the launch was asked for %q, not the runner's folder", cwd)
	}
	rdir := strings.Replace(agentDir, mhome, rhome, 1)
	if !strings.Contains(screen, "at="+filepath.Join(rdir, "memory")) { // both homes are on this Mac: only the path tells them apart
		t.Fatal("the session was not given the runner's paths")
	}
	if b, _ := os.ReadFile(filepath.Join(rdir, "memory", "MEMORY.md")); string(b) != "remember-42" {
		t.Fatalf("the runner's copy of bob's memory: %q", b)
	}
	if b, _ := os.ReadFile(paths.MCPConfig(rhome)); string(b) != mcp {
		t.Fatalf("the runner's MCP config: %s", b)
	}
	if b, _ := os.ReadFile(strings.Replace(codexInstructions, mhome, rhome, 1)); string(b) != "codex-instructions-3" {
		t.Fatalf("the runner's Codex instructions: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(rdir, "memory", "new.md")); strings.TrimSpace(string(b)) != "up-9" {
		t.Fatalf("the session did not write its memory on the runner: %q", b)
	}

	came := func(path, want string) {
		t.Helper()
		var b []byte
		for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if b, _ = os.ReadFile(path); strings.TrimSpace(string(b)) == want {
				return
			}
		}
		t.Fatalf("%s holds %q, want %q", path, b, want)
	}
	came(filepath.Join(agentDir, "memory", "new.md"), "up-9") // sent up as it changed
	write(paths.HandoffNoteFile(mhome, "bob", 12), "main copy")
	write(filepath.Join(rdir, "handoff-note-12.md"), "note-6")
	if note, err := master.nodes.ReadHandoffNote("bob", 12); err != nil || string(note) != "note-6" {
		t.Fatalf("runner snapshot=%q: %v", note, err)
	}
	if note, err := os.ReadFile(paths.HandoffNoteFile(mhome, "bob", 12)); err != nil || string(note) != "main copy" {
		t.Fatalf("reading the runner changed the main copy to %q: %v", note, err)
	}
	write(paths.HandoffNoteFile(mhome, "bob", 13), "newer note")
	write(filepath.Join(rdir, "handoff-note-13.md"), "newer note")
	if err := master.nodes.Flush("bob"); err != nil { // what a close does before it reads the note
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(paths.HandoffNoteFile(mhome, "bob", 12)); string(b) != "note-6" {
		t.Fatalf("the handoff note on the master after a flush: %q", b)
	}
	if b, _ := os.ReadFile(paths.HandoffNoteFile(mhome, "bob", 13)); string(b) != "newer note" {
		t.Fatalf("the newer ask changed after the old upload: %q", b)
	}
	write(skill, "skill-v2")
	came(strings.Replace(skill, mhome, rhome, 1), "skill-v2")
}

// A temp on a runner works with the memory of the agent it was hired from, as its launch names it: that memory reaches the runner,
// and what the temp writes there comes back to the agent's folder on the master; its handoff note stays its own.
func TestATempOnARunnerHasItsAgentsMemoryAndItsWritesComeBack(t *testing.T) {
	t.Parallel()
	master, node, rhome, hl := masterAndRunner(t)
	mhome := master.cfg.Home
	bob := teamtest.Key(t, mhome, "bob")
	temp, err := team.NewSeat(teamtest.DB(t, mhome), bob, 0)
	if err != nil {
		t.Fatal(err)
	}
	mem := filepath.Join(paths.AgentDir(mhome, bob), "memory")
	writeMemory(t, mem, "remember-42")
	if screen := launchWritingMemory(t, master, node, rhome, hl, temp, mem); !strings.Contains(screen, "remember-42") {
		t.Fatalf("the temp did not have bob's memory on the runner: %q", screen)
	}
	if b, _ := os.ReadFile(filepath.Join(mem, "new.md")); strings.TrimSpace(string(b)) != "up-9" {
		t.Fatalf("bob's memory on the master after the temp wrote it on the runner: %q", b)
	}
	if b, _ := os.ReadFile(paths.HandoffNoteFile(mhome, temp, 12)); strings.TrimSpace(string(b)) != "note-5" {
		t.Fatalf("the temp's handoff note on the master: %q", b)
	}
}

// A person's seat on a runner works with its own memory folder, not its agent's: only its own reaches the runner, and what it writes
// there comes back to its own folder on the master.
func TestAPersonsSeatOnARunnerKeepsItsOwnMemory(t *testing.T) {
	t.Parallel()
	master, node, rhome, hl := masterAndRunner(t)
	mhome := master.cfg.Home
	bob := teamtest.Key(t, mhome, "bob")
	q := teamtest.DB(t, mhome)
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kims, err := team.SeatFor(q, bob, "p2", 0)
	if err != nil {
		t.Fatal(err)
	}
	bobs, own := filepath.Join(paths.AgentDir(mhome, bob), "memory"), filepath.Join(paths.AgentDir(mhome, kims), "memory")
	writeMemory(t, bobs, "remember-42")
	writeMemory(t, own, "kims-7")
	if screen := launchWritingMemory(t, master, node, rhome, hl, kims, own); !strings.Contains(screen, "kims-7") || strings.Contains(screen, "remember-42") {
		t.Fatalf("Kim's seat on the runner read: %q", screen)
	}
	if _, err := os.Stat(filepath.Join(paths.AgentDir(rhome, bob), "memory", "MEMORY.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("bob's memory reached the runner with Kim's seat: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(own, "new.md")); strings.TrimSpace(string(b)) != "up-9" {
		t.Fatalf("Kim's seat's memory on the master after it wrote it on the runner: %q", b)
	}
	if _, err := os.Stat(filepath.Join(bobs, "new.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Kim's seat's write reached bob's memory: %v", err)
	}
}

func writeMemory(t *testing.T, dir, text string) {
	t.Helper()
	if os.MkdirAll(dir, 0o755) != nil || os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(text), 0o644) != nil {
		t.Fatalf("could not write the memory in %s", dir)
	}
}

// launchWritingMemory launches key on the runner with a session that prints the MEMORY.md of mem (the master's path, swapped to the
// runner's), writes new.md there and a handoff note, and flushes what it wrote back to the master: its screen.
func launchWritingMemory(t *testing.T, master *Daemon, node, rhome, hl, key, mem string) string {
	t.Helper()
	mhome := master.cfg.Home
	master.nodes.Launch = func(_, agent string, _ map[string]any) (*nodes.Launched, error) {
		note := paths.HandoffNoteFile(mhome, agent, 12)
		script := "cat $MEM/MEMORY.md; echo; echo up-9 > $MEM/new.md; mkdir -p " + filepath.Dir(note) + "; echo note-5 > " + note +
			"; echo launched-$((2+3)); sleep 60"
		return &nodes.Launched{Argv: []string{"/bin/sh", "-c", script}, Env: []string{"MEM=" + mem}}, nil
	}
	rn, _ := master.nodes.Runner(node)
	handle, err := rn.Open(key, rhome, hl+" launch "+key)
	if err != nil {
		t.Fatal(err)
	}
	const styled = false
	var screen string
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		rows, _ := rn.Screen(handle, 40, styled)
		if screen = strings.Join(rows, "\n"); strings.Contains(screen, "launched-5") {
			break
		}
	}
	if err := master.nodes.Flush(key); err != nil {
		t.Fatal(err)
	}
	return screen
}

// spawnHost is the lifecycle's host over a Term, as compose's termHost is.
type spawnHost struct{ t *term.Term }

func (h spawnHost) Available() bool { return h.t.Backend.Available() }
func (h spawnHost) Missing() string { return h.t.Missing() }
func (h spawnHost) OpenTerminal(cmd, cwd, title, agent string) (string, string) {
	return h.t.CreateTerminal(cmd, cwd, title, agent)
}

// noSession is a delivery that sees no session start: StartIn asks only that.
type noSession struct{ lifecycle.Delivery }

func (noSession) WaitForSession(string, int, string) bool { return false }

// masterAndRunner is a master with bob seeded and a runner on its own home and tmux server, linked to it: the runner's node id and
// home, and the hl binary built for them.
func masterAndRunner(t *testing.T) (master *Daemon, node, home, hl string) {
	master, node, home, hl, _ = masterWithRunner(t, nil)
	return
}

// masterWithRunner is masterAndRunner with the master's turn tracker (nil for none), and the runner.
func masterWithRunner(t *testing.T, tracker *turns.Tracker) (master *Daemon, node, home, hl string, r *runner.Runner) {
	t.Helper()
	return masterWithRunnerAs(t, tracker, func(*runner.Config) {})
}

// masterWithRunnerAs is masterWithRunner with the runner's config as edit leaves it.
func masterWithRunnerAs(t *testing.T, tracker *turns.Tracker, edit func(*runner.Config)) (master *Daemon, node, home, hl string, r *runner.Runner) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	hl = filepath.Join(clustertest.Build(t), "hl")
	mhome, err := os.MkdirTemp("", "hlm") // short: a Chat holder's socket is under it
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(mhome) })
	cfg := tlsConfig(t, mhome)
	cfg.Auth, cfg.Turns = fakeAuth{key: "k", agent: "a"}, tracker
	var puller *workcopy.Puller
	pullerReady := make(chan struct{})
	cfg.BringFinish = func(ctx context.Context, agent, node, repo string, task, claim int64, sha string) (string, error) {
		<-pullerReady
		return puller.BringFinish(ctx, agent, node, repo, task, claim, sha)
	}
	master, err = Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	puller = &workcopy.Puller{DB: master.db, Self: master.nodes.Self, Home: mhome, Dir: filepath.Join(mhome, "work-copy"), Call: master.nodes.Call, Reach: master.nodes.PullReach}
	close(pullerReady)
	t.Cleanup(master.Close)
	teamtest.Seed(t, master.cfg.Home, "bob")

	home, node, m := joinRunner(t, master)
	tm := agenthost.Tmux(home).(runner.Terminals)
	t.Cleanup(func() { exec.Command("tmux", "-L", paths.TmuxSocket(home), "kill-server").Run() })
	rc := runner.Config{Home: home, Socket: paths.SocketFile(home), Sha: version.Sha, Master: m, Term: tm, HL: hl, Log: t.Logf,
		Accounts: func() []string { return []string{"alpha"} }}
	edit(&rc)
	r, err = runner.Start(rc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	linkedRunner(t, master, node)
	return master, node, home, hl, r
}

// node.forward is a runner's link's call only, and only for an agent whose session the master opened on that runner.
func TestNodeForwardIsOnlyARunnersLinksForItsOwnAgents(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	token, _ := pair(t, d, "phone")
	phone := helloAs(t, d, token)
	forward := `{"jsonrpc":"2.0","id":7,"method":"node.forward","params":{"agent":"bob","method":"whoami","params":{}}}`
	if r := phone.ask(forward); gate(r) != "node" {
		t.Fatalf("a phone forwarded: %v", r)
	}
	code, _ := pairCode(d.dev)
	box := joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)
	if r := helloAs(t, d, box["token"].(string)).ask(forward); gate(r) != "node" {
		t.Fatalf("the runner's token on a connection that is not its link forwarded: %v", r)
	}
	link := dialNet(t, d)
	link.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"` + runner.Client + `","protocol":1,"token":"` + box["token"].(string) + `"}}`)
	if r := link.ask(forward); gate(r) != "not_on_node" {
		t.Fatalf("a runner forwarded for an agent it does not run: %v", r)
	}
	d.db.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('bob', 'n-box', '%1', 0)")
	r := link.ask(forward)
	if r["method"] == "runner.home" { // the master asks a link's home once, before the first forwarded call runs
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": r["id"], "result": map[string]any{"home": "/runner/home"}})
		r = link.ask(string(b))
	}
	res, _ := r["result"].(map[string]any)
	if caller, _ := res["caller"].(map[string]any); caller["kind"] != "agent" || caller["key"] != "bob" {
		t.Fatalf("the forwarded whoami: %v", r)
	}
	if r := link.ask(`{"jsonrpc":"2.0","id":8,"method":"node.forward","params":{"agent":"bob","method":"hello","params":{}}}`); gate(r) != "method" {
		t.Fatalf("hello was forwarded: %v", r)
	}
}

func TestRunnerFileUploadsKeepNewerNotesAndAcceptLegacyMemory(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	teamtest.Seed(t, d.cfg.Home, "bob")
	agent := teamtest.Key(t, d.cfg.Home, "bob")
	code, _ := pairCode(d.dev)
	box := joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)
	link := dialNet(t, d)
	link.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"` + runner.Client + `","protocol":1,"token":"` + box["token"].(string) + `"}}`)
	if _, err := d.db.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'n-box', '%1', 0)", agent); err != nil {
		t.Fatal(err)
	}
	newNote := paths.HandoffNoteFile(d.cfg.Home, agent, 13)
	if err := os.MkdirAll(filepath.Dir(newNote), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newNote, []byte("newer note"), 0o600); err != nil {
		t.Fatal(err)
	}
	request := map[string]any{"jsonrpc": "2.0", "id": 2, "method": "node.agent_files", "params": map[string]any{
		"agent": agent,
		"files": []any{
			map[string]any{"path": "handoff-note-12.md", "data": "b2xkIG5vdGU=", "mode": 384},
			map[string]any{"path": "handoff.md", "data": "bGVnYWN5", "mode": 384},
			map[string]any{"path": "memory/notes.md", "data": "bWVtb3J5", "mode": 384},
		},
		"deleted": []string{"handoff-note-13.md", "handoff.md"},
	}}
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	response := link.ask(string(raw))
	if result, _ := response["result"].(map[string]any); result["accepted"] != true {
		t.Fatalf("upload rejected: %v", response)
	}
	for path, want := range map[string]string{
		newNote: "newer note", paths.HandoffNoteFile(d.cfg.Home, agent, 12): "old note",
		filepath.Join(paths.AgentDir(d.cfg.Home, agent), "memory", "notes.md"): "memory",
	} {
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Errorf("%s=%q, want %q: %v", path, data, want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(paths.AgentDir(d.cfg.Home, agent), "handoff.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("legacy note was written: %v", err)
	}
}

func TestRunnerIdleAsksForImmediateSupervision(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	teamtest.Seed(t, d.cfg.Home, "bob")
	key := teamtest.Key(t, d.cfg.Home, "bob")
	if key == "bob" {
		t.Fatal("the test needs a name distinct from its key")
	}
	got := make(chan []string, 1)
	d.env().ActNow = func(agents ...string) { got <- agents }
	code, _ := pairCode(d.dev)
	box := joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)
	link := dialNet(t, d)
	link.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"` + runner.Client + `","protocol":1,"token":"` + box["token"].(string) + `"}}`)
	if _, err := d.db.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('bob', 'n-box', '%1', 0)"); err != nil {
		t.Fatal(err)
	}
	response := link.ask(`{"jsonrpc":"2.0","id":2,"method":"node.turn","params":{"agent":"bob","view":{"state":2}}}`)
	if response["error"] != nil {
		t.Fatalf("idle report: %v", response)
	}
	select {
	case agents := <-got:
		if len(agents) != 1 || agents[0] != key {
			t.Fatalf("idle report rechecked %v", agents)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("idle report did not request supervision")
	}
}

// joinRunner is a runner's home joined to master: its node id and the master it reaches.
func joinRunner(t *testing.T, master *Daemon) (home, node string, m joined.Master) {
	t.Helper()
	var err error
	home, err = os.MkdirTemp("", "hlr") // short: a socket path holds 104 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	node, err = joined.NodeID(home, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, uri := pairCode(master.dev)
	m, err = hlclient.Join(home, uri, "box", "server", node, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { joined.Forget(home) })
	return home, node, m
}

// linkedRunner is master's hand on node once its runner has linked and its heartbeat came.
func linkedRunner(t *testing.T, master *Daemon, node string) *nodes.Runner {
	t.Helper()
	var rn *nodes.Runner
	for end := time.Now().Add(hangWait); rn == nil || !master.nodes.Takes(node).None(); time.Sleep(50 * time.Millisecond) {
		if rn, _ = master.nodes.Runner(node); time.Now().After(end) {
			t.Fatalf("the runner never linked to the master and took work: %s", master.nodes.Takes(node))
		}
	}
	return rn
}

func TestMain(m *testing.M) {
	if os.Getenv(chatFakeEnv) == "1" { // a Chat session's CLI, started under its holder by a test
		chatfake.Run()
		return
	}
	if addr := os.Getenv(portServeEnv); addr != "" { // an agent's dev server, started in its pane by a test
		fmt.Println(http.ListenAndServe(addr, testServer()))
		return
	}
	// A test never acts as a running agent: nothing it starts inherits one's name or tmux server.
	supervisor.RunInline = true // a test sees a telling's effect when its verb returns
	os.Setenv("HANDLINE_AGENT", "")
	os.Setenv("HANDLINE_TMUX_SOCKET", "")
	// No test reads this machine's own interfaces or Tailscale: a test that wants addresses serves its own (serveOn).
	machineHosts = func(Config) []netAddress { return nil }
	machineHTTPS = func() bool { return false }
	listPorts = func() string { return "" }
	// A daemon a test starts opens a migrated copy of the board, not a new one migrated from nothing, which is most of its start.
	serveBoard = func(path string) (*sql.DB, *store.Serving, error) {
		if err := storetest.Seed(path); err != nil {
			return nil, nil, err
		}
		return store.Serve(path)
	}
	os.Exit(m.Run())
}

// The hooks of a session on a runner reach the master's board, and the runner's own tracker tells the master the turn: bob works on
// the master's tracker after his UserPromptSubmit on the runner and is idle after his Stop, and is unknown once his session there is
// stopped or the runner's link ends;
// what his Chat session writes to its transcript there reaches the master's chat rows.
func TestARunnersSessionShowsWorkingAndIdleOnTheMaster(t *testing.T) {
	t.Parallel()
	tracker := &turns.Tracker{}
	master, node, home, hl, r := masterWithRunner(t, tracker)
	rn, _ := master.nodes.Runner(node)
	handle, err := rn.Open("bob", home, "cd "+home)
	if err != nil {
		t.Fatal(err)
	}
	bob := teamtest.Key(t, master.cfg.Home, "bob") // the master's tracker holds an agent by its key, as its hooks reach it
	becomes := func(want turns.State, what string) {
		t.Helper()
		for end := time.Now().Add(hangWait); tracker.State(bob) != want; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				rows, _ := rn.Screen(handle, 20, false)
				t.Fatalf("%s: bob is %v on the master, want %v; the runner shows %q", what, tracker.State(bob), want, rows)
			}
		}
	}
	const runsChat = true
	if err := db.SetRunsChat(master.db, bob, runsChat); err != nil { // as his Chat launch keeps it
		t.Fatal(err)
	}
	path := filepath.Join(home, "s1.jsonl")
	os.WriteFile(path, nil, 0o644)
	hook := func(event string) {
		t.Helper()
		payload := `{"session_id":"s1","transcript_path":"` + path + `"}`
		if err := rn.Keys(handle, "echo '"+payload+"' | HANDLINE_AGENT=bob "+hl+" hook "+event, true); err != nil {
			t.Fatal(err)
		}
	}
	hook("UserPromptSubmit")
	becomes(turns.Working, "after UserPromptSubmit")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"type":"assistant","message":{"content":[{"type":"text","text":"Reading it on the runner."}]}}` + "\n")
	f.Close()
	for end := time.Now().Add(hangWait); ; time.Sleep(50 * time.Millisecond) {
		var text string
		master.db.QueryRow("SELECT json_extract(body, '$.text') FROM transcript_events WHERE agent = ? AND kind = 'text'", bob).Scan(&text)
		if text == "Reading it on the runner." {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the runner's transcript line never reached the master's chat rows: %q", text)
		}
	}
	hook("Stop")
	becomes(turns.Idle, "after Stop")
	// The runner's tracker hears a hook before forwarding it, so the master's turn can be idle before the Stop is on its board.
	for end := time.Now().Add(hangWait); ; time.Sleep(50 * time.Millisecond) {
		var n int
		err := master.db.QueryRow("SELECT COUNT(*) FROM hook_applied WHERE agent = ?", bob).Scan(&n)
		if err == nil && n == 2 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the master's board has %d of bob's hook events (%v), want 2", n, err)
		}
	}
	if elsewhere, err := master.nodes.Elsewhere(bob); err != nil || !elsewhere {
		t.Fatal("the master's own tracker would hear bob's hooks too")
	}
	if err := rn.Stop("bob"); err != nil {
		t.Fatal(err)
	}
	becomes(turns.Unknown, "after his session there was stopped")
	if handle, err = rn.Open("bob", home, "cd "+home); err != nil {
		t.Fatal(err)
	}
	hook("UserPromptSubmit")
	becomes(turns.Working, "in his next session there")
	r.Close()
	becomes(turns.Unknown, "after his runner's link ended")
}

// What a runner's account's transcripts gain reaches the master's token log under that account, charged to nobody here and kept as
// that runner's; the same calls sent again count once, and a pass with nothing new sends nothing.
func TestARunnersAccountUsageCountsOnTheMaster(t *testing.T) {
	t.Parallel()
	master, node, home, _, r := masterWithRunner(t, nil)
	dir, err := team.AccountConfigDir(home, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	projects := filepath.Join(dir, "projects", "p")
	os.MkdirAll(projects, 0o755)
	os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"a@example.com"}}`), 0o644)
	if err := r.SendBeat(); err != nil { // its heartbeat names the folder, which is the board's account of its email
		t.Fatal(err)
	}
	line := `{"type":"assistant","requestId":"r1","sessionId":"s1","cwd":"/w","timestamp":"` + time.Now().UTC().Format(time.RFC3339) +
		`","message":{"model":"claude-opus-5-5","usage":{"input_tokens":10,"output_tokens":20}}}` + "\n"
	os.WriteFile(filepath.Join(projects, "s1.jsonl"), []byte(line), 0o644)
	u := &usage.Env{Home: home}
	sum := func() (n, out int) {
		master.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(out), 0) FROM token_calls WHERE account = 'alpha'").Scan(&n, &out)
		return
	}
	if err := r.SendTokens(u); err != nil {
		t.Fatal(err)
	}
	if n, out := sum(); n != 1 || out != 20 {
		t.Fatalf("the master counts %d calls, %d out", n, out)
	}
	var spent string
	if err := master.db.QueryRow("SELECT node FROM token_calls WHERE account = 'alpha'").Scan(&spent); err != nil || spent != node {
		t.Fatalf("the runner's call is kept as machine %q (%v), want %q", spent, err, node)
	}
	if got := master.nodes.LoggedIn()["alpha"]; !slices.Equal(got, []string{node}) {
		t.Fatalf("alpha is logged in on %v by the runners' heartbeats, want [%s]", got, node)
	}
	os.Remove(runner.TokensFile(home)) // the positions lost: the same calls go again
	if err := r.SendTokens(u); err != nil {
		t.Fatal(err)
	}
	if n, out := sum(); n != 1 || out != 20 {
		t.Fatalf("sent twice, the master counts %d calls, %d out", n, out)
	}
}

// A runner whose logins are another home's (a cluster engine using its Mac's own) names that home's logged-in account in its heartbeat,
// though its own home has none, and a session launched there on it is given that home's folder of the account, the one it is logged in
// by, whose config has the session's folder marked trusted.
func TestARunnerUsesTheLoginsOfItsAccountsHome(t *testing.T) {
	t.Parallel()
	logins := t.TempDir()
	master, node, rhome, hl, r := masterWithRunnerAs(t, nil, func(c *runner.Config) { c.AccountsHome, c.Accounts = logins, nil })
	dir, err := team.AccountConfigDir(logins, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if os.MkdirAll(dir, 0o755) != nil || os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"a@example.com"}}`), 0o644) != nil {
		t.Fatal("could not log alpha in")
	}
	if err := r.SendBeat(); err != nil {
		t.Fatal(err)
	}
	at := master.nodes.Accounts(node)["alpha"]
	if at == "" {
		t.Fatalf("the master has no alpha on the runner: %v", master.nodes.Accounts(node))
	}
	shared := filepath.Join("shared", ".claude")
	for _, fixture := range []struct{ home, file, text string }{
		{logins, "settings.json", `{"cleanupPeriodDays":365,"model":"borrowed"}`},
		{logins, "CLAUDE.md", "borrowed instructions"},
		{logins, "skills/borrowed/SKILL.md", "borrowed skill"},
		{master.cfg.Home, "settings.json", `{"cleanupPeriodDays":3,"model":"from-master"}`},
		{master.cfg.Home, "CLAUDE.md", "synced instructions"},
		{master.cfg.Home, "skills/synced/SKILL.md", "synced skill"},
	} {
		path := filepath.Join(fixture.home, shared, fixture.file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(fixture.text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []string{"settings.json", "CLAUDE.md", "skills"} {
		if err := os.Symlink(filepath.Join(logins, shared, item), filepath.Join(dir, item)); err != nil {
			t.Fatal(err)
		}
	}
	borrowedBefore := borrowedClaudeFiles(t, logins, dir)
	stub, captured := filepath.Join(rhome, "claude-stub"), filepath.Join(rhome, "launch-captured")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$CLAUDE_CONFIG_DIR\" \"$CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD\" \"$@\" > %q\nexec sleep 60\n", captured)
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	master.nodes.Launch = func(n, agent string, params map[string]any) (*nodes.Launched, error) {
		return &nodes.Launched{Argv: []string{stub, "--settings", `{"env":{"LAUNCH":"yes"}}`}, Env: []string{"CLAUDE_CONFIG_DIR=" + at},
			Trust: true}, nil
	}
	rn, _ := master.nodes.Runner(node)
	_, err = rn.Open("bob", rhome, hl+" launch bob")
	if err != nil {
		t.Fatal(err)
	}
	var launch []string
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if data, err := os.ReadFile(captured); err == nil {
			launch = strings.Split(strings.TrimSpace(string(data)), "\n")
			break
		}
	}
	if len(launch) != 8 || !slices.Equal(launch[:7], []string{dir, "1", "--setting-sources", "project,local", "--add-dir", filepath.Join(rhome, "shared"), "--settings"}) {
		t.Fatalf("the session's config directory and launch flags: %q", launch)
	}
	settings, err := os.ReadFile(launch[7])
	var merged struct {
		CleanupPeriodDays int               `json:"cleanupPeriodDays"`
		Model             string            `json:"model"`
		Env               map[string]string `json:"env"`
	}
	if err != nil || json.Unmarshal(settings, &merged) != nil || merged.CleanupPeriodDays != 365 || merged.Model != "from-master" || merged.Env["LAUNCH"] != "yes" {
		t.Fatalf("the engine's merged settings were not used: %v", err)
	}
	for file, want := range map[string]string{"CLAUDE.md": "synced instructions", "skills/synced/SKILL.md": "synced skill"} {
		if text, err := os.ReadFile(filepath.Join(rhome, shared, file)); err != nil || string(text) != want {
			t.Fatalf("the engine's %s was not synced: %v", file, err)
		}
	}
	if !maps.Equal(borrowedBefore, borrowedClaudeFiles(t, logins, dir)) {
		t.Fatal("launch changed files in the borrowed account or shared folder")
	}
	var cfg struct {
		Projects map[string]struct {
			Trusted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
		Onboarded bool `json:"hasCompletedOnboarding"`
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".claude.json"))
	if json.Unmarshal(b, &cfg) != nil || !cfg.Projects[rhome].Trusted || !cfg.Projects[filepath.Join(rhome, "shared")].Trusted || !cfg.Onboarded {
		t.Fatal("the borrowed account must trust the session and engine shared folders")
	}
}

func borrowedClaudeFiles(t *testing.T, home, config string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, root := range []string{filepath.Join(home, "shared"), paths.AccountsDir(home)} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || path == filepath.Join(config, ".claude.json") {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				target, err := os.Readlink(path)
				files[path] = "link:" + target
				return err
			}
			data, err := os.ReadFile(path)
			files[path] = string(data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// A session launched on a runner is kept from that machine's key folders: the master names them in its own store, which another home
// path or user name puts elsewhere, and the runner names its own instead, in the sandbox's list and in a Read rule alike.
func TestARunnersSessionIsKeptFromItsOwnKeyFolders(t *testing.T) {
	t.Parallel()
	master, node, rhome, hl, _ := masterWithRunnerAs(t, nil, func(*runner.Config) {})
	mine, theirs := protected.RootFor(rhome), protected.RootFor(master.cfg.Home)
	out := filepath.Join(rhome, "hidden.txt")
	master.nodes.Launch = func(n, agent string, params map[string]any) (*nodes.Launched, error) {
		rule := "Read(/" + filepath.Join(theirs, joined.NS) + "/**)"
		return &nodes.Launched{Argv: []string{"/bin/sh", "-c", `printf '%s %s' "$HIDE" '` + rule + `' > ` + out + `; sleep 60`},
			Env: []string{"HIDE=" + filepath.Join(theirs, "founder-keys")}}, nil
	}
	rn, _ := master.nodes.Runner(node)
	if _, err := rn.Open("bob", rhome, hl+" launch bob"); err != nil {
		t.Fatal(err)
	}
	var got []byte
	for end := time.Now().Add(hangWait); time.Now().Before(end) && len(got) == 0; time.Sleep(100 * time.Millisecond) {
		got, _ = os.ReadFile(out)
	}
	want := filepath.Join(mine, "founder-keys") + " Read(/" + filepath.Join(mine, joined.NS) + "/**)"
	if string(got) != want {
		t.Fatalf("the session was told to hide %q, want %q", got, want)
	}
	for _, ns := range []string{"founder-keys", joined.NS} {
		if st, err := os.Stat(filepath.Join(mine, ns)); err != nil || !st.IsDir() {
			t.Errorf("the runner's %s folder is not there to hide: %v", ns, err)
		}
	}
}

// Shared items far bigger than one message (a skill of many files, one file past the limit) reach a runner in pieces over the link it
// keeps: none ends the link, which a single message past the limit does, again at each relink.
func TestSharedItemsPastOneMessageReachARunnerAndItsLinkHolds(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	ended := 0
	master, _, rhome, _, _ := masterWithRunnerAs(t, nil, func(c *runner.Config) {
		log := c.Log
		c.Log = func(f string, a ...any) {
			if strings.Contains(f, "the link to the master at %s ended") {
				mu.Lock()
				ended++
				mu.Unlock()
			}
			log(f, a...)
		}
	})
	mhome := master.cfg.Home
	dir := filepath.Join(mhome, "shared", ".claude", "skills", "big")
	os.MkdirAll(dir, 0o755)
	want := map[string][]byte{}
	for i, size := range []int{400 << 10, 400 << 10, 400 << 10, 400 << 10, 3 << 20} {
		b := make([]byte, size)
		rand.Read(b)
		name := fmt.Sprintf("f%d.bin", i)
		os.WriteFile(filepath.Join(dir, name), b, 0o644)
		want[name] = b
	}
	rdir := strings.Replace(dir, mhome, rhome, 1)
	for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
		missing := ""
		for name, b := range want {
			if got, _ := os.ReadFile(filepath.Join(rdir, name)); !bytes.Equal(got, b) {
				missing = name
			}
		}
		if missing == "" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("%s never reached the runner whole", missing)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if ended != 0 {
		t.Fatalf("the runner's link ended %d times", ended)
	}
}
