package housekeeping

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/handline/handline/go/scheduler/procload"
)

func TestRunningRowsDistinguishNoListenersFromAnUnknownScan(t *testing.T) {
	for _, known := range []bool{false, true} {
		t.Run(map[bool]string{false: "unknown", true: "known empty"}[known], func(t *testing.T) {
			w := newWorld()
			w.procs = []procload.Proc{proc(100, 1, "a1", "node")}
			w.o.Listening = func() ([]procload.Listener, bool) { return nil, known }
			if err := w.o.Check(t0); err != nil {
				t.Fatal(err)
			}
			rows := w.o.Rows()
			if len(rows) != 1 || (rows[0].Listeners != nil) != known {
				t.Fatalf("rows=%+v", rows)
			}
			wire, err := json.Marshal(rows[0])
			if err != nil {
				t.Fatal(err)
			}
			var data map[string]any
			if err := json.Unmarshal(wire, &data); err != nil {
				t.Fatal(err)
			}
			value, present := data["listeners"]
			if present != known || known && len(value.([]any)) != 0 {
				t.Fatalf("wire=%s", wire)
			}
		})
	}
}

const (
	away = int64(1800)
	t0   = int64(1_000_000)
)

// world is a sweep over a fake process list; ended records the pids of each tree it ended.
type world struct {
	o        *Orphans
	procs    []procload.Proc
	sessions map[string]Here
	booted   []string
	watched  bool
	holds    bool
	pinned   []string
	cwds     map[int]string
	listen   []procload.Listener
	shown    []int
	unknown  bool // no app has told of its web tabs
	ended    [][]int
}

func newWorld() *world {
	w := &world{sessions: map[string]Here{}, cwds: map[int]string{}}
	w.o = w.sweep()
	return w
}

// sweep is a cleaner of this world, as a daemon that has just started has one.
func (w *world) sweep() *Orphans {
	return &Orphans{Log: func(string) {}, Self: 10, App: "/Apps/Handline.app",
		Processes:       func() ([]procload.Proc, bool) { return w.procs, true },
		Sessions:        func() (map[string]Here, error) { return w.sessions, nil },
		SimulatorAgents: func(int64) ([]string, error) { return w.booted, nil },
		Watched:         func(string) bool { return w.watched },
		Holds:           func(string) bool { return w.holds },
		Listening:       func() ([]procload.Listener, bool) { return w.listen, true },
		Shown:           func() ([]int, bool) { return w.shown, !w.unknown },
		Pinned:          func() ([]string, error) { return w.pinned, nil },
		Cwd:             func(pid int) string { return w.cwds[pid] },
		End: func(t Thing) error {
			var pids []int
			for _, p := range t.Procs {
				pids = append(pids, p.PID)
			}
			slices.Sort(pids)
			w.ended = append(w.ended, pids)
			return nil
		}}
}

// proc is a process of agent ("" for none) under ppid.
func proc(pid, ppid int, agent, cmd string) procload.Proc {
	return procload.Proc{PID: pid, PPID: ppid, Agent: agent, Mine: agent != "", Cmd: cmd, Start: t0 - 10_000}
}

// after runs the sweep at t0 and again once the wait is over, and gives what that ended.
func (w *world) after(t *testing.T) [][]int {
	t.Helper()
	for _, now := range []int64{t0, t0 + away} {
		w.ended = nil
		if err := w.o.Check(now); err != nil {
			t.Fatal(err)
		}
	}
	slices.SortFunc(w.ended, slices.Compare)
	return w.ended
}

func want(t *testing.T, got [][]int, trees ...[]int) {
	t.Helper()
	if !slices.EqualFunc(got, trees, slices.Equal) {
		t.Errorf("ended %v, want %v", got, trees)
	}
}

func TestOrphansEndsAnyProgramOfAnAgentWithNoSession(t *testing.T) {
	w := newWorld()
	w.procs = []procload.Proc{proc(100, 1, "a1", "node server.js"), proc(101, 100, "a1", "esbuild")}
	if err := w.o.Check(t0); err != nil {
		t.Fatal(err)
	}
	if err := w.o.Check(t0 + away - 1); err != nil {
		t.Fatal(err)
	}
	if len(w.ended) != 0 {
		t.Fatalf("ended %v before the wait was over", w.ended)
	}
	want(t, w.after(t), []int{100, 101})
}

func TestOrphansReportsOnlySuccessfulEnds(t *testing.T) {
	w := newWorld()
	w.procs = []procload.Proc{proc(100, 1, "a1", "node"), proc(200, 1, "a2", "worker")}
	w.o.End = func(thing Thing) error {
		if thing.Procs[0].PID == 200 {
			return errors.New("cannot end")
		}
		return nil
	}
	var reported []int
	w.o.Ended = func(thing Thing) { reported = append(reported, thing.Procs[0].PID) }
	w.after(t)
	if !slices.Equal(reported, []int{100}) {
		t.Fatalf("reported %v", reported)
	}
}

// A session that comes back, or a daemon that restarts, begins the wait again.
func TestOrphansWaitBeginsAgain(t *testing.T) {
	w := newWorld()
	w.procs = []procload.Proc{proc(100, 1, "a1", "node")}
	for i, step := range []func(){func() {}, func() { w.sessions["a1"] = Here{} }, func() { delete(w.sessions, "a1") }, func() { w.o = w.sweep() }} {
		step()
		if err := w.o.Check(t0 + int64(i)*(away-1)); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.ended) != 0 {
		t.Errorf("ended %v", w.ended)
	}
}

func TestOrphansShellWhoseEnvironmentCannotBeRead(t *testing.T) {
	shell := proc(100, 1, "", "/bin/sh bench.sh")
	shell.Hidden = true
	w := newWorld()
	w.procs = []procload.Proc{shell, proc(101, 100, "a1", "node"), proc(102, 101, "a1", "node")}
	want(t, w.after(t), []int{100, 101, 102})

	w = newWorld()
	w.procs = []procload.Proc{shell, proc(101, 100, "a1", "node"), proc(102, 100, "a2", "node")}
	want(t, w.after(t))

	login := shell
	login.Cmd = "-zsh"
	w = newWorld()
	w.procs = []procload.Proc{login, proc(101, 100, "a1", "node")}
	want(t, w.after(t), []int{101})
}

func TestOrphansNeverTouched(t *testing.T) {
	own := proc(100, 1, "", "handlined")
	own.Own = true
	other := proc(106, 1, "a1", "node")
	other.Mine = false
	w := newWorld()
	w.procs = []procload.Proc{
		own,
		proc(1000, 1, "", "node"), // what no agent started
		proc(101, 1, "a1", "/usr/bin/tmux -L x new"),
		proc(102, 1, "a1", "adb -L tcp:5037 fork-server server"),
		proc(103, 1, "a1", "/Apps/Handline.app/Contents/Resources/hl sim _serve"),
		proc(104, 1, "a1", "/Xcode.app/Contents/Developer/Applications/Simulator.app/Contents/MacOS/Simulator"),
		proc(10, 1, "a1", "handlined"),
		other,
	}
	want(t, w.after(t))
}

// With a session here, only what an older conversation left behind goes: not what this one started, what still has its parent (the
// session itself after /clear), or a detached job.
func TestOrphansNewerConversation(t *testing.T) {
	w := newWorld()
	w.sessions["a1"] = Here{Began: t0 - 5000}
	young := proc(101, 1, "a1", "node new")
	young.Start = t0 - 4000
	job := proc(102, 1, "a1", "node job")
	job.Job = true
	w.procs = []procload.Proc{proc(100, 1, "a1", "node old"), young, job, proc(200, 50, "a1", "claude"), proc(201, 200, "a1", "node"),
		proc(50, 1, "", "tmux")}
	if err := w.o.Check(t0); err != nil {
		t.Fatal(err)
	}
	want(t, w.ended, []int{100})
}

func TestOrphansSimulator(t *testing.T) {
	sim := proc(100, 1, "a1", "launchd_sim /x/CoreSimulator/Devices/ABC/data/run.plist")
	w := newWorld()
	w.booted = []string{"a1", "a2"}
	w.procs = []procload.Proc{sim, proc(101, 100, "a1", "SpringBoard")}
	w.sessions["a2"] = Here{}
	want(t, w.after(t))
	delete(w.sessions, "a2")
	w.o = w.sweep()
	want(t, w.after(t), []int{100, 101})
	w.watched = true
	w.o = w.sweep()
	want(t, w.after(t))
	if got := simulatorUDID(sim.Cmd); got != "ABC" {
		t.Errorf("udid %q", got)
	}
}

func TestOrphansPinnedFolder(t *testing.T) {
	w := newWorld()
	w.pinned = []string{"/work/kept"}
	w.cwds[100], w.cwds[200] = "/work/kept/app", "/work/dev"
	w.procs = []procload.Proc{proc(100, 1, "a1", "node"), proc(200, 1, "a1", "node")}
	want(t, w.after(t), []int{200})
}

// A server stays while its address is open in a web tab, or while it cannot be said whether it is; what the person asked for stays.
func TestOrphansKeptServersAndAskedFor(t *testing.T) {
	w := newWorld()
	asked := proc(300, 1, "a1", "node")
	asked.Asked = "a preview for the person"
	w.procs = []procload.Proc{proc(100, 1, "a1", "vite"), proc(101, 100, "a1", "esbuild"), proc(200, 1, "a1", "node"), asked}
	w.listen = []procload.Listener{{PID: 101, Port: 5173}, {PID: 200, Port: 8080}}
	w.shown = []int{5173}
	want(t, w.after(t), []int{200})
	w.unknown, w.o = true, w.sweep()
	want(t, w.after(t))
	w.unknown, w.shown, w.o = false, nil, w.sweep()
	want(t, w.after(t), []int{100, 101}, []int{200})
}

// A device held through hl sim stays across its agent's conversations, and goes as any program once the agent has no session.
func TestOrphansHeldEmulator(t *testing.T) {
	w := newWorld()
	w.holds, w.sessions["a1"] = true, Here{Began: t0 - 5000}
	w.procs = []procload.Proc{proc(100, 1, "a1", "/sdk/emulator/qemu/qemu-system-aarch64-headless -avd x")}
	want(t, w.after(t))
	delete(w.sessions, "a1")
	want(t, w.after(t), []int{100})
}

// hl sim's driver and what it runs are Handline's own, and a tree whose folder cannot be read is not taken for being outside a
// pinned one.
func TestOrphansDriverAndUnreadableFolder(t *testing.T) {
	w := newWorld()
	w.procs = []procload.Proc{proc(100, 1, "a1", "hl sim _serve /tmp/s ABC"), proc(101, 100, "a1", "xcodebuild test")}
	want(t, w.after(t))
	w.o, w.pinned, w.procs = w.sweep(), []string{"/work/kept"}, []procload.Proc{proc(200, 1, "a1", "node")}
	want(t, w.after(t))
}

// A pid of the sample that is another process by now is left alone.
func TestStillThoseDropsAReusedPID(t *testing.T) {
	self := procload.Proc{PID: os.Getpid(), Start: 1}
	if got, err := stillThose([]procload.Proc{self}); err != nil || len(got) != 0 {
		t.Errorf("%v, %v", got, err)
	}
}

func TestListOnlyReportsEachTreeOnce(t *testing.T) {
	told := 0
	end := ListOnly(func(Thing) error { told++; return nil })
	for range 3 {
		if err := end(Thing{Procs: []procload.Proc{proc(100, 1, "a1", "node")}}); err != nil {
			t.Fatal(err)
		}
	}
	if told != 1 {
		t.Errorf("told %d times", told)
	}
}

// A row says how a thing stands, and a person's Stop ends it whatever that is, through neither the wait nor the list-only end.
func TestRunningRowsAndStop(t *testing.T) {
	w := newWorld()
	var killed []int
	w.o.Kill = func(thing Thing) error { killed = append(killed, thing.Procs[0].PID); return nil }
	asked, server := proc(100, 1, "a1", "node"), proc(200, 1, "a1", "python3 -m http.server")
	asked.Asked = "a preview"
	w.procs = []procload.Proc{asked, server, proc(201, 200, "a1", "worker"), proc(300, 1, "a1", "yes")}
	w.listen, w.shown = []procload.Listener{{PID: 200, Addr: "127.0.0.1", Port: 8000}, {PID: 200, Addr: "::1", Port: 8000}, {PID: 200, Addr: "127.0.0.1", Port: 8000}, {PID: 201, Addr: "0.0.0.0", Port: 9000}}, []int{8000}
	if err := w.o.Check(t0); err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, r := range w.o.Rows() {
		rows[r.ID] = r.Kind + " " + r.State + " " + r.Reason
		if r.ID == "200.990000" && (!slices.Equal(r.Ports, []int{8000, 9000}) || r.Listeners == nil || !slices.Equal(*r.Listeners, []Listener{{Address: "127.0.0.1", Port: 8000}, {Address: "::1", Port: 8000}, {Address: "0.0.0.0", Port: 9000}})) {
			t.Errorf("server listeners=%v ports=%v", r.Listeners, r.Ports)
		}
	}
	want := map[string]string{"100.990000": "app asked a preview", "200.990000": "server web_tab ", "300.990000": "app left_over "}
	if !maps.Equal(rows, want) {
		t.Errorf("rows %v", rows)
	}
	results, err := w.o.Stop([]string{"100.990000", "9.9"}, t0)
	if err != nil || len(results) != 2 || !results[0].Stopped || results[1].Stopped {
		t.Errorf("stopped %+v, %v", results, err)
	}
	if !slices.Equal(killed, []int{100}) || len(w.ended) != 0 || len(w.o.Rows()) != 2 {
		t.Errorf("killed %v, swept %v, rows %d", killed, w.ended, len(w.o.Rows()))
	}
}
