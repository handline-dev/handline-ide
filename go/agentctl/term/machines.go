package term

import (
	"errors"
	"maps"
	"strings"
)

// Remote is the master's hand on its runners' terminals (go/internal/nodes, over each runner's link). node is a linked runner's id
// and handle that runner's own handle for the terminal.
type Remote interface {
	// Nodes is the runners whose terminals ListTerminals asks for.
	Nodes() []string
	Open(node, agent, cwd, command string) (handle string, err error)
	Keys(node, handle, keys string, enter bool) error
	Paste(node, handle, text string) error
	Screen(node, handle string, rows int) ([]string, error)
	Close(node, handle string) error
	Respawn(node, handle string) error
	Terminals(node string) ([]string, error)
	// ScreenANSI is Screen's rows with their SGR codes kept.
	ScreenANSI(node, handle string, rows int) ([]string, error)
	SendBytes(node, handle string, data []byte) error
	Size(node, handle string) (cols, rows int, err error)
	Resize(node, handle string, cols, rows int) error
	// Shell and Run open a shell or a command's window beside agent in cwd, with the runner's own host (Shells, Runs).
	Shell(node, agent, cwd, title string) (handle string, err error)
	Run(node, agent, cwd, title, tag, command string, keepDone bool) (handle string, err error)
	// Windows is node's shell and command windows; an error when node did not answer.
	Windows(node string) (Windows, error)
	RunOutput(node, handle string, rows int) ([]string, error)
}

// Windows is one machine's shell and command windows by handle: the agent each was opened beside (Shells.PaneShell), and what its host
// says of the ones that run a command (Runs.PaneRuns).
type Windows struct {
	Shells map[string]string
	Runs   map[string]PaneRun
}

// RunsAnswerer is a host of several machines that says which of them answered for their command windows: a run on a machine that did
// not answer is neither ended nor gone.
type RunsAnswerer interface {
	PaneRunsAnswered() (runs map[string]PaneRun, answered func(handle string) bool)
}

// WindowsReader is a host of several machines that reads the windows of the one machine a folder is on.
type WindowsReader interface {
	WindowsAt(cwd string) (Windows, error)
}

// Machines is the one way to the terminals agents run in, on this machine or on a runner: each call goes by its handle. This machine's
// handles are its host's own (tmux's %14); a runner's is "<node>:<its handle>" (RunnerHandle), and a tmux handle starts with %, so the
// two never meet. A terminal opens where Where says the agent runs (placement sets it; until then every agent runs here).
//
// A shell or a command's window opens on the machine its folder is on (Machine). A runner's pane pid and stamped agent answer "cannot say".
type Machines struct {
	Local  Backend
	Remote Remote // nil: no runners
	// Where is the runner agent's terminal opens on, "" (or a nil Where) for this machine, or held: why it opens on none.
	Where func(agent string) (node, held string)
	// Placed, when set, is told whether the terminal Where placed opened.
	Placed func(agent string, ok bool)
	// Machine is the runner the folder cwd is on, "" for this machine, or why that runner cannot be reached; nil: every folder is here.
	Machine func(cwd string) (node string, err error)
}

// RunnerHandle is node's handle for its terminal h, as Machines takes it.
func RunnerHandle(node, h string) string { return node + ":" + h }

// OnRunner is the runner and its own handle when handle is a runner's.
func OnRunner(handle string) (node, h string, ok bool) {
	node, h, ok = strings.Cut(handle, ":")
	if !ok || node == "" || h == "" || strings.HasPrefix(node, "%") {
		return "", "", false
	}
	return node, h, true
}

func (m *Machines) remote(handle string) (node, h string, ok bool) {
	if m.Remote == nil {
		return "", "", false
	}
	return OnRunner(handle)
}

func (m *Machines) Name() string    { return m.Local.Name() }
func (m *Machines) Available() bool { return m.Local.Available() }

// ListTerminals is this machine's terminals and each linked runner's; nil when one of them could not say.
func (m *Machines) ListTerminals() map[string]bool {
	local := m.Local.ListTerminals()
	if local == nil || m.Remote == nil {
		return local
	}
	set := make(map[string]bool, len(local))
	for h, v := range local {
		set[h] = v
	}
	for _, node := range m.Remote.Nodes() {
		hs, err := m.Remote.Terminals(node)
		if err != nil {
			return nil
		}
		for _, h := range hs {
			set[RunnerHandle(node, h)] = true
		}
	}
	return set
}

var _ interface{ TerminalsOf(string) map[string]bool } = (*Machines)(nil) // Term.TerminalsOf finds it by this shape

// TerminalsOf is the terminals of the one machine handle is on, a runner's prefixed with its node; nil when it could not say. No other
// machine is asked: a runner's answer travels over its link, which a check of this machine's terminal must not wait on.
func (m *Machines) TerminalsOf(handle string) map[string]bool {
	node, _, ok := m.remote(handle)
	if !ok {
		return m.Local.ListTerminals()
	}
	hs, err := m.Remote.Terminals(node)
	if err != nil {
		return nil
	}
	set := make(map[string]bool, len(hs))
	for _, h := range hs {
		set[RunnerHandle(node, h)] = true
	}
	return set
}

func (m *Machines) ReadScreen(handle string, limit int) *Screen {
	node, h, ok := m.remote(handle)
	if !ok {
		return m.Local.ReadScreen(handle, limit)
	}
	rows, err := m.Remote.Screen(node, h, limit)
	if err != nil {
		return nil
	}
	return &Screen{Tail: rows, Source: "screen"}
}

func (m *Machines) Send(handle, text string, enter bool) (bool, string) {
	node, h, ok := m.remote(handle)
	if !ok {
		return m.Local.Send(handle, text, enter)
	}
	if err := m.Remote.Keys(node, h, text, enter); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (m *Machines) Paste(handle, text string) (bool, string) {
	node, pane, remote := m.remote(handle)
	if !remote {
		return Paste(m.Local, handle, text)
	}
	if err := m.Remote.Paste(node, pane, text); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// WaitIdle on a runner's terminal reads its screen from here: turn, the vendor's reading, does not cross the link.
func (m *Machines) WaitIdle(handle string, timeoutMs int, turn func([]string) bool) bool {
	if _, _, ok := m.remote(handle); !ok {
		return m.Local.WaitIdle(handle, timeoutMs, turn)
	}
	return ScreenIdle(func() *Screen { return m.ReadScreen(handle, 40) }, timeoutMs, turn)
}

func (m *Machines) CreateTerminal(command, cwd, title, agent string) (handle, why string) {
	node, held := "", ""
	if m.Where != nil && m.Remote != nil {
		node, held = m.Where(agent)
		if held != "" {
			return "", held
		}
		if m.Placed != nil {
			defer func() { m.Placed(agent, handle != "") }()
		}
	}
	if node == "" {
		if h, ok := m.Local.(Host); ok {
			return h.CreateTerminal(command, cwd, title, agent)
		}
		return "", "the " + m.Name() + " terminal host cannot start terminals"
	}
	h, err := m.Remote.Open(node, agent, cwd, command)
	if err != nil {
		return "", "could not open a terminal on " + node + ": " + err.Error()
	}
	return RunnerHandle(node, h), ""
}

func (m *Machines) CloseTerminal(handle string, tab bool) (bool, string) {
	node, h, ok := m.remote(handle)
	if !ok {
		if l, ok := m.Local.(Host); ok {
			return l.CloseTerminal(handle, tab)
		}
		return false, "the " + m.Name() + " terminal host cannot close terminals"
	}
	if err := m.Remote.Close(node, h); err != nil { // a runner closes the terminal's window whatever tab says
		return false, err.Error()
	}
	return true, ""
}

func (m *Machines) RespawnTerminal(handle string) (bool, string) {
	node, h, ok := m.remote(handle)
	if !ok {
		if l, ok := m.Local.(Host); ok {
			return l.RespawnTerminal(handle)
		}
		return false, "the " + m.Name() + " terminal host cannot restart a terminal's shell"
	}
	if err := m.Remote.Respawn(node, h); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// PaneAgent and PanePid are only this machine's host's: a runner's handle is never passed to it.

func (m *Machines) PaneAgent(handle string) (string, bool) {
	if l, ok := m.Local.(PaneAgenter); ok && !m.isRemote(handle) {
		return l.PaneAgent(handle)
	}
	return "", false
}

func (m *Machines) PanePid(handle string) int {
	if l, ok := m.Local.(panePidder); ok && !m.isRemote(handle) {
		return l.PanePid(handle)
	}
	return 0
}

func (m *Machines) PaneShell(handle string) (string, bool) {
	if node, h, ok := m.remote(handle); ok {
		w, err := m.Remote.Windows(node)
		agent, known := w.Shells[h]
		return agent, err == nil && known
	}
	if l, ok := m.Local.(Shells); ok {
		return l.PaneShell(handle)
	}
	return "", false
}

func (m *Machines) RunOutput(handle string, rows int) []string {
	if node, h, ok := m.remote(handle); ok {
		out, _ := m.Remote.RunOutput(node, h, rows)
		return out
	}
	if l, ok := m.Local.(Runs); ok {
		return l.RunOutput(handle, rows)
	}
	return nil
}

// machineOf is the runner cwd is on, "" for this machine, or why it cannot be reached.
func (m *Machines) machineOf(cwd string) (node, why string) {
	if m.Machine == nil || m.Remote == nil {
		return "", ""
	}
	node, err := m.Machine(cwd)
	if err != nil {
		return "", err.Error()
	}
	return node, ""
}

// RunnerOf is the runner a command run for cwd opens on, "" for this machine, or why that runner cannot be reached.
func (m *Machines) RunnerOf(cwd string) (string, error) {
	node, why := m.machineOf(cwd)
	if why != "" {
		return "", errors.New(why)
	}
	return node, nil
}

func (m *Machines) CreateShell(cwd, title, agent string) (string, string) {
	node, why := m.machineOf(cwd)
	if why != "" {
		return "", why
	}
	if node != "" {
		h, err := m.Remote.Shell(node, agent, cwd, title)
		if err != nil {
			return "", err.Error()
		}
		return RunnerHandle(node, h), ""
	}
	if l, ok := m.Local.(Shells); ok {
		return l.CreateShell(cwd, title, agent)
	}
	return "", "the terminal host (" + m.Name() + ") cannot open a shell"
}

// CreateRun on a runner sends prelude ahead of command, in its login shell.
func (m *Machines) CreateRun(cwd, title, agent, tag, prelude, command string, keepDone bool) (string, string) {
	node, why := m.machineOf(cwd)
	if why != "" {
		return "", why
	}
	if node != "" {
		h, err := m.Remote.Run(node, agent, cwd, title, tag, prelude+command, keepDone)
		if err != nil {
			return "", err.Error()
		}
		return RunnerHandle(node, h), ""
	}
	if l, ok := m.Local.(Runs); ok {
		return l.CreateRun(cwd, title, agent, tag, prelude, command, keepDone)
	}
	return "", "the terminal host (" + m.Name() + ") cannot run a command"
}

func (m *Machines) PaneRuns() map[string]PaneRun {
	runs, _ := m.PaneRunsAnswered()
	return runs
}

// PaneRunsAnswered is the command windows of this machine and of each runner that answered, a runner's by its RunnerHandle; nil when
// this machine's host cannot say.
func (m *Machines) PaneRunsAnswered() (map[string]PaneRun, func(handle string) bool) {
	l, ok := m.Local.(Runs)
	if !ok {
		return nil, nil
	}
	local := l.PaneRuns()
	if local == nil || m.Remote == nil {
		return local, nil
	}
	all := maps.Clone(local)
	answered := map[string]bool{}
	for _, node := range m.Remote.Nodes() {
		w, err := m.Remote.Windows(node)
		if err != nil {
			continue
		}
		answered[node] = true
		for h, r := range w.Runs {
			all[RunnerHandle(node, h)] = r
		}
	}
	return all, func(handle string) bool {
		node, _, remote := OnRunner(handle)
		return !remote || answered[node]
	}
}

// WindowsAt is the shell and command windows of the machine cwd is on, a runner's by their RunnerHandle.
func (m *Machines) WindowsAt(cwd string) (Windows, error) {
	node, why := m.machineOf(cwd)
	if why != "" {
		return Windows{}, errors.New(why)
	}
	if node == "" {
		w := Windows{Shells: map[string]string{}}
		if l, ok := m.Local.(Shells); ok {
			for h := range m.Local.ListTerminals() {
				if a, known := l.PaneShell(h); known {
					w.Shells[h] = a
				}
			}
		}
		if l, ok := m.Local.(Runs); ok {
			w.Runs = l.PaneRuns()
		}
		return w, nil
	}
	got, err := m.Remote.Windows(node)
	if err != nil {
		return Windows{}, err
	}
	w := Windows{Shells: make(map[string]string, len(got.Shells)), Runs: make(map[string]PaneRun, len(got.Runs))}
	for h, a := range got.Shells {
		w.Shells[RunnerHandle(node, h)] = a
	}
	for h, r := range got.Runs {
		w.Runs[RunnerHandle(node, h)] = r
	}
	return w, nil
}

// ListPanes is this machine's panes: a runner does not list its own yet.
func (m *Machines) ListPanes() ([]Pane, bool) {
	if l, ok := m.Local.(PaneLister); ok {
		return l.ListPanes()
	}
	return nil, false
}

// ReadScreenANSI and the rest below are what the terminal channel asks: a runner's terminal over its link, this machine's from its host
// when the host does it. A runner keeps no scrollback or cursor the master reads.
func (m *Machines) ReadScreenANSI(handle string, limit int) []string {
	node, h, ok := m.remote(handle)
	if !ok {
		if l, ok := m.Local.(StyledReader); ok {
			return l.ReadScreenANSI(handle, limit)
		}
		return nil
	}
	rows, err := m.Remote.ScreenANSI(node, h, limit)
	if err != nil {
		return nil
	}
	return rows
}

// ServesStyled, ServesBytes and ControlCommand are this machine's host's; termchan asks them only for this machine's terminals.
func (m *Machines) ServesStyled() bool { _, ok := m.Local.(StyledReader); return ok }

func (m *Machines) SendBytes(handle string, data []byte) (bool, string) {
	node, h, ok := m.remote(handle)
	if !ok {
		if l, ok := m.Local.(BytesSender); ok {
			return l.SendBytes(handle, data)
		}
		return false, "the " + m.Name() + " terminal host cannot send raw bytes"
	}
	if err := m.Remote.SendBytes(node, h, data); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (m *Machines) Size(handle string) (int, int, bool) {
	node, h, ok := m.remote(handle)
	if !ok {
		if l, ok := m.Local.(Sizer); ok {
			return l.Size(handle)
		}
		return 0, 0, false
	}
	cols, rows, err := m.Remote.Size(node, h)
	return cols, rows, err == nil
}

func (m *Machines) Resize(handle string, cols, rows int) (bool, string) {
	node, h, ok := m.remote(handle)
	if !ok {
		if l, ok := m.Local.(Sizer); ok {
			return l.Resize(handle, cols, rows)
		}
		return false, "the host has no resize"
	}
	if err := m.Remote.Resize(node, h, cols, rows); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (m *Machines) Cursor(handle string) *Cursor {
	if l, ok := m.Local.(CursorReader); ok && !m.isRemote(handle) {
		return l.Cursor(handle)
	}
	return nil
}

func (m *Machines) ReadHistory(handle string, before *int, limit int, styled bool) (int, []string, bool) {
	if l, ok := m.Local.(HistoryReader); ok && !m.isRemote(handle) {
		return l.ReadHistory(handle, before, limit, styled)
	}
	return 0, nil, false
}

func (m *Machines) ServesBytes() bool {
	s, ok := m.Local.(ControlSpawner)
	_, sends := m.Local.(BytesSender)
	return ok && sends && s.ServesBytes()
}

func (m *Machines) ControlCommand() []string {
	if s, ok := m.Local.(ControlSpawner); ok {
		return s.ControlCommand()
	}
	return nil
}

func (m *Machines) AttachCommand() []string {
	if a, ok := m.Local.(Attacher); ok {
		return a.AttachCommand()
	}
	return nil
}

func (m *Machines) Focus(handle string) bool {
	if f, ok := m.Local.(Focuser); ok && !m.isRemote(handle) {
		return f.Focus(handle)
	}
	return false
}

func (m *Machines) isRemote(handle string) bool { _, _, ok := m.remote(handle); return ok }

var (
	_ Backend        = (*Machines)(nil)
	_ Host           = (*Machines)(nil)
	_ Shells         = (*Machines)(nil)
	_ Runs           = (*Machines)(nil)
	_ PaneAgenter    = (*Machines)(nil)
	_ panePidder     = (*Machines)(nil)
	_ PaneLister     = (*Machines)(nil)
	_ StyledReader   = (*Machines)(nil)
	_ BytesSender    = (*Machines)(nil)
	_ Sizer          = (*Machines)(nil)
	_ CursorReader   = (*Machines)(nil)
	_ HistoryReader  = (*Machines)(nil)
	_ ControlSpawner = (*Machines)(nil)
	_ StyledServer   = (*Machines)(nil)
	_ RunsAnswerer   = (*Machines)(nil)
	_ WindowsReader  = (*Machines)(nil)
)
