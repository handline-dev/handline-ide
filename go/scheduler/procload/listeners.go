package procload

import (
	"cmp"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// ListenEvery is how often the machine's listening sockets are read (a multiple of Every).
const ListenEvery = 15

// Listener is one TCP socket a process listens on.
type Listener struct {
	PID  int
	Addr string // 127.0.0.1, ::1, 0.0.0.0 (any IPv4), :: (any IPv6) or an interface's address
	Port int
}

// Server is a Listener of an agent's process, with the command and start of the process.
type Server struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port"`
	Addr    string `json:"address"`
	Command string `json:"command"`
	Since   int64  `json:"since"` // epoch seconds the process began
	Page    bool   `json:"page"`
}

// sessionRoots are the executables of an agent's own session.
var sessionRoots = map[string]bool{"claude": true, "codex": true}

var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true, "tcsh": true, "csh": true}

// lsofListeners reads every listening TCP socket in one lsof call.
func lsofListeners(parent context.Context) ([]Listener, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pPtn")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	return lsofResult(out, err)
}

// lsofResult reads the end of an lsof run: lsof exits 1 with no output when nothing listens, which is an empty read, not a failed one.
func lsofResult(out []byte, err error) ([]Listener, error) {
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && len(out) == 0 {
			return []Listener{}, nil
		}
		return nil, err
	}
	return parseLsof(string(out)), nil
}

// parseLsof reads `lsof -F pPtn`: p starts a process, then each socket gives its type (IPv4 or IPv6) and name (host:port, "*" for any).
func parseLsof(out string) []Listener {
	var res []Listener
	pid, v6 := 0, false
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
		case 't':
			v6 = line[1:] == "IPv6"
		case 'n':
			i := strings.LastIndexByte(line, ':')
			if i < 2 || pid == 0 {
				continue
			}
			port, err := strconv.Atoi(line[i+1:])
			if err != nil || port < 1 || port > 65535 {
				continue
			}
			addr := strings.Trim(line[1:i], "[]")
			if addr == "*" {
				addr = "0.0.0.0"
				if v6 {
					addr = "::"
				}
			}
			res = append(res, Listener{PID: pid, Addr: addr, Port: port})
		}
	}
	return res
}

// addrRank orders the addresses one process listens on for a port: the one a client opens first.
func addrRank(a string) int {
	switch a {
	case "127.0.0.1":
		return 0
	case "0.0.0.0":
		return 1
	case "::1":
		return 2
	case "::":
		return 3
	}
	return 4
}

// serversOf splits the listeners by the agent that owns their process, leaving out those of the session itself, of the daemon and of the
// panes, and those whose process is not in the table or not proven this home's (Proc.Mine).
func serversOf(listeners []Listener, procs []Proc, panes map[string]int, self int) map[string][]Server {
	return serversOfWithSID(listeners, procs, panes, self, unix.Getsid)
}

func serversOfWithSID(listeners []Listener, procs []Proc, panes map[string]int, self int, getsid func(int) (int, error)) map[string][]Server {
	byPID := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
	}
	paneRoot := map[int]bool{}
	for _, pid := range panes {
		paneRoot[pid] = true
	}
	sessionOf := func(p Proc) bool { // the agent's session process, or a direct child of it that is not a shell
		if matchesProgram(p, sessionRoots) {
			return true
		}
		up, ok := byPID[p.PPID]
		if !ok || up.Agent != p.Agent || !matchesProgram(up, sessionRoots) || matchesProgram(p, shells) {
			return false
		}
		if matchesProgram(up, map[string]bool{"codex": true}) {
			sid, err := getsid(p.PID)
			return err != nil || sid != p.PID
		}
		return true
	}
	best := map[[2]int]Listener{}
	for _, l := range listeners {
		p, ok := byPID[l.PID]
		if !ok || p.Agent == "" || !p.Mine || p.Gone || l.PID == self || paneRoot[l.PID] || sessionOf(p) {
			continue
		}
		k := [2]int{l.PID, l.Port}
		if cur, has := best[k]; !has || addrRank(l.Addr) < addrRank(cur.Addr) || addrRank(l.Addr) == addrRank(cur.Addr) && l.Addr < cur.Addr {
			best[k] = l
		}
	}
	out := map[string][]Server{}
	for _, l := range best {
		p := byPID[l.PID]
		out[p.Agent] = append(out[p.Agent], Server{PID: l.PID, Port: l.Port, Addr: l.Addr, Command: p.Cmd, Since: p.Start})
	}
	for _, s := range out {
		slices.SortFunc(s, func(a, b Server) int { return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.PID, b.PID)) })
	}
	return out
}

func (t *Tracker) sessionID(pid int) (int, error) {
	if t.Getsid != nil {
		return t.Getsid(pid)
	}
	return unix.Getsid(pid)
}

// matchesProgram also recognizes launchers such as a Claude symlink to a versioned binary.
func matchesProgram(proc Proc, names map[string]bool) bool {
	if proc.invoked != "" || proc.exe != "" {
		return names[proc.invoked] || names[filepath.Base(proc.exe)]
	}
	first, _, _ := strings.Cut(proc.Cmd, " ")
	return names[filepath.Base(first)]
}

func executableOrCommand(exe, cmd string) string {
	if exe != "" {
		return exe
	}
	return cmd
}

// ServersOf is the servers the agent's processes listen on as of the last read of the sockets, lowest port first.
func (t *Tracker) ServersOf(agent string) []Server {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Server(nil), t.servers[agent]...)
}

// ErrNoServer is the error StopServer gives for a port the agent has no listed server on.
var ErrNoServer = errors.New("no server of the agent listens on that port")

// StopServer ends the processes of agent's listed servers on port with SIGTERM (the whole process group of one that leads its own, so its workers go with it), those the last read of the sockets and the process table
// still show as the very process that listened (same pid and start), and gives how many it ended. A process that ended since is
// none: ErrNoServer when no listed server is left to end. Kill is the signal sender (a negative pid is a group); nil is unix.Kill. It then reads the sockets again, so the
// list no longer holds what ended.
func (t *Tracker) StopServer(agent string, port int, wait time.Duration) (int, error) {
	t.mu.Lock()
	live := make(map[int]Proc, len(t.cur))
	for _, p := range t.cur {
		live[p.PID] = p
	}
	var pids []int
	for _, s := range t.servers[agent] {
		if p, ok := live[s.PID]; s.Port == port && ok && !p.Gone && p.Start == s.Since && p.Agent == agent && !slices.Contains(pids, s.PID) {
			pids = append(pids, s.PID)
		}
	}
	kill := t.Kill
	t.mu.Unlock()
	if len(pids) == 0 {
		return 0, ErrNoServer
	}
	if kill == nil {
		kill = func(pid int) error { return unix.Kill(pid, unix.SIGTERM) }
	}
	n := 0
	group := t.Group
	if group == nil {
		group = func(pid int) int {
			if g, err := unix.Getpgid(pid); err == nil && g == pid && pid > 1 && pid != unix.Getpgrp() {
				return g
			}
			return 0
		}
	}
	for _, pid := range pids {
		target := pid
		if group(pid) == pid {
			target = -pid
		}
		if err := kill(target); err == nil {
			n++
		} else if !errors.Is(err, unix.ESRCH) {
			return n, err
		}
	}
	t.Relisten(wait)
	return n, nil
}

// ServerOn is the server an agent's process listens on at port as of the last read of the sockets, and whose it is: of several, the
// one whose address a client opens first, then the lowest agent and pid, so one port gives one answer.
func (t *Tracker) ServerOn(port int) (agent string, s Server, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for a, ss := range t.servers {
		for _, c := range ss {
			if c.Port != port {
				continue
			}
			if !ok || cmp.Or(cmp.Compare(addrRank(c.Addr), addrRank(s.Addr)), cmp.Compare(a, agent), cmp.Compare(c.PID, s.PID)) < 0 {
				agent, s, ok = a, c, true
			}
		}
	}
	return agent, s, ok
}

// Others is the sockets listening on port as of the last read whose process is live and not agent's: a process that ended since the
// read listens no more.
func (t *Tracker) Others(agent string, port int) []Listener {
	t.mu.Lock()
	defer t.mu.Unlock()
	live := make(map[int]Proc, len(t.cur))
	for _, p := range t.cur {
		live[p.PID] = p
	}
	var out []Listener
	for _, l := range t.listeners {
		if p, ok := live[l.PID]; l.Port == port && ok && !p.Gone && p.Agent != agent {
			out = append(out, l)
		}
	}
	return out
}

// Relisten has the next sample read the sockets and waits for it, up to wait: a server started since the last read is then known. false
// when it did not come in time.
func (t *Tracker) Relisten(wait time.Duration) bool {
	t.mu.Lock()
	t.listenAt = 0
	if t.relisten == nil {
		t.relisten = make(chan struct{})
	}
	done := t.relisten
	t.mu.Unlock()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

// listenDue is whether ListenEvery has passed since the last read of the sockets, or a Relisten asks for one; when due, woken is what
// to close once this read is taken in.
func (t *Tracker) listenDue(now int64) (due bool, woken chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.listenAt != 0 && now-t.listenAt < ListenEvery {
		return false, nil
	}
	woken, t.relisten = t.relisten, nil
	return true, woken
}

// readListeners reads the sockets; nil when it failed, which keeps the last read.
func (t *Tracker) readListeners(ctx context.Context) ([]Listener, error) {
	read := t.Listen
	if read == nil {
		read = func() ([]Listener, error) { return lsofListeners(ctx) }
	}
	ls, err := read()
	if err != nil {
		return nil, err
	}
	if ls == nil {
		ls = []Listener{}
	}
	return ls, nil
}
