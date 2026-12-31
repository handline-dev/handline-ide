package macask

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The states of one ask: its window is up, or how it went. Answered is a window that went with no answer in the log.
const (
	Waiting  = "waiting"
	Allowed  = "allowed"
	Denied   = "denied"
	Answered = "answered"
)

// Ask is one window of a row: what macOS asks for and how it stands since At.
type Ask struct {
	Msg     string `json:"msg"`
	Service string `json:"service"`
	Name    string `json:"name"`
	State   string `json:"state"`
	At      int64  `json:"at"`
}

// Row is the windows one command raised: the agent it is of ("" when its process leads to none), the command as the agent's call
// says it, when the first was asked, whether the command is over, and each window.
type Row struct {
	Ref     string `json:"ref"` // its id on this machine: its first ask's msg and when it was asked
	Agent   string `json:"agent"`
	Pid     int    `json:"pid"`
	Command string `json:"command"`
	Call    string `json:"call"` // what Running compares, so the command's end is seen
	Since   int64  `json:"since"`
	Ended   bool   `json:"ended"`
	Asks    []Ask  `json:"asks"`
}

// Open is whether a window of the row is still up.
func (r *Row) Open() bool {
	for _, a := range r.Asks {
		if a.State == Waiting {
			return true
		}
	}
	return false
}

// Every is how often an open row is looked at: whether its windows are still up and its command still runs.
const Every = 5 * time.Second

// restartAfter is how long a log stream that ended waits to start again; refusedAfter, one that ended at once (macOS refused it).
const restartAfter, refusedAfter = 10 * time.Second, 10 * time.Minute

// windowShows is how many seconds after its log line a window is surely on the screen.
const windowShows = 3

// fileName is where the open rows are kept on this machine, so a restart goes on with them.
const fileName = "macos-asks.json"

// Watcher follows the permission windows and their commands on this machine and tells each change of a row (Tell).
type Watcher struct {
	Home    string
	AgentOf func(pid int) string
	// Command is the command an agent's process asked in, as its running call says it, else the process's own command line; call is what
	// Running is given back.
	Command func(agent string, pid int) (command, call string)
	// Running is whether the command still runs.
	Running func(agent string, pid int, call string) bool
	// OwnApp is the app this daemon is part of (its .app folder), "" for none: a window under its name with no agent behind it is still told.
	OwnApp string
	// Helper is the helper agents' programs start through (go/agentctl/agentstart), "" for none: macOS names it for their windows.
	Helper  string
	Windows func() (int, error) // the permission windows up now
	Tell    func(Row) error
	Log     func(format string, args ...any)
	Now     func() time.Time
	Stream  func(ctx context.Context) (io.ReadCloser, func() error, error) // the log stream's lines and its end (wait); nil runs log stream

	mu     sync.Mutex
	rows   map[string]*Row
	unsent map[string]bool
	// sending holds one send at a time, so an older copy of a row is never told after a newer one.
	sending sync.Mutex
}

func (w *Watcher) now() int64 {
	if w.Now != nil {
		return w.Now().Unix()
	}
	return time.Now().Unix()
}

func (w *Watcher) log(format string, args ...any) {
	if w.Log != nil {
		w.Log(format, args...)
	}
}

// Run follows until ctx is done: the rows kept are looked at first, then the log, and every Every while a row is open.
func (w *Watcher) Run(ctx context.Context) {
	w.mu.Lock()
	w.load()
	w.mu.Unlock()
	w.Look()
	followed := make(chan struct{})
	go func() {
		defer close(followed)
		w.follow(ctx)
	}()
	defer func() { <-followed }() // no row is told after Run returns
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.Look()
		}
	}
}

// follow reads the log stream, started again when it ends, until ctx is done.
func (w *Watcher) follow(ctx context.Context) {
	start := w.Stream
	if start == nil {
		start = logStream
	}
	told := false
	for ctx.Err() == nil {
		began := time.Now()
		out, wait, err := start(ctx)
		if err == nil {
			sc := bufio.NewScanner(out)
			sc.Buffer(make([]byte, 64<<10), 1<<20)
			for sc.Scan() {
				w.Line(sc.Bytes())
			}
			err = wait()
		}
		if ctx.Err() != nil {
			return
		}
		pause := restartAfter
		if time.Since(began) < restartAfter {
			pause = refusedAfter
			if !told { // once: a person who is no admin is refused every time
				w.log("macOS permission windows: the log stream is not read, so no window is told: %v", err)
				told = true
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// Line takes one line of the log stream.
func (w *Watcher) Line(line []byte) {
	asked, settled := ParseLine(line)
	switch {
	case asked != nil:
		w.asked(asked)
	case settled != nil:
		w.settled(settled)
	}
}

func (w *Watcher) asked(a *Asked) {
	agent := w.AgentOf(a.Pid)
	if agent == "" && !w.underOwnApp(a) {
		return
	}
	w.mu.Lock()
	w.load()
	var row *Row
	for _, r := range w.rows {
		if r.Pid == a.Pid && r.Agent == agent && r.Open() {
			row = r
		}
		for _, k := range r.Asks {
			if k.Msg == a.Msg {
				w.mu.Unlock()
				return
			}
		}
	}
	now := w.now()
	if row == nil {
		row = &Row{Ref: fmt.Sprintf("%s@%d", a.Msg, now), Agent: agent, Pid: a.Pid, Since: now} // tccd numbers its asks anew after a restart
		w.mu.Unlock()
		if w.Command != nil {
			row.Command, row.Call = w.Command(agent, a.Pid)
		}
		w.mu.Lock()
		w.rows[row.Ref] = row
	}
	row.Asks = append(row.Asks, Ask{Msg: a.Msg, Service: a.Service, Name: Name(a.Service), State: Waiting, At: now})
	w.changed(row)
	w.mu.Unlock()
	w.send()
}

// underOwnApp is whether a window names the app this daemon is part of, or the helper its agents start through, for a program that is not
// the app's own.
func (w *Watcher) underOwnApp(a *Asked) bool {
	in := func(app, p string) bool { return app != "" && strings.HasPrefix(p, app+"/") }
	return in(w.Helper, a.Owner) || (in(w.OwnApp, a.Owner) && !in(w.OwnApp, a.Binary))
}

func (w *Watcher) settled(s *Settled) {
	w.mu.Lock()
	w.load()
	found := false
	for _, r := range w.rows {
		for i := range r.Asks {
			if k := &r.Asks[i]; k.Msg == s.Msg && k.State == Waiting {
				k.State, k.At = stateOf(s.Value), w.now()
				w.changed(r)
				found = true
			}
		}
	}
	w.mu.Unlock()
	if found {
		w.send()
	}
}

func stateOf(value int) string {
	switch value {
	case 0:
		return Denied
	case 2:
		return Allowed
	}
	return Answered
}

// Look checks the rows: with no permission window up, each window still waiting went with no answer in the log; a command
// that stopped running is over. What was not told yet is told again.
func (w *Watcher) Look() {
	w.mu.Lock()
	w.load()
	var open, running []*Row
	for _, r := range w.rows {
		if r.Open() {
			open = append(open, r)
		}
		if !r.Ended {
			running = append(running, r)
		}
	}
	w.mu.Unlock()
	if len(open) > 0 && w.Windows != nil {
		if n, err := w.Windows(); err == nil && n == 0 {
			w.mu.Lock()
			now := w.now()
			for _, r := range open {
				for i := range r.Asks {
					if k := &r.Asks[i]; k.State == Waiting && now-k.At >= windowShows { // one just asked may not be drawn yet
						k.State, k.At = Answered, now
						w.changed(r)
					}
				}
			}
			w.mu.Unlock()
		}
	}
	for _, r := range running {
		if r.Ended || w.Running == nil {
			continue
		}
		if !w.Running(r.Agent, r.Pid, r.Call) {
			w.mu.Lock()
			r.Ended = true
			w.changed(r)
			w.mu.Unlock()
		}
	}
	w.send()
}

// changed marks row to be told; mu is held.
func (w *Watcher) changed(r *Row) {
	w.unsent[r.Ref] = true
	w.save()
}

// send tells each changed row, in the order they were asked, and forgets it once its command and windows ended and it was told.
func (w *Watcher) send() {
	w.sending.Lock()
	defer w.sending.Unlock()
	w.mu.Lock()
	var rows []Row
	for ref := range w.unsent {
		if r := w.rows[ref]; r != nil {
			rows = append(rows, copyRow(r))
		}
	}
	w.mu.Unlock()
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Since < rows[j].Since || rows[i].Since == rows[j].Since && rows[i].Ref < rows[j].Ref
	})
	var failed error
	for _, r := range rows {
		if w.Tell != nil {
			if err := w.Tell(r); err != nil {
				failed = err
				continue
			}
		}
		w.mu.Lock()
		if now := w.rows[r.Ref]; now != nil && sameRow(*now, r) {
			delete(w.unsent, r.Ref)
			if !now.Open() && now.Ended {
				delete(w.rows, r.Ref)
			}
			w.save()
		}
		w.mu.Unlock()
	}
	if failed != nil {
		w.log("macOS permission windows: not told, tried again in %s: %v", Every, failed)
	}
}

func copyRow(r *Row) Row {
	c := *r
	c.Asks = append([]Ask(nil), r.Asks...)
	return c
}

func sameRow(a, b Row) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// kept is what the file holds: the rows still being followed and which of them are still to tell.
type kept struct {
	Rows   []*Row   `json:"rows"`
	Unsent []string `json:"unsent"`
}

// load reads the file once; mu is held.
func (w *Watcher) load() {
	if w.rows != nil {
		return
	}
	w.rows, w.unsent = map[string]*Row{}, map[string]bool{}
	b, err := os.ReadFile(filepath.Join(w.Home, fileName))
	if err != nil {
		return
	}
	var k kept
	if json.Unmarshal(b, &k) != nil {
		return
	}
	for _, r := range k.Rows {
		w.rows[r.Ref] = r
	}
	for _, ref := range k.Unsent {
		w.unsent[ref] = true
	}
}

// save writes the file; mu is held. A machine that cannot write it starts with no row after a restart.
func (w *Watcher) save() {
	k := kept{Rows: []*Row{}, Unsent: []string{}}
	for _, r := range w.rows {
		k.Rows = append(k.Rows, r)
	}
	for ref := range w.unsent {
		k.Unsent = append(k.Unsent, ref)
	}
	sort.Slice(k.Rows, func(i, j int) bool { return k.Rows[i].Ref < k.Rows[j].Ref })
	sort.Strings(k.Unsent)
	b, _ := json.Marshal(k)
	path := filepath.Join(w.Home, fileName)
	tmp := path + ".tmp"
	err := os.WriteFile(tmp, b, 0o600)
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		w.log("macOS permission windows: %v", err)
	}
}
