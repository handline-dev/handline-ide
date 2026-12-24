package sessionrpc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"

	"github.com/handline/handline/go/kit/lock"
)

// pidHost is the test terminal whose pane runs this test's process, so the shells a test starts are in its tree.
type pidHost struct{ *host }

func (pidHost) PanePid(string) int { return os.Getpid() }

func jobsRig(t *testing.T, jobs []RunningJob) (*rig, *host, *conn) {
	r, h, _ := typingRig(t)
	r.e.Term = term.New(pidHost{h}, claudecode.ScreenFor)
	r.e.Running = func(agent string) []RunningJob {
		if agent != r.ann {
			t.Errorf("Running(%q), want ann's key", agent)
		}
		return jobs
	}
	return r, h, r.dial(false)
}

// shell starts `sh -c command` under this test's process in a group of its own, and ends it when the test does.
func shell(t *testing.T, command string) *exec.Cmd { return start(t, "sh", "-c", command) }

// start starts argv under this test's process in a group of its own, and ends it when the test does.
func start(t *testing.T, argv ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); cmd.Wait() })
	return cmd
}

// started records a background shell of ann's that writes out.
func started(r *rig, id, out string) {
	r.e.DB.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(50, ?, 'SessionStart', '{}')", r.ann)
	r.e.DB.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(60, ?, 'background_started', ?)", r.ann, fmt.Sprintf(`{"job":%q,"output":%q}`, id, out))
}

// viewLists stores ann's view with background as its background list.
func viewLists(t *testing.T, r *rig, background string) {
	t.Helper()
	if _, err := r.e.DB.Exec("INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('background', json(?)), 1) "+
		"ON CONFLICT(agent) DO UPDATE SET view = excluded.view", r.ann, background); err != nil {
		t.Fatal(err)
	}
}

const shellAndSubagent = `[{"kind":"shell","id":"b1","label":"build","since":"1970-01-01T00:01:00Z"},` +
	`{"kind":"subagent","label":"review","since":"1970-01-01T00:01:10Z","foreground":false}]`

// agent.jobs lists what the view's background lists (what the chip counts), during a turn too, before any Stop listed it; Stop all
// only once the last Stop listed work.
func TestAgentJobsListsTheViewsWorkWithAShellsLastLines(t *testing.T) {
	out := filepath.Join(t.TempDir(), "b1.output")
	os.WriteFile(out, []byte("one\n\ntwo\nthree\nfour\nfive\n"+strings.Repeat("x", 300)+"\n"), 0o644)
	r, _, c := jobsRig(t, nil) // mid-turn: no Stop lists anything
	if got := result(t, c.call("agent.jobs", map[string]any{"agent": "ann"})); len(got["jobs"].([]any)) != 0 || got["stop_all"] != false {
		t.Fatalf("no view: %v", got)
	}
	viewLists(t, r, shellAndSubagent)
	started(r, "b1", out)
	shell(t, fmt.Sprintf("sleep 300 >>%q", out)) // something still writes it
	res := result(t, c.call("agent.jobs", map[string]any{"agent": "ann"}))
	got := res["jobs"].([]any)
	shellJob, other := got[0].(map[string]any), got[1].(map[string]any)
	lines := shellJob["output"].([]any)
	if len(got) != 2 || shellJob["id"] != "b1" || shellJob["name"] != "build" || shellJob["started"] != float64(60) ||
		len(lines) != OutputLines || lines[0] != "two" || len(lines[4].(string)) != OutputWidth {
		t.Fatalf("shell: %v", shellJob)
	}
	if other["output"] != nil || other["started"] != float64(70) || other["type"] != "subagent" || other["id"] != "" || other["name"] != "review" {
		t.Fatalf("a job that is no shell: %v", other)
	}
	if res["stop_all"] != false {
		t.Fatal("Stop all offered while no Stop lists work")
	}
	r.e.Running = func(string) []RunningJob { return []RunningJob{{ID: "b1", Type: "shell", Name: "shell: build"}} }
	if res := result(t, c.call("agent.jobs", map[string]any{"agent": "ann"})); res["stop_all"] != true {
		t.Fatalf("at its prompt with work listed: %v", res)
	}
}

// The job's group is the nearest one of its own, under the agent's CLI, among the processes holding its output: never the CLI's,
// which reads that file too, never one shared with what is above it.
func TestTheJobsGroupIsItsOwnBelowTheCLI(t *testing.T) {
	procs := []proc{{1, 0, 1, 0, ""}, {10, 1, 10, 0, ""}, {20, 10, 20, 0, ""}, {21, 20, 20, 0, ""}, {30, 10, 10, 0, ""}, {40, 99, 40, 0, ""}}
	for _, c := range []struct {
		open []int
		want int
	}{{[]int{10, 20, 21}, 20}, {[]int{21, 10}, 0}, {[]int{10}, 0}, {[]int{30}, 0}, {[]int{40}, 0}, {nil, 0}} {
		got, err := jobGroup(procs, 1, c.open)
		if got != c.want || (err != nil) != (c.want == 0) {
			t.Errorf("open %v: %d %v, want %d", c.open, got, err, c.want)
		}
	}
}

// A shell stopped ends; the agent's CLI above it, which waits on it, goes on; agent.jobs no longer lists it.
func TestStopOneShellEndsItAndNothingAbove(t *testing.T) {
	out := filepath.Join(t.TempDir(), "b1.output")
	os.WriteFile(out, nil, 0o644)
	// the agent's CLI, which starts the job's shell in a group of its own as Claude Code does, writing the job's output
	cli := start(t, "python3", "-c", fmt.Sprintf(`import subprocess, time; subprocess.Popen(["sleep", "300"], stdout=open(%q, "a"), start_new_session=True); time.sleep(300)`, out))
	r, _, c := jobsRig(t, nil)
	viewLists(t, r, shellAndSubagent)
	started(r, "b1", out)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) { // until the job holds its output
		if open, _ := holders([]string{out}); len(open[out]) > 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the job never started")
		}
	}
	result(t, c.call("agent.job.stop", map[string]any{"agent": "ann", "job": "b1", "request_id": rid("s1")}))
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		jobs := result(t, c.call("agent.jobs", map[string]any{"agent": "ann"}))["jobs"].([]any)
		if len(jobs) == 1 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("still listed: %v", jobs)
		}
	}
	if err := cli.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("the CLI above it was stopped too: %v", err)
	}
	if res := c.call("agent.job.stop", map[string]any{"agent": "ann", "job": "b1", "request_id": rid("s2")}); res["error"] == nil {
		t.Fatalf("an ended job: %v", res)
	}
	viewLists(t, r, `[{"kind":"monitor","id":"m1","label":"watch","since":"1970-01-01T00:01:00Z"}]`)
	if g := refused(c.call("agent.job.stop", map[string]any{"agent": "ann", "job": "m1", "request_id": rid("s3")})); g != "state" {
		t.Fatalf("a monitor whose command is not in the transcript: gate %q", g)
	}
}

// transcriptOf writes a session transcript of the lines and has the env read it.
func transcriptOf(t *testing.T, r *rig, lines ...string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.e.Transcript = func(string) string { return path }
}

const monitorCall = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_m","name":"Monitor","input":{"command":"%s","description":"watch"}}]}}`
const monitorResult = `{"type":"user","timestamp":"1970-01-01T00:01:30.000Z","message":{"content":[{"tool_use_id":"toolu_m","type":"tool_result"}]},"toolUseResult":{"taskId":"m1"}}`
const subagentResult = `{"type":"user","timestamp":"1970-01-01T00:01:40.000Z","message":{"content":[{"tool_use_id":"toolu_a","type":"tool_result"}]},"toolUseResult":{"agentId":"a1","prompt":"Review the diff\nand report"}}`

// agent.jobs gives each row its full command from the transcript, never stored, whether it can be stopped, and the server it runs.
func TestAgentJobsGivesTheCommandFromTheTranscriptAndWhatCanBeStopped(t *testing.T) {
	r, _, c := jobsRig(t, nil)
	transcriptOf(t, r, fmt.Sprintf(monitorCall, "tail -f x | grep ERR"), monitorResult, subagentResult)
	viewLists(t, r, `[{"kind":"monitor","id":"m1","label":"watch","since":"1970-01-01T00:01:00Z"},`+
		`{"kind":"subagent","id":"a1","label":"review","since":"1970-01-01T00:01:10Z"},`+
		`{"kind":"subagent","label":"other","since":"1970-01-01T00:01:20Z"}]`)
	rows := result(t, c.call("agent.jobs", map[string]any{"agent": "ann"}))["jobs"].([]any)
	mon, sub, none := rows[0].(map[string]any), rows[1].(map[string]any), rows[2].(map[string]any)
	if mon["command"] != "tail -f x | grep ERR" || mon["stoppable"] != true || mon["started"] != float64(90) {
		t.Fatalf("monitor: %v", mon)
	}
	if sub["command"] != "Review the diff" || sub["stoppable"] != false || none["command"] != nil || none["stoppable"] != false {
		t.Fatalf("subagents (a terminal session stops none): %v %v", sub, none)
	}
	r.e.Term.Chat = &headlessChat{}
	rows = result(t, c.call("agent.jobs", map[string]any{"agent": "ann"}))["jobs"].([]any)
	if rows[1].(map[string]any)["stoppable"] != true || rows[2].(map[string]any)["stoppable"] != false {
		t.Fatalf("a Chat session stops the one with an id: %v", rows)
	}
}

// A Chat session's subagent is stopped by its id on the stream; a terminal's is refused, with nothing typed.
func TestStopASubagentByItsIDOnAChatStreamAndRefuseItInATerminal(t *testing.T) {
	r, h, c := jobsRig(t, nil)
	viewLists(t, r, `[{"kind":"subagent","id":"a1","label":"review","since":"1970-01-01T00:01:10Z"}]`)
	if g := refused(c.call("agent.job.stop", map[string]any{"agent": "ann", "job": "a1", "request_id": rid("sa1")})); g != "state" || len(h.sent) != 0 {
		t.Fatalf("terminal: gate %q, sent %q", g, h.sent)
	}
	chat := &headlessChat{}
	r.e.Term.Chat = chat
	result(t, c.call("agent.job.stop", map[string]any{"agent": "ann", "job": "a1", "request_id": rid("sa2")}))
	if chat.task != "a1" || chat.stops != 0 {
		t.Fatalf("task %q, stops %d", chat.task, chat.stops)
	}
}

// A monitor's process has no output file: its group is the one under the CLI whose command line holds its command.
func TestStopAMonitorEndsTheGroupWhoseCommandLineHoldsItsCommand(t *testing.T) {
	command := fmt.Sprintf(": hl-monitor-%d; sleep 300", os.Getpid())
	cli := start(t, "python3", "-c", fmt.Sprintf(`import subprocess, time; subprocess.Popen(["sh", "-c", "eval '" + %q + "'"], start_new_session=True); time.sleep(300)`, command))
	r, _, c := jobsRig(t, nil)
	transcriptOf(t, r, fmt.Sprintf(monitorCall, command), monitorResult)
	viewLists(t, r, `[{"kind":"monitor","id":"m1","label":"watch","since":"1970-01-01T00:01:00Z"}]`)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if procs, err := processTable(); err == nil {
			if _, err := monitorGroup(procs, os.Getpid(), command); err == nil {
				break
			}
		}
		if time.Now().After(end) {
			t.Fatal("the monitor never started")
		}
	}
	result(t, c.call("agent.job.stop", map[string]any{"agent": "ann", "job": "m1", "request_id": rid("m-stop")}))
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		procs, _ := processTable()
		if _, err := monitorGroup(procs, os.Getpid(), command); err != nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the monitor still runs")
		}
	}
	if err := cli.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("the CLI above it was stopped too: %v", err)
	}
}

// Two groups with the command, or one at the CLI's level, are not told apart: refused rather than end another's.
func TestMonitorGroupRefusesWhatItCannotTellApart(t *testing.T) {
	procs := []proc{{1, 0, 1, 0, "zsh"}, {10, 1, 10, 0, "claude"}, {20, 10, 20, 0, "sh -c eval 'watch it'"}, {30, 10, 30, 0, "sh -c eval 'watch it'"}, {40, 10, 40, 0, "sh -c eval 'watch it now'"}, {50, 20, 20, 0, "sleep"}}
	if _, err := monitorGroup(procs, 1, "watch it"); err == nil {
		t.Fatal("two groups ran the command")
	}
	if g, err := monitorGroup(procs[:3], 1, "watch it"); g != 20 || err != nil {
		t.Fatalf("group %d, %v", g, err)
	}
	if _, err := monitorGroup(procs, 1, "nothing like it"); err == nil {
		t.Fatal("no process holds it")
	}
	if g, err := monitorGroup([]proc{{1, 0, 1, 0, ""}, {10, 1, 10, 0, "echo 'it''s' fine"}, {20, 10, 20, 0, "sh -c eval 'echo '\\''it'\\''s'\\'' fine' < /dev/null"}}, 1, "echo 'it's' fine"); g != 20 || err != nil {
		t.Fatalf("quotes: group %d, %v", g, err)
	}
}

// A shell job's CPU time is its own group's, read live; work that is no shell, or whose output is not recorded, has none.
func TestJobsCPUIsTheJobsOwnGroupsCPUTime(t *testing.T) {
	out := filepath.Join(t.TempDir(), "b1.output")
	os.WriteFile(out, nil, 0o644)
	burn := `import time; e = time.process_time() + 1.2
while time.process_time() < e: pass
time.sleep(300)`
	start(t, "python3", "-c", fmt.Sprintf(`import subprocess, sys, time; subprocess.Popen([sys.executable, "-c", %q], stdout=open(%q, "a"), start_new_session=True); time.sleep(300)`, burn, out))
	r, _, _ := jobsRig(t, nil)
	started(r, "b1", out)
	jobs := []RunningJob{{ID: "b1", Type: "shell", Name: "shell: burn"}, {ID: "b2", Type: "shell", Name: "shell: unrecorded"}, {ID: "a1", Type: "agent", Name: "agent: review"}}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		got := JobsCPU(r.e.DB, r.ann, os.Getpid(), jobs)
		if len(got) > 1 {
			t.Fatalf("only the recorded shell has a CPU time: %v", got)
		}
		if got["b1"] >= 1 { // Linux's ps gives whole seconds
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the job's CPU never showed: %v", got)
		}
	}
	if got := JobsCPU(r.e.DB, r.ann, 0, jobs); len(got) != 0 {
		t.Fatalf("no terminal to look under: %v", got)
	}
	if got := groupCPU([]proc{{1, 0, 1, 5, ""}, {2, 1, 2, 1.5, ""}, {3, 2, 2, 2, ""}}, 2); got != 3.5 {
		t.Fatalf("group sum %v", got)
	}
}

// A server whose process is in a listed shell's group is that job's: it shows once, as a server; one outside every group is no job's.
func TestServerJobsNamesTheShellWhoseGroupHoldsTheServersProcess(t *testing.T) {
	out := filepath.Join(t.TempDir(), "b1.output")
	if err := os.WriteFile(out, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	start(t, "python3", "-c", fmt.Sprintf(`import subprocess, time; subprocess.Popen(["sleep", "300"], stdout=open(%q, "a"), start_new_session=True); time.sleep(300)`, out))
	outside := start(t, "sleep", "300")
	r, _, _ := jobsRig(t, nil)
	started(r, "b1", out)
	jobs := []RunningJob{{ID: "b1", Type: "shell", Name: "shell: dev"}}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if open, _ := holders([]string{out}); len(open[out]) > 0 {
			got := ServerJobs(r.e.DB, r.ann, os.Getpid(), jobs, map[int]int{5173: open[out][0], 9000: outside.Process.Pid})
			if len(got) != 1 || got[5173] != "b1" {
				t.Fatalf("got %v", got)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatal("the job never started")
		}
	}
}

func TestStopAllPressesCtrlXCtrlKTwiceOnlyWhileSomethingRuns(t *testing.T) {
	r, h, c := jobsRig(t, nil)
	if g := refused(c.call("agent.jobs.stop", map[string]any{"agent": "ann", "request_id": rid("none")})); g != "state" || len(h.sent) > 0 {
		t.Fatalf("with nothing running: gate %q, sent %q", g, h.sent)
	}
	r.e.Running = func(string) []RunningJob { return []RunningJob{{ID: "a1", Type: "agent", Name: "agent: review"}} }
	h.rows = []string{"", "────────────────────────────────", "❯ ", "────────────────────────────────", "  ? for shortcuts"} // its prompt
	result(t, c.call("agent.jobs.stop", map[string]any{"agent": "ann", "request_id": rid("all")}))
	if !slices.Equal(h.sent, []string{stopAllKeys, stopAllKeys}) {
		t.Fatalf("sent %q", h.sent)
	}
}

func TestStopAllPressesNothingOnCodex(t *testing.T) {
	r, h, c := jobsRig(t, []RunningJob{{ID: "b1", Type: "shell", Name: "sleep 40"}})
	r.e.Term.Driver = func(string) term.Driver { return codex.Screen{} }
	h.rows = []string{"  1 background terminal running · /ps to view · /stop to close", "", "› Ask Codex to do anything"}
	if gate := refused(c.call("agent.jobs.stop", map[string]any{"agent": "ann", "request_id": rid("codex")})); gate != "state" || len(h.sent) != 0 {
		t.Fatalf("gate %q, sent %q", gate, h.sent)
	}
}

// headlessChat is every terminal in Chat mode, its stream listing stops pieces of background work.
type headlessChat struct {
	stops, listed int
	running       string
	turn          bool
	ids           []string
	task          string
}

func (c *headlessChat) Headless(string) bool             { return true }
func (c *headlessChat) Interrupt(string) error           { return nil }
func (c *headlessChat) EndInput(string) error            { return nil }
func (c *headlessChat) Idle(string) (bool, bool)         { return !c.turn, true }
func (c *headlessChat) Background(string) (string, bool) { return c.running, true }
func (c *headlessChat) AtLimit(string) bool              { return false }

// state is the one reading of the session as compose gives it, from this chat's own word.
func (c *headlessChat) state(string) verdict.State {
	switch {
	case c.turn:
		return verdict.Working
	case c.running != "":
		return verdict.IdleWithBackground
	}
	return verdict.Idle
}
func (c *headlessChat) StopTask(_, id string) error { c.task = id; return nil }
func (c *headlessChat) StopBackground(_ string, ids []string) (int, error) {
	c.stops++
	c.ids = ids
	return c.listed, nil
}

func TestStopAllOnAChatSessionStopsEachPieceOnItsStreamAndTypesNothing(t *testing.T) {
	r, h, c := jobsRig(t, []RunningJob{{ID: "b1", Type: "shell", Name: "sleep 300"}})
	chat := &headlessChat{listed: 1, running: "sleep 300"}
	r.e.Term.Chat = chat
	result(t, c.call("agent.jobs.stop", map[string]any{"agent": "ann", "request_id": rid("chat")}))
	if chat.stops != 1 || len(h.sent) != 0 || !slices.Equal(chat.ids, []string{"b1"}) {
		t.Fatalf("stops %d, sent %q", chat.stops, h.sent)
	}
	chat.listed = 0
	if g := refused(c.call("agent.jobs.stop", map[string]any{"agent": "ann", "request_id": rid("chat2")})); g == "" {
		t.Fatal("a stream that lists nothing stopped something")
	}
}

// ended is hooks that saw the session end: they know nothing else.
type ended struct{}

func (ended) WaitIdle(string, time.Duration) (bool, bool) { return false, false }
func (ended) Background(string) (string, bool)            { return "", false }
func (ended) Settled(string) bool                         { return false }
func (ended) Session(string) (bool, bool)                 { return false, true }

func TestStopAllIsRefusedAtAShellADialogTheWallTheTerminalLockAndByAnotherHolder(t *testing.T) {
	r, h, c := jobsRig(t, []RunningJob{{ID: "a1", Type: "agent", Name: "agent: review"}})
	n := 0
	gate := func() string {
		n++
		return refused(c.call("agent.jobs.stop", map[string]any{"agent": "ann", "request_id": rid(fmt.Sprint("g", n))}))
	}
	h.rows = []string{"user@host ~ $"} // no composer box: not a session screen
	if g := gate(); g != "screen_blocker" {
		t.Fatalf("a shell: gate %q", g)
	}
	h.rows = []string{"Do you want to proceed?", "Enter to confirm · Esc to cancel"}
	if g := gate(); g != "screen_blocker" {
		t.Fatalf("a dialog: gate %q", g)
	}
	h.rows = []string{"", "────────────────────────────────", "❯ ", "────────────────────────────────", "  ? for shortcuts"}
	r.e.Wall = func(string) string { return r.ann + " is at its usage limit" }
	if g := gate(); g != "wall" {
		t.Fatalf("the wall: gate %q", g)
	}
	r.e.Wall = nil
	busy := lock.TakeTerminal(r.e.Home, r.ann) // the tick, mid-turn
	if g := gate(); g != "terminal_lock" {
		t.Fatalf("the tick holds the terminal: gate %q", g)
	}
	busy.Release()
	r.e.Term.Turns = ended{}
	if g := gate(); g != "state" {
		t.Fatalf("the hooks saw the session end, its composer still drawn: gate %q", g)
	}
	if _, err := r.e.Holds.Take(r.ann, "person", "sam"); err != nil {
		t.Fatal(err)
	}
	if g := gate(); g != "input_holder" {
		t.Fatalf("another holds it: gate %q", g)
	}
	if len(h.sent) != 0 {
		t.Fatalf("nothing was typed: %q", h.sent)
	}
}
