package housekeeping

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

const desk = "/work/app.worktrees.noindex/dev"

// world is a sweep over a fake process list at now; stopped records the pids it was asked to stop.
type world struct {
	t       *testing.T
	d       *sql.DB
	o       *Orphans
	now     int64
	procs   []Proc
	cwds    map[int]string
	running []Running
	jobs    map[int]string
	stopped []int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	w := &world{t: t, d: d, now: 1_000_000, cwds: map[int]string{}}
	w.o = &Orphans{Home: "/srv/hl", Log: func(string) {},
		Running: func() ([]Running, error) { return w.running, nil },
		JobOf:   func(pid int) (string, error) { return w.jobs[pid], nil },
		List:    func() ([]Proc, error) { return slices.Clone(w.procs), nil },
		Cwd:     func(pid int) string { return w.cwds[pid] },
		Stop:    func(pid int) error { w.stopped = append(w.stopped, pid); return nil }}
	w.exec("INSERT INTO worktree_folders(path, repo) VALUES(?, '/work/app')", desk)
	return w
}

func (w *world) exec(q sqltext.SQL, args ...any) {
	w.t.Helper()
	storetest.Exec(w.t, w.d, q, args...)
}

// works has agent in worktree, its session begun at each start in turn; closed is when it was closed, nil while it runs.
func (w *world) works(agent, worktree string, closed any, starts ...start) {
	w.t.Helper()
	w.exec("INSERT INTO agent_state(agent, state, updated, worktree, closed_at) VALUES(?, 'IDLE', 0, ?, ?)", agent, worktree, closed)
	for _, s := range starts {
		w.exec("INSERT INTO p_7031.session_starts(agent, ts, session_id, cause, resumed, text, prompt) VALUES(?, ?, ?, 'wake', ?, '', '')", agent, w.now-s.ago, s.id, s.resumed)
	}
}

type start struct {
	ago     int64
	id      string
	resumed bool
}

// up adds a process left to init ago seconds after its start, working in cwd.
func (w *world) up(pid int, ago int64, cwd, cmd string) {
	w.procs = append(w.procs, Proc{PID: pid, PPID: 1, Age: time.Duration(ago) * time.Second, Command: cmd})
	w.cwds[pid] = cwd
}

func (w *world) run() {
	w.t.Helper()
	if err := w.o.Check(w.d, w.now); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) wantStopped(pids ...int) {
	w.t.Helper()
	if !slices.Equal(w.stopped, pids) {
		w.t.Fatalf("stopped %v, want %v", w.stopped, pids)
	}
}

const hour = int64(3600)

func TestAProcessIsStoppedOnceNoSessionItServedIsLeft(t *testing.T) {
	for name, c := range map[string]struct {
		closed any
		starts []start
		gone   bool
	}{
		"the session that started it runs":             {starts: []start{{ago: 5 * hour, id: "a"}}},
		"that session, resumed since":                  {starts: []start{{ago: 5 * hour, id: "a"}, {ago: hour, id: "a", resumed: true}}},
		"a newer session works there":                  {starts: []start{{ago: 5 * hour, id: "a"}, {ago: hour, id: "b"}}, gone: true},
		"a session whose beginning is not known":       {starts: []start{{ago: hour, id: "a", resumed: true}}},
		"a session with no start kept":                 {},
		"its session closed a moment ago":              {closed: 60, starts: []start{{ago: 5 * hour, id: "a"}}},
		"its session closed for longer than that wait": {closed: hour, starts: []start{{ago: 5 * hour, id: "a"}}, gone: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if ago, ok := c.closed.(int); ok {
				c.closed = w.now - int64(ago)
			} else if ago, ok := c.closed.(int64); ok {
				c.closed = w.now - ago
			}
			w.works("a1", desk, c.closed, c.starts...)
			w.up(500, 3*hour, desk+"/apps/web", "npm exec vite --port 5173")
			w.run()
			if !c.gone {
				w.wantStopped()
				return
			}
			w.wantStopped(500)
			var n int
			if err := w.d.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'orphan_stopped'").Scan(&n); err != nil || n != 1 {
				t.Fatalf("%d events, %v", n, err)
			}
		})
	}
}

// An agent's browser is its own wherever it was started from: the desk may have another agent's session by now.
func TestABrowserIsJudgedByTheAgentWhoseProfileItHas(t *testing.T) {
	w := newWorld(t)
	w.works("a1", "/work/app.worktrees.noindex/other", nil, start{ago: 5 * hour, id: "a"})
	w.works("a2", desk, nil, start{ago: hour, id: "b"})
	chrome := func(dir string) string { return "Google Chrome --user-data-dir=" + dir + " --headless=new about:blank" }
	w.up(600, 3*hour, desk, chrome("/srv/hl/agents/a1/browser/profile"))
	w.up(601, 3*hour, "/", chrome("/srv/hl/agents/a2/browser/profile"))
	w.up(602, 3*hour, "/", chrome(desk+"/.tmp/profile"))
	w.run()
	w.wantStopped(601, 602)
}

// What the board's rows miss of a session at work keeps its processes too.
func TestASessionTheBoardMissesKeepsItsProcesses(t *testing.T) {
	fresh, closed := start{ago: hour, id: "b"}, start{ago: 5 * hour, id: "a"}
	for name, c := range map[string]struct {
		set  func(w *world)
		gone bool
	}{
		"none":                                   {set: func(w *world) { w.works("a1", desk, nil, closed, fresh) }, gone: true},
		"it was started in a folder of its desk": {set: func(w *world) { w.works("a1", desk+"/apps/other", nil, closed) }},
		"its row names the repository too":       {set: func(w *world) { w.works("a1", "app::"+desk, nil, closed) }},
		"it runs though its agent is marked closed": {set: func(w *world) {
			w.works("a1", desk, w.now-hour, closed)
			w.running = []Running{{Cwd: desk, SessionID: "a"}}
		}},
		"it went back to the older conversation": {set: func(w *world) {
			w.works("a1", desk, nil, closed, fresh)
			w.running = []Running{{Cwd: desk, SessionID: "a"}}
		}},
		"a conversation the board never saw": {set: func(w *world) {
			w.works("a1", desk, nil, closed, fresh)
			w.running = []Running{{Cwd: desk, SessionID: "x"}}
		}},
		"the process is its agent's detached job": {set: func(w *world) {
			w.works("a1", desk, nil, closed, fresh)
			w.jobs = map[int]string{500: "a1"}
		}},
		"another session shares the desk": {set: func(w *world) {
			w.works("a1", desk, nil, fresh)
			w.works("a2", desk, nil, closed)
		}},
		"it was started after the desk's last session closed": {set: func(w *world) { w.works("a1", desk, w.now-4*hour, closed) }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			c.set(w)
			w.up(500, 3*hour, desk+"/apps/web", "npm exec vite")
			w.run()
			if c.gone {
				w.wantStopped(500)
			} else {
				w.wantStopped()
			}
		})
	}
}

func TestNothingIsStoppedWhenTheRunningSessionsCannotBeTold(t *testing.T) {
	w := newWorld(t)
	w.works("a1", desk, nil, start{ago: hour, id: "b"})
	w.up(500, 3*hour, desk, "yes")
	w.o.Running = func() ([]Running, error) { return nil, errors.New("unreadable") }
	if err := w.o.Check(w.d, w.now); err == nil {
		t.Fatal("no error")
	}
	w.wantStopped()
}

func TestNothingElseIsStopped(t *testing.T) {
	w := newWorld(t)
	w.works("a1", desk, nil, start{ago: hour, id: "b"})
	w.works("a2", "/work/app.worktrees.noindex/mine", nil, start{ago: hour, id: "c"})
	w.exec("INSERT INTO worktree_folders(path, repo, pinned_to) VALUES('/work/app.worktrees.noindex/mine', '/work/app', 'founder')")
	w.up(501, 600, desk, "yes")                                                               // too young
	w.up(502, 3*hour, desk, "/Applications/Slack.app/Contents/MacOS/Slack")                   // not the agents' work
	w.up(503, 3*hour, "/elsewhere", "yes")                                                    // a folder of no agent
	w.up(504, 3*hour, "/work/else.worktrees.noindex/dev", "yes")                              // a worktree the board does not know
	w.up(505, 3*hour, "/work/app.worktrees.noindex/mine", "npm exec vite")                    // a person's own worktree
	w.up(506, 3*hour, "", "node /x/node_modules/.bin/vitest run")                             // its folder is unknown
	w.up(507, 3*hour, desk, "Google Chrome --user-data-dir=/elsewhere/x")                     // a person's Chrome
	w.up(508, 3*hour, desk+"2", "yes")                                                        // a folder beside the desk
	w.procs = append(w.procs, Proc{PID: 509, PPID: 4000, Age: 3 * time.Hour, Command: "yes"}) // it has a parent
	w.cwds[509] = desk
	w.run()
	w.wantStopped()
}

func TestEachKindOfOurWorkIsRecognised(t *testing.T) {
	for kind, cmd := range map[string]string{
		"yes":             "/usr/bin/yes",
		"headless Chrome": "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --headless=new --user-data-dir=/tmp/x --remote-debugging-port=0",
		"vitest":          "node /w/node_modules/vitest/vitest.mjs run",
		"vite":            "node /w/node_modules/.bin/vite --port 5173",
		"go test binary":  "/var/folders/ab/T/go-build123/b001/compose.test -test.v",
		"Electron":        "/w/node_modules/electron/dist/Electron.app/Contents/MacOS/Electron .",
	} {
		if got := kindOf(cmd); got != kind {
			t.Errorf("%q: %q, want %q", cmd, got, kind)
		}
	}
}

func TestTheSweepLooksOnceEveryTenMinutes(t *testing.T) {
	w := newWorld(t)
	w.works("a1", desk, nil, start{ago: hour, id: "b"})
	w.up(900, 3*hour, desk, "yes")
	w.run()
	w.now += OrphanEvery - 1
	w.run()
	w.wantStopped(900)
	w.now++
	w.run()
	w.wantStopped(900, 900)
}

func TestPSOutputIsReadWithItsElapsedTimes(t *testing.T) {
	got := parsePS(strings.Join([]string{
		"    1     0 12-03:04:05 /sbin/launchd",
		"  500     1    31:00 yes",
		"  501   500       05 bad",
		"  502     1 02:00:00 node /w/node_modules/.bin/vite --port 1",
	}, "\n"))
	if len(got) != 3 || got[1].Age != 31*time.Minute || got[2].Age != 2*time.Hour || got[0].Age != 12*24*time.Hour+3*time.Hour+4*time.Minute+5*time.Second ||
		got[2].Command != "node /w/node_modules/.bin/vite --port 1" {
		t.Fatalf("%+v", got)
	}
}
