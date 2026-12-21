package term_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/term"
)

// fakeRemote is one runner, "box", whose calls are written down.
type fakeRemote struct {
	calls   []string
	screen  []string
	windows term.Windows
}

func (f *fakeRemote) log(s string) { f.calls = append(f.calls, s) }

func (f *fakeRemote) Nodes() []string { return []string{"box"} }
func (f *fakeRemote) Open(node, agent, cwd, command string) (string, error) {
	f.log("open " + node + " " + agent + " " + cwd + " " + command)
	return "%7", nil
}
func (f *fakeRemote) Keys(node, handle, keys string, enter bool) error {
	f.log("keys " + node + " " + handle + " " + keys)
	return nil
}
func (f *fakeRemote) Paste(node, handle, text string) error {
	f.log("paste " + node + " " + handle + " " + text)
	return nil
}
func (f *fakeRemote) Screen(node, handle string, rows int) ([]string, error) {
	f.log("screen " + node + " " + handle)
	return f.screen, nil
}
func (f *fakeRemote) Close(node, handle string) error {
	f.log("close " + node + " " + handle)
	return nil
}
func (f *fakeRemote) Respawn(node, handle string) error {
	f.log("respawn " + node + " " + handle)
	return nil
}
func (f *fakeRemote) Terminals(node string) ([]string, error) {
	return []string{"%7"}, nil
}
func (f *fakeRemote) ScreenANSI(node, handle string, rows int) ([]string, error) {
	f.log("styled " + node + " " + handle)
	return f.screen, nil
}
func (f *fakeRemote) SendBytes(node, handle string, data []byte) error {
	f.log("bytes " + node + " " + handle + " " + string(data))
	return nil
}
func (f *fakeRemote) Size(node, handle string) (int, int, error) { return 100, 30, nil }
func (f *fakeRemote) Resize(node, handle string, cols, rows int) error {
	f.log(fmt.Sprintf("resize %s %s %dx%d", node, handle, cols, rows))
	return nil
}

func (f *fakeRemote) Shell(node, agent, cwd, title string) (string, error) {
	f.log("shell " + node + " " + agent + " " + cwd)
	return "%8", nil
}
func (f *fakeRemote) Run(node, agent, cwd, title, tag, command string, keepDone bool) (string, error) {
	f.log("run " + node + " " + agent + " " + cwd + " " + command)
	return "%9", nil
}
func (f *fakeRemote) Windows(node string) (term.Windows, error) { return f.windows, nil }
func (f *fakeRemote) RunOutput(node, handle string, rows int) ([]string, error) {
	f.log("output " + node + " " + handle)
	return f.screen, nil
}

// localHost is this machine's host: it lists %1 and writes down what reaches it.
type localHost struct{ fakeHost }

func (h *localHost) ListTerminals() map[string]bool { return map[string]bool{"%1": true} }
func (h *localHost) CreateTerminal(command, cwd, title, agent string) (string, string) {
	h.sent = append(h.sent, "create "+agent)
	return "%1", ""
}
func (h *localHost) CloseTerminal(handle string, _ bool) (bool, string) {
	h.sent = append(h.sent, "close "+handle)
	return true, ""
}
func (h *localHost) RespawnTerminal(handle string) (bool, string) {
	h.sent = append(h.sent, "respawn "+handle)
	return true, ""
}
func (h *localHost) PanePid(string) int { return 99 }

// A runner's handle reaches that runner and never this machine's host; this machine's reaches its host and never a runner. A terminal
// opens where Where says, and the two hosts' terminals are listed together.
func TestMachinesRoutesEachCallByItsHandle(t *testing.T) {
	local := &localHost{fakeHost{screenAt: func(int) []string { return []string{"local"} }}}
	remote := &fakeRemote{screen: []string{"on box"}}
	m := &term.Machines{Local: local, Remote: remote, Where: func(agent string) (string, string) {
		if agent == "bob" {
			return "box", ""
		}
		return "", ""
	}}
	tm := term.New(m, claudecode.ScreenFor)

	if h, why := tm.CreateTerminal("claude", "/w", "bob", "bob"); h != "box:%7" || why != "" {
		t.Fatalf("bob opened %q %q", h, why)
	}
	if h, _ := tm.CreateTerminal("claude", "/w", "ann", "ann"); h != "%1" {
		t.Fatalf("ann opened %q", h)
	}
	if got := tm.LiveTerminals(); !reflect.DeepEqual(got, map[string]bool{"%1": true, "box:%7": true}) {
		t.Fatalf("listed %v", got)
	}
	if ok, _ := tm.Send("box:%7", "ls", true); !ok {
		t.Fatal("send to box")
	}
	if ok, why := tm.Paste("box:%7", "a message"); !ok {
		t.Fatal(why)
	}
	if s := tm.Backend.ReadScreen("box:%7", 40); s == nil || s.Tail[0] != "on box" {
		t.Fatalf("box's screen: %v", s)
	}
	if ok, _ := m.RespawnTerminal("box:%7"); !ok {
		t.Fatal("respawn on box")
	}
	if ok, _ := tm.CloseTerminal("box:%7"); !ok {
		t.Fatal("close on box")
	}
	if pid := tm.PanePid("box:%7"); pid != 0 {
		t.Fatalf("a runner's pane pid is not this machine's to say: %d", pid)
	}
	tm.Send("%1", "pwd", true)
	tm.CloseTerminal("%1")
	if s := tm.Backend.ReadScreen("%1", 40); s.Tail[0] != "local" || tm.PanePid("%1") != 99 {
		t.Fatal("a local handle did not reach the local host")
	}

	want := []string{"open box bob /w claude", "keys box %7 ls", "paste box %7 a message", "screen box %7", "respawn box %7", "close box %7"}
	if !reflect.DeepEqual(remote.calls, want) {
		t.Fatalf("box got %q, want %q", remote.calls, want)
	}
	if got := strings.Join(local.sent, ","); got != "create ann,pwd/true,close %1" {
		t.Fatalf("the local host got %q", got)
	}
}

// The vendor's readers run on the master over a runner's screen: claude's folder-trust screen on box is read as one.
func TestTheDriversReadARunnersScreen(t *testing.T) {
	trust := []string{"Quick safety check: Is this a project you created or one you trust?", "", " Accessing workspace:", " /w/bob", "",
		"❯ 1. Yes, I trust this folder", "  2. No, exit"}
	remote := &fakeRemote{screen: trust}
	tm := term.New(&term.Machines{Local: &localHost{}, Remote: remote}, claudecode.ScreenFor)
	if !tm.TrustPromptShowing("box:%7") || tm.TrustPromptFolder("box:%7") != "/w/bob" {
		t.Fatalf("the trust screen on box was not read: %q", remote.calls)
	}
	remote.screen = []string{"$ "}
	if !tm.WaitIdle("box:%7", 3000) {
		t.Fatal("a still shell on box is idle")
	}
}

// A runner that cannot be reached shows no screen and leaves the list of terminals unknown: "could not ask" is never "none there".
func TestARunnerNotReachedCannotSay(t *testing.T) {
	m := &term.Machines{Local: &localHost{}, Remote: downRemote{&fakeRemote{}}}
	if s := m.ReadScreen("box:%7", 40); s != nil {
		t.Fatalf("read %v", s)
	}
	if ok, why := m.Send("box:%7", "x", false); ok || !strings.Contains(why, "not linked") {
		t.Fatalf("send %v %q", ok, why)
	}
	if got := m.ListTerminals(); got != nil {
		t.Fatalf("listed %v: a runner that does not answer leaves the list unknown, not without its terminals", got)
	}
}

type downRemote struct{ *fakeRemote }

var errDown = errors.New("node box is not linked to this main computer")

func (downRemote) Screen(string, string, int) ([]string, error) { return nil, errDown }
func (downRemote) Keys(string, string, string, bool) error      { return errDown }
func (downRemote) Terminals(string) ([]string, error)           { return nil, errDown }
func (downRemote) Windows(string) (term.Windows, error)         { return term.Windows{}, errDown }

// What the terminal channel asks of a runner's terminal goes over its link: styled rows, raw bytes, the size and a resize. It has no
// scrollback or cursor the master reads, and this machine's host answers the rest as it did.
func TestMachinesServesTheChannelForARunnersTerminal(t *testing.T) {
	remote := &fakeRemote{screen: []string{"\x1b[1mbold\x1b[0m"}}
	m := &term.Machines{Local: &localHost{}, Remote: remote}
	if rows := m.ReadScreenANSI("box:%7", 40); len(rows) != 1 || rows[0] != remote.screen[0] {
		t.Fatalf("styled rows %q", rows)
	}
	if ok, why := m.SendBytes("box:%7", []byte("hi")); !ok {
		t.Fatal(why)
	}
	if c, r, ok := m.Size("box:%7"); !ok || c != 100 || r != 30 {
		t.Fatalf("size %d %d %v", c, r, ok)
	}
	if ok, why := m.Resize("box:%7", 120, 40); !ok {
		t.Fatal(why)
	}
	if m.Cursor("box:%7") != nil {
		t.Fatal("a runner's cursor is not read")
	}
	if _, _, ok := m.ReadHistory("box:%7", nil, 10, false); ok {
		t.Fatal("a runner's scrollback is not read")
	}
	want := []string{"styled box %7", "bytes box %7 hi", "resize box %7 120x40"}
	if !reflect.DeepEqual(remote.calls, want) {
		t.Fatalf("box got %q, want %q", remote.calls, want)
	}
	if m.ServesStyled() || m.ServesBytes() {
		t.Fatal("a local host that reads no styled rows and sends no bytes serves neither")
	}
	if ok, _ := m.SendBytes("%1", []byte("x")); ok {
		t.Fatal("this machine's host sends no bytes")
	}
}

// A terminal's own machine is the only one asked whether it lives: a runner that does not answer leaves this machine's terminals known.
func TestTerminalsOfAsksOnlyTheHandlesMachine(t *testing.T) {
	tm := term.New(&term.Machines{Local: &localHost{}, Remote: downRemote{&fakeRemote{}}}, claudecode.ScreenFor)
	if got := tm.LocalTerminals(); !reflect.DeepEqual(got, map[string]bool{"%1": true}) {
		t.Fatalf("this machine listed %v", got)
	}
	if !tm.Alive("%1") || tm.Alive("box:%7") {
		t.Fatal("%1 lives here; box cannot say")
	}
	up := term.New(&term.Machines{Local: &localHost{}, Remote: &fakeRemote{}}, claudecode.ScreenFor)
	if got := up.TerminalsOf("box:%7"); !reflect.DeepEqual(got, map[string]bool{"box:%7": true}) || !up.Alive("box:%7") {
		t.Fatalf("box listed %v", got)
	}
}

// shellHost is this machine's host with shells and runs: %2 is a shell beside ann, %3 her command window.
type shellHost struct{ localHost }

func (h *shellHost) ListTerminals() map[string]bool {
	return map[string]bool{"%1": true, "%2": true, "%3": true}
}
func (h *shellHost) CreateShell(cwd, title, agent string) (string, string) {
	h.sent = append(h.sent, "shell "+agent+" "+cwd)
	return "%2", ""
}
func (h *shellHost) PaneShell(handle string) (string, bool) {
	if handle == "%2" || handle == "%3" {
		return "ann", true
	}
	return "", false
}
func (h *shellHost) CreateRun(cwd, title, agent, tag, prelude, command string, keepDone bool) (string, string) {
	h.sent = append(h.sent, "run "+agent+" "+cwd)
	return "%3", ""
}
func (h *shellHost) PaneRuns() map[string]term.PaneRun {
	return map[string]term.PaneRun{"%3": {Tag: "t3"}}
}
func (h *shellHost) RunOutput(string, int) []string { return []string{"here"} }

// keepDone keeps a run's window once its command ends.
const keepDone = true

// folders: bob's worktree is on box, a folder on lid is on a runner that is offline, and any other folder is this machine's.
func folders(cwd string) (string, error) {
	switch {
	case strings.HasPrefix(cwd, "/box/"):
		return "box", nil
	case strings.HasPrefix(cwd, "/lid/"):
		return "", errors.New("MacBook is offline")
	}
	return "", nil
}

// A shell or a command beside an agent opens on the machine its folder is on: box's through its link, this machine's on its host, and
// one on an offline runner not at all, saying which machine is offline. What box says of its windows is read under box's handles.
func TestAShellOrARunOpensOnTheMachineOfItsFolder(t *testing.T) {
	local := &shellHost{}
	remote := &fakeRemote{screen: []string{"on box"}, windows: term.Windows{Shells: map[string]string{"%8": "bob", "%9": "bob"},
		Runs: map[string]term.PaneRun{"%9": {Tag: "t9", Dead: true}}}}
	m := &term.Machines{Local: local, Remote: remote, Machine: folders}
	if h, why := m.CreateShell("/box/bob", "bob-sh", "bob"); h != "box:%8" || why != "" {
		t.Fatalf("bob's shell opened %q %q", h, why)
	}
	if h, why := m.CreateRun("/box/bob", "bob-run", "bob", "t9", "", "make", keepDone); h != "box:%9" || why != "" {
		t.Fatalf("bob's run opened %q %q", h, why)
	}
	if h, _ := m.CreateShell("/here/ann", "ann-sh", "ann"); h != "%2" {
		t.Fatalf("ann's shell opened %q", h)
	}
	if h, _ := m.CreateRun("/here/ann", "ann-run", "ann", "t3", "", "make", keepDone); h != "%3" {
		t.Fatalf("ann's run opened %q", h)
	}
	for _, open := range []func() (string, string){
		func() (string, string) { return m.CreateShell("/lid/cy", "cy-sh", "cy") },
		func() (string, string) { return m.CreateRun("/lid/cy", "cy-run", "cy", "t", "", "make", keepDone) },
	} {
		if h, why := open(); h != "" || why != "MacBook is offline" {
			t.Fatalf("a window on an offline runner: %q %q", h, why)
		}
	}
	if a, ok := m.PaneShell("box:%8"); !ok || a != "bob" {
		t.Fatalf("box's shell is %q %v", a, ok)
	}
	if a, ok := m.PaneShell("%2"); !ok || a != "ann" {
		t.Fatalf("this machine's shell is %q %v", a, ok)
	}
	if rows := m.RunOutput("box:%9", 5); len(rows) != 1 || rows[0] != "on box" {
		t.Fatalf("box's run output %q", rows)
	}
	if rows := m.RunOutput("%3", 5); len(rows) != 1 || rows[0] != "here" {
		t.Fatalf("this machine's run output %q", rows)
	}
	w, err := m.WindowsAt("/box/bob")
	if err != nil || !reflect.DeepEqual(w.Shells, map[string]string{"box:%8": "bob", "box:%9": "bob"}) || !w.Runs["box:%9"].Dead {
		t.Fatalf("box's windows %v %v", w, err)
	}
	if w, err := m.WindowsAt("/here/ann"); err != nil || !reflect.DeepEqual(w.Shells, map[string]string{"%2": "ann", "%3": "ann"}) {
		t.Fatalf("this machine's windows %v %v", w, err)
	}
	if _, err := m.WindowsAt("/lid/cy"); err == nil || err.Error() != "MacBook is offline" {
		t.Fatalf("an offline runner's windows: %v", err)
	}
	want := []string{"shell box bob /box/bob", "run box bob /box/bob make", "output box %9"}
	if !reflect.DeepEqual(remote.calls, want) {
		t.Fatalf("box got %q, want %q", remote.calls, want)
	}
	if got := strings.Join(local.sent, ","); got != "shell ann /here/ann,run ann /here/ann" {
		t.Fatalf("the local host got %q", got)
	}
}

// The command windows are this machine's and each runner's that answered; a run on a runner that did not answer is not read as gone.
func TestARunOnARunnerThatDidNotAnswerIsNotGone(t *testing.T) {
	up := &fakeRemote{windows: term.Windows{Shells: map[string]string{}, Runs: map[string]term.PaneRun{"%9": {Tag: "t9"}}}}
	runs, answered := (&term.Machines{Local: &shellHost{}, Remote: up}).PaneRunsAnswered()
	if !reflect.DeepEqual(runs, map[string]term.PaneRun{"%3": {Tag: "t3"}, "box:%9": {Tag: "t9"}}) || !answered("box:%9") || !answered("%3") {
		t.Fatalf("runs %v", runs)
	}
	runs, answered = (&term.Machines{Local: &shellHost{}, Remote: downRemote{up}}).PaneRunsAnswered()
	if _, listed := runs["box:%9"]; listed || answered("box:%9") || !answered("%3") || answered("lid:%4") {
		t.Fatalf("with box down: runs %v", runs)
	}
}
