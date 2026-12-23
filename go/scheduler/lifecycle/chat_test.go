package lifecycle

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// chatDriver is the fake vendor with Claude's Chat mode.
type chatDriver struct{ fakeDriver }

var cc = claudecode.Driver{}

func (chatDriver) ChatArgv(argv []string) []string              { return cc.ChatArgv(argv) }
func (chatDriver) Init() ([]byte, string)                       { return cc.Init() }
func (chatDriver) UserLine(uuid, text string) []byte            { return cc.UserLine(uuid, text) }
func (chatDriver) InterruptLine(id string) []byte               { return cc.InterruptLine(id) }
func (chatDriver) StopTaskLine(id, task string) []byte          { return cc.StopTaskLine(id, task) }
func (chatDriver) Env() []string                                { return cc.Env() }
func (chatDriver) Read(line []byte) cli.Event                   { return cc.Read(line) }
func (chatDriver) Answer(ask cli.Event, a cli.AskAnswer) []byte { return cc.Answer(ask, a) }
func (chatDriver) Unserved(req cli.Event) []byte                { return cc.Unserved(req) }

type chatVendors struct{ fakeVendors }

func (chatVendors) ForAgent(string) (cli.Agent, error) {
	return chatDriver{fakeDriver{vendor: "claude"}}, nil
}

type chatOnlyDriver struct{ chatDriver }

func (chatOnlyDriver) ChatOnly() bool { return true }

type chatOnlyVendors struct{ fakeVendors }

func (chatOnlyVendors) ForAgent(string) (cli.Agent, error) {
	return chatOnlyDriver{chatDriver{fakeDriver{vendor: "claude"}}}, nil
}

func TestChatOnlyRuntimeIgnoresTerminalModeAndHold(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.Vendors = chatOnlyVendors{fakeVendors{"claude"}}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "session_mode", Val: "terminal"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTerminalHold(r.l.Q, "ann", db.TerminalHoldAsked); err != nil {
		t.Fatal(err)
	}
	wants, err := r.l.WantsChat("ann")
	if err != nil || !wants || !r.l.ChatMode("ann") {
		t.Fatalf("wants %v, chat mode %v, error %v", wants, r.l.ChatMode("ann"), err)
	}
}

func TestAChatAgentsLaunchRunsUnderTheHolderWithItsPromptAsTheFirstMessage(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.Vendors = chatVendors{fakeVendors{"claude"}}
	prompt := func() string {
		f := filepath.Join(t.TempDir(), "p")
		os.WriteFile(f, []byte("-take the task"), 0o600)
		return f
	}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "session_mode", Val: "terminal"}}); err != nil {
		t.Fatal(err)
	}
	got, err := r.l.Prepare(r.site(), "ann", nil, false, prompt(), "main", "", "")
	if err != nil || got.Hold != nil {
		t.Fatalf("an agent set to Terminal: %+v %v", got, err)
	}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "session_mode", Val: "chat"}}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := r.l.Roster.Read("ann"); team.SessionMode(cfg) != "chat" {
		t.Fatal("the setting did not take")
	}
	got, err = r.l.Prepare(r.site(), "ann", nil, false, prompt(), "main", "", "")
	if err != nil || got.Hold == nil {
		t.Fatalf("%+v %v", got, err)
	}
	if slices.Contains(got.Argv, "-take the task") || !slices.Contains(got.Argv, "--print") || !slices.Contains(got.Argv, "--effort") {
		t.Fatalf("the terminal line headless, without the prompt: %v", got.Argv)
	}
	if !slices.Contains(got.Env, cc.Env()[0]) {
		t.Fatalf("the CLI's Chat env: %v", got.Env)
	}
	h := got.Hold
	if len(h.Init) != 2 || !strings.Contains(h.Init[0], h.Secret) || !strings.Contains(h.Init[1], "-take the task") {
		t.Fatalf("the opening line, then the prompt: %+v", h)
	}
	if fi, err := os.Stat(filepath.Dir(h.Socket)); err != nil || !fi.IsDir() || !strings.HasPrefix(h.Socket, r.l.Home) {
		t.Fatalf("the socket's folder is made under the home: %s %v", h.Socket, err)
	}
	site := r.site()
	site.Node, site.Handle = "box", "box:%3"
	r.l.Ports.Devices = fakeDevices{"box": {"main": "/runner/accounts/k1/.claude"}}
	got, err = r.l.Prepare(site, "ann", nil, false, prompt(), "main", "", "")
	if err != nil || got.Hold == nil || got.Hold.Socket != paths.ChatSocket(r.l.Home, "ann") {
		t.Fatalf("a runner's session holds at the master's path, which the registry makes the runner's: %+v %v", got, err)
	}
}

// A Chat session works in its granted folders beside its own, as a terminal one does once /add-dir gave them; a terminal launch does not.
func TestAChatLaunchAddsTheGrantedFolders(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.Vendors = chatVendors{fakeVendors{"claude"}}
	dir, file := t.TempDir(), filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, nil, 0o600)
	granted := []string{dir, file, "/missing"}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "session_mode", Val: "terminal"}}); err != nil {
		t.Fatal(err)
	}
	if got := r.l.addDirs(r.site(), "ann", granted); slices.Contains(got, dir) {
		t.Fatalf("a terminal launch: %v", got)
	}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "session_mode", Val: "chat"}}); err != nil {
		t.Fatal(err)
	}
	if got := r.l.addDirs(r.site(), "ann", granted); !slices.Contains(got, dir) || slices.Contains(got, file) || slices.Contains(got, "/missing") {
		t.Fatalf("a Chat launch: %v", got)
	}
	site := r.site()
	site.Node = "box"
	if got := r.l.addDirs(site, "ann", granted); slices.Contains(got, dir) {
		t.Fatalf("a runner's launch: %v", got)
	}
}

// An agent that says nothing runs as its workspace says; its own setting wins. Open terminal gives the next launch a terminal, which the
// running session keeps until the launch after it, which follows the setting again.
func TestAWorkspaceSetsTheModeAndOpenTerminalHoldsOneSession(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.Vendors = chatVendors{fakeVendors{"claude"}}
	wants := func() bool {
		t.Helper()
		w, err := r.l.WantsChat("ann")
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	launch := func() bool {
		t.Helper()
		got, err := r.l.Prepare(r.site(), "ann", nil, false, "", "main", "", "")
		if err != nil {
			t.Fatal(err)
		}
		if kept, err := db.RunsChat(r.l.Q, "ann"); err != nil || kept != (got.Hold != nil) {
			t.Fatalf("kept as a Chat session: %v %v, launched as one: %v", kept, err, got.Hold != nil)
		}
		return got.Hold != nil
	}
	if _, err := r.l.Q.Exec("UPDATE workspaces SET session_mode = 'chat'"); err != nil {
		t.Fatal(err)
	}
	if !launch() || !wants() {
		t.Fatal("the workspace says chat")
	}
	if err := db.SetTerminalHold(r.l.Q, "ann", db.TerminalHoldAsked); err != nil {
		t.Fatal(err)
	}
	if wants() || r.l.ChatMode("ann") {
		t.Fatal("Open terminal asked for a terminal")
	}
	if launch() {
		t.Fatal("the launch after Open terminal is a terminal one")
	}
	if h, _ := db.TerminalHold(r.l.Q, "ann"); h != db.TerminalHoldOn || wants() || !r.l.ChatMode("ann") {
		t.Fatalf("the terminal session keeps its terminal, the next follows the setting: hold %d", h)
	}
	if !launch() {
		t.Fatal("the launch after the terminal session follows the setting")
	}
	if h, _ := db.TerminalHold(r.l.Q, "ann"); h != db.TerminalHoldNone {
		t.Fatalf("hold %d", h)
	}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "session_mode", Val: "terminal"}}); err != nil {
		t.Fatal(err)
	}
	if launch() || wants() {
		t.Fatal("the agent's own setting wins over its workspace's")
	}
}
