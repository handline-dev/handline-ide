package termchan

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/inputhold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// shellHost is a host that opens shells: each is a new pane stamped with its agent, listed until closed.
type shellHost struct {
	*fakeHost
	panes  map[string]string // handle -> agent of a shell
	cwds   []string
	closed []string
	runs   []string
	ended  map[string]term.PaneRun // run windows tmux keeps after their command
	tags   map[string]string       // handle -> the tag CreateRun gave its window
	blind  bool                    // the host cannot list its panes
	away   bool                    // the machine of every run did not answer
	out    []string                // what every run window shows
}

func newShellHost(h *fakeHost) *shellHost { return &shellHost{fakeHost: h, panes: map[string]string{}} }

func (h *shellHost) ListTerminals() map[string]bool {
	if h.blind {
		return nil
	}
	m := map[string]bool{"%1": true}
	for p := range h.panes {
		m[p] = true
	}
	return m
}

func (h *shellHost) CreateShell(cwd, _, agent string) (string, string) {
	handle := "%" + string(rune('2'+len(h.cwds)))
	h.cwds = append(h.cwds, cwd)
	h.panes[handle] = agent
	return handle, ""
}

func (h *shellHost) PaneShell(handle string) (string, bool) { return h.panes[handle], true }

func (h *shellHost) CloseTerminal(handle string, _ bool) (bool, string) {
	delete(h.panes, handle)
	h.closed = append(h.closed, handle)
	return true, ""
}

func (h *shellHost) CreateTerminal(string, string, string, string) (string, string) { return "", "" }
func (h *shellHost) RespawnTerminal(string) (bool, string)                          { return false, "" }

func shellRig(t *testing.T) (rig, *shellHost, string) {
	r := newRig(t)
	wt := t.TempDir()
	if _, err := r.e.DB.Exec("UPDATE agent_state SET worktree = ? WHERE agent = ?", wt, r.ann); err != nil {
		t.Fatal(err)
	}
	h := newShellHost(r.h)
	r.e.Backend = func() term.Backend { return h }
	return r, h, wt
}

func TestShellOpenStartsAShellInTheWorktreeAndEachCallAnother(t *testing.T) {
	r, h, wt := shellRig(t)
	a, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	am, bm := a.(map[string]any), b.(map[string]any)
	if am["terminal"] == bm["terminal"] || am["terminal"] == "%1" || am["cwd"] != wt || len(h.cwds) != 2 || h.cwds[0] != wt {
		t.Fatalf("two shells, neither the agent's own terminal, in the worktree: %v %v %v", am, bm, h.cwds)
	}
}

// With no agent the shell opens in the home folder, stamped as no agent's: shell.close closes it, the same most applies, and a command
// is refused, since a run is told to an agent.
func TestShellOpenWithNoAgentOpensAHomeShell(t *testing.T) {
	r, h, _ := shellRig(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := r.e.shellOpen(person("casey"), map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	sh, _ := m["terminal"].(string)
	if m["agent"] != nil || m["cwd"] != home || len(h.cwds) != 1 || h.cwds[0] != home || h.panes[sh] != homeShell {
		t.Fatalf("a home shell: %v %v %v", m, h.cwds, h.panes)
	}
	var re *rpc.Error
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"command": "ls", "block": "1:0"}); !errors.As(err, &re) || re.Data["gate"] != "state" {
		t.Fatalf("a command with no agent: %v", err)
	}
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": sh}); err != nil || len(h.closed) != 1 {
		t.Fatalf("closed: %v %v", err, h.closed)
	}
	for i := 0; i < MaxShells; i++ {
		if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": nil}); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := r.e.shellOpen(person("casey"), map[string]any{}); err == nil || !strings.Contains(err.Error(), "the home folder has 8 shells open") {
		t.Fatalf("one over the most: %v", err)
	}
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann}); err != nil {
		t.Fatalf("home shells do not count against an agent's: %v", err)
	}
}

func TestShellOpenRefusals(t *testing.T) {
	r, h, _ := shellRig(t)
	for _, p := range []map[string]any{{"agent": 3}, {"agent": ""}} {
		var re *rpc.Error
		if _, err := r.e.shellOpen(person("casey"), p); !errors.As(err, &re) || re.Data["field"] != "agent" {
			t.Fatalf("%v: %v", p, err)
		}
	}
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": "nobody/here"}); err == nil {
		t.Fatal("an agent nobody has")
	}
	r.e.DB.Exec("UPDATE agent_state SET worktree = '/no/such/dir' WHERE agent = ?", r.ann)
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann}); err == nil || len(h.cwds) != 0 {
		t.Fatalf("an agent whose worktree is gone: %v", err)
	}
	r.e.DB.Exec("UPDATE agent_state SET worktree = ? WHERE agent = ?", t.TempDir(), r.ann)
	for i := 0; i < MaxShells; i++ {
		if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann}); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann}); err == nil || !strings.Contains(err.Error(), "close one") {
		t.Fatalf("one over the most: %v", err)
	}
}

func TestAShellTakesKeystrokesAndResizesWithNoHolderButTheAgentsTerminalStillDoesNot(t *testing.T) {
	r, h, _ := shellRig(t)
	r.e.Holds = &inputhold.Store{DB: r.e.DB, Changed: r.e.HoldersChanged, Now: r.e.Now}
	got, _ := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	sh := got.(map[string]any)["terminal"].(string)
	data := base64.StdEncoding.EncodeToString([]byte("ls\r"))
	var re *rpc.Error
	if _, err := r.e.input(person("casey"), map[string]any{"terminal": sh, "data": data}); !errors.As(err, &re) || re.Data["gate"] != "role" {
		t.Fatalf("a member typed into a shell: %v", err)
	}
	owner := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "person", Info: map[string]any{"kind": "person", "name": "casey"}}}
	if _, err := r.e.input(owner, map[string]any{"terminal": sh, "data": data}); err != nil {
		t.Fatal(err)
	}
	if len(h.sent) != 1 || string(h.sent[0]) != "ls\r" {
		t.Fatalf("sent %q", h.sent)
	}
	if _, err := r.e.resize(owner, map[string]any{"terminal": sh, "cols": json.Number("40"), "rows": json.Number("10")}); err != nil {
		t.Fatalf("a shell has no size floor: %v", err)
	}
	if _, err := r.e.input(person("casey"), map[string]any{"terminal": "%1", "data": data}); !errors.As(err, &re) || re.Data["gate"] != "input_holder" {
		t.Fatalf("the agent's own terminal still wants the input held: %v", err)
	}
}

func TestShellCloseClosesAShellAndNothingElse(t *testing.T) {
	r, h, _ := shellRig(t)
	got, _ := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	sh := got.(map[string]any)["terminal"].(string)
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": "%1"}); err == nil || len(h.closed) != 0 {
		t.Fatalf("the agent's own terminal is not a shell: %v %v", err, h.closed)
	}
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": sh}); err != nil || len(h.closed) != 1 || h.closed[0] != sh {
		t.Fatalf("%v %v", err, h.closed)
	}
	// A shell its host cannot list is not known gone; once listed without it (it exited, or its run's command ended and took its
	// window), it counts as closed.
	h.blind = true
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": sh}); err == nil {
		t.Fatal("a shell the host cannot list was called closed")
	}
	h.blind = false
	if got, err := r.e.shellClose(person("casey"), map[string]any{"terminal": sh}); err != nil || len(h.closed) != 1 ||
		got.(map[string]any)["accepted"] != true {
		t.Fatalf("closing a shell already gone: %v %v %v", got, err, h.closed)
	}
}

// A run's window already gone counts as closed; one whose pane id is now another command's is not closed.
func TestCloseRunOfAGoneWindowIsDone(t *testing.T) {
	r, h, _ := shellRig(t)
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "sleep 9", "block": "12:1"}); err != nil {
		t.Fatal(err)
	}
	runs, _ := cmdruns.OfBlocks(r.e.DB, cmdruns.Block{Message: 12})
	run := runs[0]
	h.ended = map[string]term.PaneRun{run.Terminal: {Tag: "another"}}
	if err := r.e.CloseRun(run); err == nil || len(h.closed) != 0 {
		t.Fatalf("a window that is another command's now: %v %v", err, h.closed)
	}
	h.ended, h.away = map[string]term.PaneRun{}, true
	if err := r.e.CloseRun(run); err == nil {
		t.Fatal("a run whose machine did not answer was called closed")
	}
	h.away = false
	if err := r.e.CloseRun(run); err != nil || len(h.closed) != 0 {
		t.Fatalf("a window already gone: %v %v", err, h.closed)
	}
}

func (h *shellHost) CreateRun(cwd, title, agent, tag, prelude, command string, _ bool) (string, string) {
	handle, why := h.CreateShell(cwd, title, agent)
	h.runs = append(h.runs, tag+" "+prelude+command)
	if h.tags == nil {
		h.tags = map[string]string{}
	}
	h.tags[handle] = tag
	return handle, why
}

func (h *shellHost) PaneRuns() map[string]term.PaneRun { return h.ended }

func (h *shellHost) PaneRunsAnswered() (map[string]term.PaneRun, func(string) bool) {
	return h.ended, func(string) bool { return !h.away }
}
func (h *shellHost) RunOutput(string, int) []string { return h.out }

func TestShellOpenWithACommandRunsItAndRecordsTheRunOfItsBlock(t *testing.T) {
	r, h, wt := shellRig(t)
	got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "go test ./...", "block": "12:1"})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	runs, _ := cmdruns.OfBlocks(r.e.DB, cmdruns.Block{Message: 12})
	if len(runs) != 1 || runs[0].Block != "12:1" || runs[0].Terminal != m["terminal"] || runs[0].State != "running" ||
		runs[0].Agent != r.ann || runs[0].Command != "go test ./..." || // the agent told how it ends, and what it ran
		len(h.runs) != 1 || h.runs[0] != runs[0].Tag()+" go test ./..." || m["cwd"] != wt {
		t.Fatalf("%v %+v %q", m, runs, h.runs)
	}
}

// "r<item id>:<n>" runs a block of the agent's own reply item, kept under that item; another agent's reply, or no reply, is not_found
// and opens no window.
func TestShellOpenRunsABlockOfTheAgentsOwnReplyItem(t *testing.T) {
	r, h, _ := shellRig(t)
	for _, row := range []struct {
		agent  string
		values sqltext.SQL
	}{
		{r.ann, `1, 100, 'text', 1000, '{"text":"run it"}'`},
		{"bob", `1, 100, 'text', 2000, '{"text":"for bob"}'`},
		{r.ann, `2, 100, 'tool_use', 3000, '{}'`},
	} {
		if _, err := r.e.DB.Exec(string(`INSERT INTO `+storetest.TranscriptEvents(t, r.e.DB)+`(agent, seq, at, kind, item, body) VALUES(?, `+row.values+`)`), row.agent); err != nil {
			t.Fatal(err)
		}
	}
	for _, block := range []string{"r2000:0", "r3000:0", "r9:0"} {
		var re *rpc.Error
		_, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "true", "block": block})
		if !errors.As(err, &re) || re.Data["what"] != "item" || len(h.cwds) != 0 {
			t.Fatalf("%s is not one of ann's replies: %v", block, err)
		}
	}
	got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "make", "block": "r1000:1"})
	if err != nil {
		t.Fatal(err)
	}
	runs, _ := cmdruns.OfReply(r.e.DB, 1000)
	if len(runs) != 1 || runs[0].Block != "r1000:1" || runs[0].Terminal != got.(map[string]any)["terminal"] || len(h.runs) != 1 {
		t.Fatalf("%+v %q", runs, h.runs)
	}
	if msgs, _ := cmdruns.OfBlocks(r.e.DB, cmdruns.Block{Message: 1000}); len(msgs) != 0 {
		t.Fatalf("a reply's run is not message 1000's: %+v", msgs)
	}
}

func TestShellOpenCommandAndBlockGoTogetherAndAreChecked(t *testing.T) {
	r, h, _ := shellRig(t)
	for _, c := range []struct {
		p     map[string]any
		field string
	}{
		{map[string]any{"command": "true"}, "block"},
		{map[string]any{"block": "1:0"}, "command"},
		{map[string]any{"command": "", "block": "1:0"}, "command"},
		{map[string]any{"command": 5, "block": "1:0"}, "command"},
		{map[string]any{"command": strings.Repeat("x", maxCommand+1), "block": "1:0"}, "command"},
		{map[string]any{"command": "true", "block": "first"}, "block"},
		{map[string]any{"command": "true", "block": 7}, "block"},
	} {
		c.p["agent"] = r.ann
		var re *rpc.Error
		if _, err := r.e.shellOpen(person("casey"), c.p); !errors.As(err, &re) || re.Data["field"] != c.field || len(h.cwds) != 0 {
			t.Fatalf("%v: %v", c.p, err)
		}
	}
	if runs, _ := cmdruns.All(r.e.DB); len(runs) != 0 {
		t.Fatalf("a refused call records nothing: %+v", runs)
	}
}

func TestAFinishedRunsWindowIsNotAShellInUseAndARerunClosesItsOld(t *testing.T) {
	r, h, _ := shellRig(t)
	h.ended = map[string]term.PaneRun{}
	open := func(block string) string {
		got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "true", "block": block})
		if err != nil {
			t.Fatal(block, err)
		}
		return got.(map[string]any)["terminal"].(string)
	}
	first := open("5:0")
	h.ended[first] = term.PaneRun{Tag: h.tags[first]} // ended, keeping the tag it was made with, as tmux does
	other := open("5:1")
	h.ended[other] = term.PaneRun{Tag: h.tags[other]}
	if again := open("5:0"); len(h.closed) != 1 || h.closed[0] != first || again == first || other == first {
		t.Fatalf("a rerun of a block closes the window it had: %v", h.closed)
	}
	// A reply's block the same: its runs are read under the reply, not message 5000's.
	if _, err := r.e.DB.Exec(string(`INSERT INTO `+storetest.TranscriptEvents(t, r.e.DB)+`(agent, seq, at, kind, item, body) VALUES(?, 1, 100, 'text', 5000, '{"text":"x"}')`), r.ann); err != nil {
		t.Fatal(err)
	}
	reply := open("r5000:0")
	h.ended[reply] = term.PaneRun{Tag: h.tags[reply]}
	if open("r5000:0"); len(h.closed) != 2 || h.closed[1] != reply {
		t.Fatalf("a rerun of a reply's block closes the window it had: %v", h.closed)
	}
	shell, _ := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	plain := shell.(map[string]any)["terminal"].(string)
	_, _ = cmdruns.StartWith(r.e.DB, cmdruns.Block{Message: 7, N: 0}, plain, "", "", cmdruns.Now(), nil) // after a tmux restart a run row names a handle a plain shell now has
	open("7:0")
	for _, c := range h.closed {
		if c == plain {
			t.Fatalf("a rerun closed the plain shell that has the old handle: %v", h.closed)
		}
	}
	for i := 0; i < MaxShells+2; i++ {
		w := open("6:" + strconv.Itoa(i))
		h.ended[w] = term.PaneRun{Dead: true}
	}
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann}); err != nil {
		t.Fatalf("kept windows of finished commands fill no cap: %v", err)
	}
}

// A run proposal's command starts only through StartRun, at the founder's approve, and only once; shell.open takes no p block.
func TestAProposalsCommandRunsOnceAndNeverFromShellOpen(t *testing.T) {
	r, h, wt := shellRig(t)
	var re *rpc.Error
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "true", "block": "p9:0"}); !errors.As(err, &re) || re.Data["field"] != "block" || len(h.runs) != 0 {
		t.Fatalf("shell.open ran a proposal's block: %v %q", err, h.runs)
	}
	handle, err := r.e.StartRun(r.ann, wt, "rm -r out", cmdruns.ProposalBlock(9), nil)
	if err != nil {
		t.Fatal(err)
	}
	run, ok, _ := cmdruns.OfProposalRun(r.e.DB, 9)
	if !ok || run.Terminal != handle || run.Agent != r.ann || run.Command != "rm -r out" || len(h.runs) != 1 || h.cwds[0] != wt {
		t.Fatalf("%+v %v %q", run, ok, h.runs)
	}
	h.ended = map[string]term.PaneRun{handle: {Tag: run.Tag(), Dead: true, Status: 1}}
	if _, err := r.e.StartRun(r.ann, wt, "rm -r out", cmdruns.ProposalBlock(9), nil); !errors.As(err, &re) || re.Data["gate"] != "state" || len(h.runs) != 1 || len(h.closed) != 0 {
		t.Fatalf("a proposal's command ran twice, or its window was closed: %v %q %q", err, h.runs, h.closed)
	}
}

// boxRemote is a runner, box, that opens shells and runs and lists them; what else a runner does is not asked here.
type boxRemote struct {
	term.Remote
	windows term.Windows
	opened  []string
}

func (b *boxRemote) Shell(node, agent, cwd, _ string) (string, error) {
	b.opened = append(b.opened, "shell "+node+" "+agent+" "+cwd)
	return "%8", nil
}
func (b *boxRemote) Run(node, agent, cwd, _, _, command string, _ bool) (string, error) {
	b.opened = append(b.opened, "run "+node+" "+agent+" "+cwd+" "+command)
	return "%9", nil
}
func (b *boxRemote) Windows(string) (term.Windows, error) { return b.windows, nil }
func (b *boxRemote) Nodes() []string                      { return []string{"box"} }

// An agent whose worktree is on a runner gets its shells and commands there, counted against the shells open there; with that runner
// offline, shell.open says which machine is.
func TestAShellAndACommandOfAnAgentOnARunnerOpenThereAndAnOfflineOneSaysSo(t *testing.T) {
	r, h, wt := shellRig(t)
	box := &boxRemote{windows: term.Windows{Shells: map[string]string{}, Runs: map[string]term.PaneRun{}}}
	offline := false
	m := &term.Machines{Local: h, Remote: box, Machine: func(cwd string) (string, error) {
		if cwd != wt {
			return "", nil
		}
		if offline {
			return "", errors.New("MacBook is offline")
		}
		return "box", nil
	}}
	r.e.Backend = func() term.Backend { return m }
	for _, statement := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_box', 'p1', 'box', 'h', 1)",
		"INSERT INTO nodes(id, device, joined_at) VALUES('box', 'dev_box', 1)",
	} {
		if _, err := r.e.DB.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	if err != nil || got.(map[string]any)["terminal"] != "box:%8" {
		t.Fatalf("the shell: %v %v", got, err)
	}
	got, err = r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "make", "block": "12:1"})
	if err != nil || got.(map[string]any)["terminal"] != "box:%9" {
		t.Fatalf("the run: %v %v", got, err)
	}
	if runs, _ := cmdruns.OfBlocks(r.e.DB, cmdruns.Block{Message: 12}); len(runs) != 1 || runs[0].Terminal != "box:%9" {
		t.Fatalf("the run's row: %+v", runs)
	}
	if want := "shell box " + r.ann + " " + wt + ",run box " + r.ann + " " + wt + " make"; strings.Join(box.opened, ",") != want {
		t.Fatalf("box opened %q", box.opened)
	}
	if len(h.cwds) != 0 || len(h.runs) != 0 {
		t.Fatalf("this machine opened %q %q", h.cwds, h.runs)
	}
	for i := range MaxShells {
		box.windows.Shells[strconv.Itoa(i)] = r.ann
	}
	if _, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann}); err == nil || !strings.Contains(err.Error(), "close one") {
		t.Fatalf("the shells open on box count: %v", err)
	}
	offline = true
	for _, p := range []map[string]any{{"agent": r.ann}, {"agent": r.ann, "command": "make", "block": "13:1"}} {
		if _, err := r.e.shellOpen(person("casey"), p); err == nil || !strings.Contains(err.Error(), "MacBook is offline") {
			t.Fatalf("%v with box offline: %v", p, err)
		}
	}
}

// A run given secrets reads each from its file in its own shell, before its command: the variable holds the file's bytes exactly, the
// recorded command is the one proposed, NAME_FILE is the file's path, and a file it cannot read stops the run before the command.
func TestARunReadsTheSecretsItNamesInItsOwnShell(t *testing.T) {
	r, h, wt := shellRig(t)
	dir := t.TempDir()
	key := filepath.Join(dir, "it's key")
	if err := os.WriteFile(key, []byte("-----BEGIN KEY-----\nabc $HOME `x`\n-----END KEY-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	command := `printf '%s|%s|%s' "$ASC_KEY" "${OTHER-unset}" "$(sh -c 'echo "$ASC_KEY_FILE"')"`
	if _, err := r.e.StartRun(r.ann, wt, command, cmdruns.ProposalBlock(9), map[string]string{"ASC_KEY": key}); err != nil {
		t.Fatal(err)
	}
	if run, _, _ := cmdruns.OfProposalRun(r.e.DB, 9); run.Command != command {
		t.Fatalf("recorded: %q", run.Command)
	}
	_, sent, _ := strings.Cut(h.runs[len(h.runs)-1], " ")
	if strings.Contains(sent, "BEGIN KEY") {
		t.Fatalf("the value is on the command line: %q", sent)
	}
	out, err := exec.Command("/bin/sh", "-c", sent).Output()
	if want := "-----BEGIN KEY-----\nabc $HOME `x`\n-----END KEY-----\n|unset|" + key; err != nil || string(out) != want {
		t.Fatalf("ran: %q %v", out, err)
	}
	gone := secretsPrelude(map[string]string{"ASC_KEY": filepath.Join(dir, "none")}) + "echo ran"
	out, err = exec.Command("/bin/sh", "-c", gone).CombinedOutput()
	if !strings.Contains(string(out), "secret ASC_KEY cannot be read where") || strings.Contains(string(out), "ran") || err == nil {
		t.Fatalf("a missing file: %q %v", out, err)
	}
}

// Closing the tab of a window whose run proposal's command still runs leaves it running and its run open; stop ends it; a plain shell
// closes either way, and so does the window once its command ended.
func TestATabCloseKeepsARunningProposalsWindowAndStopEndsIt(t *testing.T) {
	r, h, wt := shellRig(t)
	handle, err := r.e.StartRun(r.ann, wt, "deploy", cmdruns.ProposalBlock(9), nil)
	if err != nil {
		t.Fatal(err)
	}
	run, _, _ := cmdruns.OfProposalRun(r.e.DB, 9)
	h.ended = map[string]term.PaneRun{handle: {Tag: run.Tag()}}
	got, err := r.e.shellClose(person("casey"), map[string]any{"terminal": handle})
	if err != nil || len(h.closed) != 0 || got.(map[string]any)["accepted"] != true {
		t.Fatalf("a tab close ended a running proposal's command: %v %v %v", got, err, h.closed)
	}
	if still, _, _ := cmdruns.OfProposalRun(r.e.DB, 9); still.State != "running" {
		t.Fatalf("its run is %s", still.State)
	}
	h.away = true // a machine that does not answer keeps it too
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": handle}); err != nil || len(h.closed) != 0 {
		t.Fatalf("an unanswered machine's run window was closed: %v %v", err, h.closed)
	}
	h.away = false
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": handle, "stop": true}); err != nil || len(h.closed) != 1 || h.closed[0] != handle {
		t.Fatalf("stop did not close it: %v %v", err, h.closed)
	}
	h.closed = nil
	delete(h.ended, handle) // its window gone, the run ends at the next look
	if err := cmdruns.Settle(r.e.DB, r.e.RunsAnswered, cmdruns.Now(), nil); err != nil {
		t.Fatal(err)
	}
	if ended, _, _ := cmdruns.OfProposalRun(r.e.DB, 9); ended.State != "stopped" {
		t.Fatalf("a stopped run is %s", ended.State)
	}

	plain, _ := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann})
	sh := plain.(map[string]any)["terminal"].(string)
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": sh}); err != nil || len(h.closed) != 1 {
		t.Fatalf("a plain shell did not close: %v %v", err, h.closed)
	}
	other, _ := r.e.StartRun(r.ann, wt, "deploy", cmdruns.ProposalBlock(10), nil)
	done, _, _ := cmdruns.OfProposalRun(r.e.DB, 10)
	h.ended[other] = term.PaneRun{Tag: done.Tag(), Dead: true}
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": other}); err != nil || len(h.closed) != 2 {
		t.Fatalf("an ended command's window did not close: %v %v", err, h.closed)
	}
	taken, _ := r.e.StartRun(r.ann, wt, "deploy", cmdruns.ProposalBlock(11), nil)
	h.ended[taken] = term.PaneRun{Tag: "a later window's"} // its row still says running, but the handle is another window's now
	if _, err := r.e.shellClose(person("casey"), map[string]any{"terminal": taken}); err != nil || len(h.closed) != 3 {
		t.Fatalf("a handle a later window took was kept: %v %v", err, h.closed)
	}
}

// onRunner is a host that opens its windows on runner node n1, whose device a run's row is bound to.
type onRunner struct {
	*shellHost
	whileOpening func() // runs while a window is opening, as a removal or a rejoin of the device does
}

func (h onRunner) RunnerOf(string) (string, error) { return "n1", nil }

func (h onRunner) CreateRun(cwd, title, agent, tag, prelude, command string, keep bool) (string, string) {
	if h.whileOpening != nil {
		h.whileOpening()
	}
	return h.shellHost.CreateRun(cwd, title, agent, tag, prelude, command, keep)
}

func TestARunIsBoundToTheDeviceItsWindowOpenedOn(t *testing.T) {
	r, h, _ := shellRig(t)
	for _, statement := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_old', 'p1', 'Mac mini', 'h1', 1)",
		"INSERT INTO nodes(id, device, joined_at) VALUES('n1', 'dev_old', 1)",
	} {
		if _, err := r.e.DB.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	host := onRunner{shellHost: h}
	r.e.Backend = func() term.Backend { return host }
	open := func(block string) (any, error) {
		return r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "make", "block": block})
	}
	if _, err := open("12:1"); err != nil {
		t.Fatal(err)
	}
	if run, _ := cmdruns.OfBlocks(r.e.DB, cmdruns.Block{Message: 12}); len(run) != 1 || run[0].Device != "dev_old" {
		t.Fatalf("a run is bound to its device: %+v", run)
	}
	// The device is replaced, the same node id coming back as another device, while the window opens: the window is closed and no run kept.
	host.whileOpening = func() {
		for _, statement := range []sqltext.SQL{
			"DELETE FROM devices WHERE id = 'dev_old'",
			"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_new', 'p1', 'Mac mini', 'h2', 2)",
			"UPDATE nodes SET device = 'dev_new' WHERE id = 'n1'",
		} {
			if _, err := r.e.DB.Exec(string(statement)); err != nil {
				t.Fatal(err)
			}
		}
	}
	closed := len(h.closed)
	if _, err := open("12:2"); err == nil || len(h.closed) != closed+1 {
		t.Fatalf("the window of a replaced device is closed: %v %v", err, h.closed)
	}
	if run, _ := cmdruns.OfBlocks(r.e.DB, cmdruns.Block{Message: 12}); len(run) != 1 || run[0].Block != "12:1" {
		t.Fatalf("no run is kept for it: %+v", run)
	}
}
