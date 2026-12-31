// Package cluster runs a master and runners on one machine: separate handlined processes with their own homes, sockets and loopback
// ports, each runner joined to the master as `hl device join` joins one, for the tests of the cluster slices
// (docs/several-machines.md) and `hl dev cluster`. Loopback, plain HTTP only.
package cluster

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
)

// JoinWait is how long a start waits for a daemon's socket, and for the master to list a joined runner: only a hang reaches it, so
// a start on a loaded machine still comes up.
const JoinWait = 2 * time.Minute

// StopWait is how long a stop waits for a signalled daemon to go before it kills it.
const StopWait = 10 * time.Second

// Opts are a cluster's choices.
type Opts struct {
	Bin       string   // the folder holding the handlined and hl to run
	RunnerBin string   // the folder of the runners' handlined and hl, "" for Bin (a lent machine on another build)
	Root      string   // the homes are Root/master, Root/runner1, ...
	Runners   int      // how many runners; 0 is 1
	BasePort  int      // the master listens on BasePort, runner i on BasePort+i; 0 takes free ports
	Flags     []string // more handlined flags for every node
	Env       []string // more environment (KEY=value) for every node's processes
	// Detach starts each daemon in a session of its own, so it outlives this process (hl dev cluster up). Without it each daemon
	// stops when this process ends, however it ends (-exit-with-stdin).
	Detach bool
}

// Cluster is a master and its runners.
type Cluster struct {
	Master  *Node
	Runners []*Node
}

// Nodes are the master and then the runners.
func (c *Cluster) Nodes() []*Node { return append([]*Node{c.Master}, c.Runners...) }

// Node is one daemon: its home, socket and listener address.
type Node struct {
	Name, Home, Socket, Addr string
	o                        Opts
	cmd                      *exec.Cmd
	exited                   chan struct{} // closed once the daemon this process started has been waited on
	lifeline                 io.Closer     // the write end of a daemon's stdin under -exit-with-stdin
}

// Start starts the master and the runners and joins each runner. On an error everything it started is stopped.
func Start(o Opts) (c *Cluster, err error) {
	if o.Runners == 0 {
		o.Runners = 1
	}
	c = &Cluster{}
	defer func() {
		if err != nil {
			c.Stop() // its own error is not the one that broke the start
			c = nil
		}
	}()
	for i := 0; i <= o.Runners; i++ {
		name := "master"
		if i > 0 {
			name = "runner" + strconv.Itoa(i)
		}
		no := o
		if i > 0 && o.RunnerBin != "" {
			no.Bin = o.RunnerBin
		}
		n, err := newNode(no, name, i)
		if err != nil {
			return c, err
		}
		if i == 0 {
			c.Master = n
		} else {
			c.Runners = append(c.Runners, n)
		}
		if err := n.start(); err != nil {
			return c, err
		}
	}
	for _, r := range c.Runners {
		if err := c.join(r); err != nil {
			return c, fmt.Errorf("%s: %w", r.Name, err)
		}
	}
	return c, nil
}

func newNode(o Opts, name string, i int) (*Node, error) {
	home := filepath.Join(o.Root, name)
	if err := os.MkdirAll(home, 0o755); err != nil {
		return nil, err
	}
	sock := paths.SocketFile(home) // where hl with HANDLINE_HOME set looks
	if len(sock) > 100 {           // a unix socket path holds 104 bytes
		return nil, fmt.Errorf("%s is too long for a socket: give a shorter root", sock)
	}
	port := 0
	if o.BasePort != 0 {
		port = o.BasePort + i
	} else {
		var err error
		if port, err = FreePort(); err != nil {
			return nil, err
		}
	}
	return &Node{Name: name, Home: home, Socket: sock, Addr: "127.0.0.1:" + strconv.Itoa(port), o: o}, nil
}

// The ports FreePort picks from: below the range the system hands out for outgoing connections and port 0 (32768 up on Linux, 49152
// up on macOS), so a port a stopped node leaves free is not taken by another cluster's connection or listener before it starts again.
const (
	portLow  = 20000
	portHigh = 32000
)

var (
	portMu    sync.Mutex
	portsUsed = map[int]bool{} // every port this process gave a node: never given twice, so clusters side by side never share one
)

// FreePort is a free port no other node of this process has had.
func FreePort() (int, error) {
	portMu.Lock()
	defer portMu.Unlock()
	for range 1000 {
		p := portLow + rand.IntN(portHigh-portLow)
		if portsUsed[p] || !PortFree("127.0.0.1:"+strconv.Itoa(p)) {
			continue
		}
		portsUsed[p] = true
		return p, nil
	}
	return 0, errors.New("no free port between " + strconv.Itoa(portLow) + " and " + strconv.Itoa(portHigh))
}

// PortWait is how long a start waits for its port. A bind is refused while any process holds a copy of a socket on the port, and a
// child another test forks holds a copy of each of this process's sockets until it runs its program: a probe's socket, closed at once
// here, can keep the port a moment.
const PortWait = 5 * time.Second

// portFreeWithin is whether addr can be listened on within wait.
func portFreeWithin(addr string, wait time.Duration) bool {
	for end := time.Now().Add(wait); !PortFree(addr); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

// PortFree is whether addr can be listened on now.
func PortFree(addr string) bool {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

// env is the environment of a process of this node: none of the caller's HANDLINE_ variables (its agent, home, tmux server and
// hl), but this node's home, its own tmux server, the hl beside it, the protected stores this process reads, and Opts.Env.
func (n *Node) env() []string {
	var out []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "HANDLINE_") && !strings.HasPrefix(kv, "HOME=") {
			out = append(out, kv)
		}
	}
	// HOME is the node's own user home too: what a tool or a stand-in CLI keeps under it (its config, its conversations) is not found by
	// another node, as it is not on two machines.
	out = append(out, "HOME="+n.UserHome(), "HANDLINE_HOME="+n.Home, "HANDLINE_TMUX_SOCKET="+n.tmux(), "HANDLINE_BIN="+filepath.Join(n.o.Bin, "hl"),
		"HANDLINE_TEST_ROOT="+n.UserHome(), "HANDLINE_MACHINE_ID="+n.tmux()) // sysres.MachineIDEnv: each node a machine of its own
	return append(out, n.o.Env...)
}

// UserHome is the user home of the node's processes, one for each node under the cluster's root as each machine has its own disk: their
// protected stores stay there, never in the real ~/.config/handline/protected another run's check compares.
func (n *Node) UserHome() string { return filepath.Join(n.o.Root, "user", n.Name) }

// store is the node's protected store.
func (n *Node) store() *protected.Store {
	return &protected.Store{Root: protected.RootUnder(n.UserHome(), n.Home)}
}

// Joined is the master this node joined, as its protected store keeps it; false when it is a master.
func (n *Node) Joined() (joined.Master, bool) { return joined.OfStore(n.store()) }

// Tmux is the name of the tmux server (tmux -L) of the node's terminals.
func (n *Node) Tmux() string { return n.tmux() }

// tmux is the tmux server (tmux -L) of the node's terminals.
func (n *Node) tmux() string {
	sum := sha256.Sum256([]byte(paths.Resolved(n.Home)))
	return fmt.Sprintf("handline-cluster-%x", sum[:4])
}

func (n *Node) pidFile() string { return filepath.Join(n.Home, "handlined.pid") }

// Log is the file the daemon writes its output to.
func (n *Node) Log() string { return filepath.Join(n.Home, "handlined.log") }

func (n *Node) start() error {
	if !portFreeWithin(n.Addr, PortWait) {
		return fmt.Errorf("%s is in use", n.Addr)
	}
	log, err := os.OpenFile(n.Log(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	args := append([]string{"-home", n.Home, "-socket", n.Socket, "-listen", n.Addr, "-advertise", n.Addr}, n.o.Flags...)
	cmd := exec.Command(filepath.Join(n.o.Bin, "handlined"), args...)
	cmd.Env, cmd.Stdout, cmd.Stderr = n.env(), log, log
	var lifeline io.Closer
	if n.o.Detach {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // a group of its own, which end signals
		cmd.Args = append(cmd.Args, "-exit-with-stdin")
		w, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		lifeline = w
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	n.cmd, n.lifeline, n.exited = cmd, lifeline, make(chan struct{})
	go func(done chan struct{}) { cmd.Wait(); close(done) }(n.exited) // reaped at once: a zombie still answers kill -0
	if err := os.WriteFile(n.pidFile(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644); err != nil {
		return err
	}
	return n.waitUp()
}

// waitUp waits for the daemon to answer on its socket.
func (n *Node) waitUp() error {
	end := time.Now().Add(JoinWait)
	for {
		if _, err := n.Call("hello", nil); err == nil {
			return nil
		} else if n.ended() || time.Now().After(end) {
			return fmt.Errorf("%s did not come up: %v (log %s)", n.Name, err, n.Log())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ended is whether the daemon this process started has exited.
func (n *Node) ended() bool {
	select {
	case <-n.exited:
		return true
	default:
		return false
	}
}

// Client is a client of this node's daemon as its founder.
func (n *Node) Client() *hlclient.Client {
	key, _ := n.store().Get("founder-keys", "key")
	sock := n.Socket
	return &hlclient.Client{Home: n.Home, Key: strings.TrimSpace(key),
		Dial: func() (net.Conn, error) { return net.DialTimeout("unix", sock, 5*time.Second) }}
}

// Call calls method on this node's daemon as its founder.
func (n *Node) Call(method string, params map[string]any) (map[string]any, error) {
	return n.Client().Call(method, params)
}

// Hl runs the hl beside handlined on this node's home, as its founder at a terminal, and returns what it printed.
func (n *Node) Hl(args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(n.o.Bin, "hl"), args...)
	cmd.Env = n.env()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// pid is the daemon's process id, 0 when none runs. One from the pid file counts only while that process is this node's daemon (its
// command line names the home), not another that took the pid since.
func (n *Node) pid() int {
	if n.cmd != nil {
		select {
		case <-n.exited:
			return 0
		default:
			return n.cmd.Process.Pid
		}
	}
	b, err := os.ReadFile(n.pidFile())
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if pid <= 0 || !n.isOurs(pid) {
		return 0
	}
	return pid
}

func (n *Node) isOurs(pid int) bool {
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	return err == nil && strings.Contains(string(out), "handlined -home "+n.Home+" ")
}

// Running is whether the daemon is up.
func (n *Node) Running() bool { return n.pid() != 0 }

// Kill ends the daemon at once (SIGKILL), as a machine that goes away does.
func (n *Node) Kill() error { return n.end(syscall.SIGKILL) }

// Pause stops the daemon where it is (SIGSTOP), as a laptop asleep does: its connections stay open and nothing answers on them.
func (n *Node) Pause() error { return n.signal(syscall.SIGSTOP) }

// Resume lets a paused daemon run on (SIGCONT).
func (n *Node) Resume() error { return n.signal(syscall.SIGCONT) }

func (n *Node) signal(sig syscall.Signal) error {
	pid := n.pid()
	if pid == 0 {
		return fmt.Errorf("%s is not running", n.Name)
	}
	return syscall.Kill(-pid, sig)
}

// Stop ends the daemon as a quit does (SIGTERM) and waits for it.
func (n *Node) Stop() error { return n.end(syscall.SIGTERM) }

// end signals the daemon's process group (its own, so what it started goes too) and waits for it to go, killing it past StopWait.
func (n *Node) end(sig syscall.Signal) error {
	pid := n.pid()
	if pid != 0 {
		if err := syscall.Kill(-pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
			return err
		}
		if !n.gone(pid) {
			syscall.Kill(-pid, syscall.SIGKILL)
			if !n.gone(pid) {
				return fmt.Errorf("%s (pid %d) did not stop", n.Name, pid)
			}
		}
	}
	if n.lifeline != nil {
		n.lifeline.Close()
	}
	n.cmd, n.lifeline = nil, nil
	os.Remove(n.pidFile())
	exec.Command("tmux", "-L", n.tmux(), "kill-server").Run() // none runs unless a terminal was opened
	return nil
}

// gone is whether pid ended within StopWait.
func (n *Node) gone(pid int) bool {
	if n.cmd != nil {
		select {
		case <-n.exited:
			return true
		case <-time.After(StopWait):
			return false
		}
	}
	for end := time.Now().Add(StopWait); n.isOurs(pid); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

// RunOn has the node's next start run the handlined and hl in bin.
func (n *Node) RunOn(bin string) { n.o.Bin = bin }

// Exe is the executable its daemon runs now, "" when none runs.
func (n *Node) Exe() string {
	pid := n.pid()
	if pid == 0 {
		return ""
	}
	if exe, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe"); err == nil { // Linux: ps's comm is the name alone there
		return exe
	}
	out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Restart starts the daemon again on the same home, socket and port.
func (n *Node) Restart() error {
	if err := n.Stop(); err != nil {
		return err
	}
	return n.start()
}

// Stop stops every node it started; the homes stay.
func (c *Cluster) Stop() error {
	var errs []error
	for _, n := range c.Nodes() {
		if n != nil {
			errs = append(errs, n.Stop())
		}
	}
	return errors.Join(errs...)
}

// join joins r to the master: a pairing link from the master, `hl device join` on r, and r restarted, which sets its own board aside. It waits for the master to list r.
func (c *Cluster) join(r *Node) error {
	got, err := c.Master.Call("device.pair", map[string]any{"name": r.Name, "request_id": "cluster-pair-" + r.Name})
	if err != nil {
		return fmt.Errorf("device.pair: %w", err)
	}
	link, _ := got["web_link"].(string)
	if out, err := r.Hl("device", "join", link); err != nil {
		return fmt.Errorf("hl device join: %v: %s", err, out)
	}
	if _, ok := joined.OfStore(r.store()); !ok {
		return errors.New("hl device join kept no credential")
	}
	if err := r.Restart(); err != nil {
		return err
	}
	node := joined.NodeIDOf(r.Home)
	for end := time.Now().Add(JoinWait); ; time.Sleep(100 * time.Millisecond) {
		if c.Master.Lists(node) {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("the main computer does not list node %s", node)
		}
	}
}

// Lists is whether node.status on this node lists the node id.
func (n *Node) Lists(node string) bool {
	got, err := n.Call("node.status", nil)
	if err != nil {
		return false
	}
	list, _ := got["nodes"].([]any)
	for _, v := range list {
		if row, _ := v.(map[string]any); row["id"] == node {
			return true
		}
	}
	return false
}

// Open is the cluster whose homes are under root, as Start left them: the nodes found there, running or not.
func Open(o Opts) *Cluster {
	c := &Cluster{}
	for i := 0; ; i++ {
		name := "master"
		if i > 0 {
			name = "runner" + strconv.Itoa(i)
		}
		home := filepath.Join(o.Root, name)
		if _, err := os.Stat(home); err != nil {
			break
		}
		n := &Node{Name: name, Home: home, Socket: paths.SocketFile(home), o: o}
		if o.BasePort != 0 {
			n.Addr = "127.0.0.1:" + strconv.Itoa(o.BasePort+i)
		}
		if i == 0 {
			c.Master = n
		} else {
			c.Runners = append(c.Runners, n)
		}
	}
	return c
}
