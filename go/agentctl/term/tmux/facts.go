package tmux

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A pane's process and its agent and shell stamps last as long as the pane, so one list-panes of every pane answers them all, kept
// until the server's socket changes (a new server reuses pane ids) or this program changes a pane. While a hold is open (one tick), the
// list of panes is kept too: every reader in it shares one read, and a change made here drops it.

// paneFact is what lasts of one pane.
type paneFact struct {
	pid          int
	agent, shell string
}

// sockID tells one server's socket file from the next one's at the same path.
type sockID struct {
	ino   uint64
	mtime time.Time
	mode  os.FileMode
}

type paneMemo struct {
	mu    sync.Mutex
	gen   uint64 // moves on every change made here; a read that began before it is not kept
	sock  string
	id    sockID
	facts map[string]paneFact // nil: nothing kept
	holds int
	held  bool      // facts were read inside the open hold
	at    time.Time // when facts were read
}

// heldFor is how long a hold keeps one listing: a tick that waits on a terminal for long reads again, so a pane gone meanwhile is not
// listed to the daemon's other readers for the whole wait.
const heldFor = 3 * time.Second

var memos sync.Map // socket name -> *paneMemo

func (t Tmux) memo() *paneMemo {
	m, _ := memos.LoadOrStore(t.Socket, &paneMemo{})
	return m.(*paneMemo)
}

const factsFormat = "#{pane_id}\t#{pane_pid}\t#{" + AgentOption + "}\t#{" + ShellOption + "}\t#{socket_path}"

// mutating is the tmux commands that open, end, restart or stamp a pane.
var mutating = map[string]bool{"new-session": true, "new-window": true, "split-window": true, "kill-pane": true, "kill-window": true,
	"kill-session": true, "kill-server": true, "respawn-pane": true, "respawn-window": true, "set-option": true}

func (m *paneMemo) drop() {
	m.mu.Lock()
	m.gen++
	m.facts, m.held = nil, false
	m.mu.Unlock()
}

// Hold keeps the list of panes from its first read until the returned func is called, unless a pane is changed here meanwhile.
func (t Tmux) Hold() (release func()) {
	m := t.memo()
	m.mu.Lock()
	m.holds++
	m.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			if m.holds--; m.holds == 0 {
				m.held = false
			}
			m.mu.Unlock()
		})
	}
}

// panes is every pane's lasting facts; nil when tmux cannot say, empty when no server runs. fresh reads again unless a hold has them.
func (t Tmux) panes(fresh bool) map[string]paneFact {
	m := t.memo()
	m.mu.Lock()
	if m.facts != nil && (m.held && time.Since(m.at) < heldFor || !fresh && sameSock(m.sock, m.id)) {
		f := m.facts
		m.mu.Unlock()
		return f
	}
	gen := m.gen
	m.mu.Unlock()
	code, out, err := t.tmux(tmuxTimeout, "", "list-panes", "-a", "-F", factsFormat)
	var facts map[string]paneFact
	sock := ""
	switch {
	case code == 0:
		facts, sock = parseFacts(out)
	case noServerSays(err):
		facts = map[string]paneFact{}
	default:
		return nil
	}
	m.mu.Lock()
	if m.gen == gen {
		m.facts, m.sock, m.id, m.at = facts, sock, sockOf(sock), time.Now()
		m.held = m.holds > 0
	}
	m.mu.Unlock()
	return facts
}

// fact is handle's lasting facts; known false when tmux cannot say or does not list it. A pane that ended since the last listing is still
// known until the next one (every ListTerminals outside a hold).
func (t Tmux) fact(handle string) (paneFact, bool) {
	if !paneRE.MatchString(handle) {
		return paneFact{}, false
	}
	kept := t.panes(false)
	if kept == nil {
		return paneFact{}, false // tmux cannot say: asked once
	}
	if f, ok := kept[handle]; ok {
		return f, true
	}
	f, ok := t.panes(true)[handle] // a pane opened since the last read
	return f, ok
}

func parseFacts(out string) (map[string]paneFact, string) {
	facts, sock := map[string]paneFact{}, ""
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 || !paneRE.MatchString(f[0]) {
			continue
		}
		pid, _ := strconv.Atoi(f[1])
		facts[f[0]] = paneFact{pid: pid, agent: f[2], shell: f[3]}
		sock = f[4]
	}
	return facts, sock
}

func sockOf(path string) sockID {
	if path == "" {
		return sockID{}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return sockID{}
	}
	id := sockID{mtime: fi.ModTime(), mode: fi.Mode()}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		id.ino = uint64(st.Ino)
	}
	return id
}

// sameSock is whether the socket at path is still the one id was read from; an empty path (no server was running) is never the same.
func sameSock(path string, id sockID) bool {
	return path != "" && id != (sockID{}) && sockOf(path) == id
}

func noServerSays(err string) bool {
	low := strings.ToLower(err)
	for _, m := range noServer {
		if strings.Contains(low, m) {
			return true
		}
	}
	return false
}
