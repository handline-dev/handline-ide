package compose

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"testing"
	"unicode/utf8"

	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/tick"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

func TestNeedsYouComesFromTheWaitFileAndTheSessionFileAndStopsWhenTheTurnMovedOn(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p := &Parts{db: d, home: home}
	env := &prompts.Env{}
	p.SetPrompts(env)
	needs := p.needsYou()
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'RUNNING', 1)"); err != nil {
		t.Fatal(err)
	}
	if needs("worker") != nil || env.AtDialog("worker") {
		t.Fatal("an agent with nothing waiting needs nobody")
	}
	write := func(m map[string]any) {
		b, _ := json.Marshal(m)
		os.MkdirAll(filepath.Join(home, "waiting"), 0o755)
		os.WriteFile(filepath.Join(home, "waiting", "worker.json"), b, 0o644)
	}
	write(map[string]any{"tool": "Bash", "command": "rm -rf build", "since": 1700, "after_event_id": 5})
	n := needs("worker")
	if n == nil || n.Kind != "permission" || n.Source != "hook" || n.Title != "Waiting for your OK" || n.Text != "Bash: rm -rf build" || n.Since != 1700 || !env.AtDialog("worker") {
		t.Fatalf("%+v", n)
	}
	write(map[string]any{"tool": "AskUserQuestion", "command": "which one", "since": 1700})
	if n := needs("worker"); n == nil || n.Kind != "question" || n.Title != "Asked you a question" {
		t.Fatalf("a question put to the person: %+v", n)
	}
	// The agent reported after the prompt (event 9 > 5): it was answered, and nobody is needed.
	write(map[string]any{"tool": "Bash", "command": "x", "since": 1700, "after_event_id": 5})
	if _, err := d.Exec("INSERT INTO events(id, ts, agent, kind) VALUES(9, 1701, 'worker', 'report')"); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n != nil {
		t.Fatalf("a turn that went on past the prompt still needs someone: %+v", n)
	}
}

func TestASessionFileSayingWaitingNeedsAPersonAndOneSayingBusyDoesNot(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	config, err := team.AccountConfigDir(home, teamtest.Account(t, home, "acct"))
	if err != nil {
		t.Fatal(err)
	}
	wt := t.TempDir()
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated, account, worktree, terminal) VALUES('worker', 'RUNNING', 1, 'acct', ?, '%1')", wt); err != nil {
		t.Fatal(err)
	}
	pid := os.Getpid() // a live process
	put := func(status, waitingFor string) {
		dir := filepath.Join(config, "sessions")
		os.MkdirAll(dir, 0o755)
		rec, _ := json.Marshal(map[string]any{"pid": pid, "sessionId": "s", "cwd": wt, "version": "2.1.296", "peerProtocol": 1,
			"messagingSocketPath": "/tmp/x.sock", "status": status, "waitingFor": waitingFor, "updatedAt": 5000000})
		os.WriteFile(filepath.Join(dir, strconv.Itoa(pid)+".json"), rec, 0o644)
		os.WriteFile(filepath.Join(dir, strconv.Itoa(pid)+".k.key"), []byte("k"), 0o600)
	}
	put("busy", "")
	if n := (&Parts{db: d, home: home}).needsYou()("worker"); n != nil {
		t.Fatalf("a busy session needs nobody: %+v", n)
	}
	put("waiting", "permission prompt")
	n := (&Parts{db: d, home: home}).needsYou()("worker")
	if n == nil || n.Kind != "permission" || n.Source != "session" || n.Title != "Waiting for your OK" || n.Text != "permission prompt" || n.Since != 5000 {
		t.Fatalf("%+v", n)
	}
}

// A wait file outlives a session that died at its prompt; it counts only for a row that is running and open.
func TestAWaitFileDoesNotOutliveItsSession(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	os.MkdirAll(filepath.Join(home, "waiting"), 0o755)
	os.WriteFile(filepath.Join(home, "waiting", "worker.json"), []byte(`{"tool":"Bash","command":"rm -rf build","since":1700}`), 0o644)
	needs := (&Parts{db: d, home: home}).needsYou()
	if needs("worker") != nil {
		t.Fatal("no row: nobody is waiting")
	}
	for name, row := range map[string]sqltext.SQL{
		"closed":  "INSERT INTO agent_state(agent, state, updated, closed_at) VALUES('worker', 'IDLE', 1, 2000)",
		"parked":  "INSERT INTO agent_state(agent, state, updated, wake_at) VALUES('worker', 'PARKED', 1, 9000)",
		"stalled": "INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'STALLED', 1)",
	} {
		d.Exec("DELETE FROM agent_state")
		if _, err := d.Exec(string(row)); err != nil {
			t.Fatal(err)
		}
		if n := needs("worker"); n != nil {
			t.Errorf("%s: a row that is not running still needs someone: %+v", name, n)
		}
	}
	d.Exec("DELETE FROM agent_state")
	d.Exec("INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'RUNNING', 1)")
	if needs("worker") == nil {
		t.Fatal("a running row at its prompt")
	}
	d.Exec("DELETE FROM agent_state")
	_, _ = d.Exec("INSERT INTO agent_state(agent, state, updated, closed_at, stop_kind, stop_tries) VALUES('worker', 'STALLED', 1, 2000, 'start', 3)")
	if n := needs("worker"); n == nil || n.Kind != "start_failed" {
		t.Fatalf("a closed agent whose starts for waiting work failed has the stall card: %+v", n)
	}
}

// A prompt the person answered stays in the wait file while its tool runs; the session says busy, and that ends the need.
func TestALiveSessionThatIsBusyEndsTheNeedTheWaitFileStillSays(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	config, err := team.AccountConfigDir(home, teamtest.Account(t, home, "acct"))
	if err != nil {
		t.Fatal(err)
	}
	wt := t.TempDir()
	d.Exec("INSERT INTO agent_state(agent, state, updated, account, worktree, terminal) VALUES('worker', 'RUNNING', 1, 'acct', ?, '%1')", wt)
	os.MkdirAll(filepath.Join(home, "waiting"), 0o755)
	os.WriteFile(filepath.Join(home, "waiting", "worker.json"), []byte(`{"tool":"Bash","command":"tools/suite.sh","since":1700}`), 0o644)
	put := func(status, waitingFor string) {
		dir := filepath.Join(config, "sessions")
		os.MkdirAll(dir, 0o755)
		pid := os.Getpid()
		rec, _ := json.Marshal(map[string]any{"pid": pid, "sessionId": "s", "cwd": wt, "version": "2.1.296", "peerProtocol": 1,
			"messagingSocketPath": "/tmp/x.sock", "status": status, "waitingFor": waitingFor, "updatedAt": 5000000})
		os.WriteFile(filepath.Join(dir, strconv.Itoa(pid)+".json"), rec, 0o644)
		os.WriteFile(filepath.Join(dir, strconv.Itoa(pid)+".k.key"), []byte("k"), 0o600)
	}
	needs := (&Parts{db: d, home: home}).needsYou()
	put("waiting", "permission prompt")
	if n := needs("worker"); n == nil || n.Source != "hook" {
		t.Fatalf("a session at its prompt: %+v", n)
	}
	put("busy", "")
	if n := needs("worker"); n != nil {
		t.Fatalf("a session that is busy again still needs someone: %+v", n)
	}
}

// A row's worktree may be recorded as `<repo>::<path>`; the session is still found by the path.
func TestNeedsYouFindsTheSessionOfAWorktreeRecordedAsRepoAndPath(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	config, err := team.AccountConfigDir(home, teamtest.Account(t, home, "acct"))
	if err != nil {
		t.Fatal(err)
	}
	wt := t.TempDir()
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated, account, worktree, terminal) VALUES('worker', 'RUNNING', 1, 'acct', ?, '%1')", "repo-id::"+wt); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(home, "waiting"), 0o755)
	os.WriteFile(filepath.Join(home, "waiting", "worker.json"), []byte(`{"tool":"Bash","command":"tools/suite.sh","since":1700}`), 0o644)
	put := func(status, waitingFor string) {
		dir := filepath.Join(config, "sessions")
		os.MkdirAll(dir, 0o755)
		pid := os.Getpid()
		rec, _ := json.Marshal(map[string]any{"pid": pid, "sessionId": "s", "cwd": wt, "version": "2.1.296", "peerProtocol": 1,
			"messagingSocketPath": "/tmp/x.sock", "status": status, "waitingFor": waitingFor, "updatedAt": 5000000})
		os.WriteFile(filepath.Join(dir, strconv.Itoa(pid)+".json"), rec, 0o644)
		os.WriteFile(filepath.Join(dir, strconv.Itoa(pid)+".k.key"), []byte("k"), 0o600)
	}
	needs := (&Parts{db: d, home: home}).needsYou()
	put("busy", "")
	if n := needs("worker"); n != nil {
		t.Fatalf("a live session that is not waiting clears the stale wait file: %+v", n)
	}
	os.Remove(filepath.Join(home, "waiting", "worker.json"))
	put("waiting", "permission prompt")
	if n := needs("worker"); n == nil || n.Source != "session" {
		t.Fatalf("a session waiting is reported: %+v", n)
	}
}

func TestAPromptTheNotificationHookReportsNeedsAPersonOnlyBehindTheSwitch(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'RUNNING', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := hooks.Apply(d, home, "worker", "Notification", map[string]any{"notification_type": "permission_prompt"}, "n1", 1700); err != nil {
		t.Fatal(err)
	}
	if n := (&Parts{db: d, home: home}).needsYou()("worker"); n != nil {
		t.Fatalf("the switch is off, and the notification raised a card: %+v", n)
	}
	needs := (&Parts{db: d, home: home, notified: true}).needsYou()
	n := needs("worker")
	if n == nil || n.Kind != "permission" || n.Source != "notification" || n.Title != "Waiting for your OK" || n.Since != 1700 {
		t.Fatalf("%+v", n)
	}
	os.MkdirAll(filepath.Join(home, "waiting"), 0o755)
	os.WriteFile(filepath.Join(home, "waiting", "worker.json"), []byte(`{"tool": "Bash", "command": "make", "since": 1690}`), 0o644)
	if n := needs("worker"); n == nil || n.Source != "notification" {
		t.Fatalf("the permission hook's card stands over a prompt nobody answered: %+v", n)
	}
	os.WriteFile(filepath.Join(home, "waiting", "worker.json"), []byte(`{"tool": "AskUserQuestion", "since": 1690}`), 0o644)
	if _, err := d.Exec("UPDATE agent_state SET state = 'IDLE'"); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n != nil {
		t.Fatalf("a question is left to its own card: %+v", n)
	}
	os.Remove(filepath.Join(home, "waiting", "worker.json"))
	if err := hooks.Apply(d, home, "worker", "PostToolUse", map[string]any{"tool_name": "Bash"}, "n2", 1710); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n != nil {
		t.Fatalf("the tool ran, and the card is still up: %+v", n)
	}
}

// A dialog stall or an agent the healer gave up on is one waiting-agent card from the daemon's own record, and it goes with its cause.
func TestADialogStallAndAnUnhealedAgentAreOneCardEachAndGoWhenTheirCauseDoes(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	needs := (&Parts{db: d, home: home}).needsYou()
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, detail, updated) VALUES('worker', 'IDLE', '', 1)"); err != nil {
		t.Fatal(err)
	}
	if needs("worker") != nil {
		t.Fatal("nothing waits")
	}
	set := func(state, kind, detail string, args ...string) {
		js := any(nil)
		if len(args) == 2 {
			b, _ := json.Marshal(map[string]string{args[0]: args[1]})
			js = string(b)
		}
		if _, err := d.Exec("UPDATE agent_state SET state = ?, stop_kind = NULLIF(?, ''), detail = ?, stop_facts = ?, stop_since = 1700, stop_tries = 3, updated = 1700 WHERE agent = 'worker'", state, kind, detail, js); err != nil {
			t.Fatal(err)
		}
	}
	set("STALLED", "dialog", "worker's terminal is showing a "+lifecycle.DialogStall+" only a person answers - nothing was typed into it. a dialog is open on its screen: Pick a theme", "ask", "Pick a theme")
	if n := needs("worker"); n == nil || n.Kind != "dialog" || n.Source != "daemon" || n.Since != 1700 || n.Title != "Stuck at a start-up dialog" ||
		n.Text != "Claude Code is asking Pick a theme. Only you can answer it, in the terminal." {
		t.Fatalf("a start-up dialog stall is a dialog card, its text without the agent's name: %+v", n)
	}
	set("IDLE", "", "the dialog is answered; the stall is lifted")
	if needs("worker") != nil {
		t.Fatal("the card goes when the dialog closes")
	}
	set("STALLED", "login", "authentication_failed on acct and no other account can take it (none)")
	if n := needs("worker"); n != nil {
		t.Fatalf("an expired login has its own warning, not this card: %+v", n)
	}
	if _, err := d.Exec(`UPDATE agent_state SET state = 'STALLED', stop_kind = 'login', detail = 'cannot run fable without usage credits on acct', ` +
		`stop_facts = '{"cause":"credits","model":"fable","account":"acct","why":"no account can take one more agent"}', updated = 1700 WHERE agent = 'worker'`); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n == nil || n.Kind != "credits" || n.Source != "daemon" || n.Title != "Its model can't run on any account" ||
		n.Text != "acct has no usage credits for fable, and no other account can take it." || n.Detail != "no account can take one more agent" {
		t.Fatalf("a model no account can run is a card that says so: %+v", n)
	}
	set("STALLED", "start", "3 "+lifecycle.StartStall+": the repo is no git checkout", "why", "the repo is no git checkout")
	if n := needs("worker"); n == nil || n.Kind != "start_failed" || n.Title != "Won't start" || n.Text != "Could not start: the repo is no git checkout." || n.Detail != "the repo is no git checkout" {
		t.Fatalf("starts that failed: a reason the card has no words for is said as it is: %+v", n)
	}
	for _, q := range []sqltext.SQL{"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_air', 'p1', 'MacBook Air', 'h', 1)",
		"INSERT INTO nodes(id, joined_at, device) VALUES('cbe5b4619359618b', 1, 'dev_air')"} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	for why, text := range map[string]string{
		"could not send the launch command: node cbe5b4619359618b is not linked to this main computer":                      "Could not start: its machine (MacBook Air) is offline.",
		"account 'Work' is not logged in on MacBook Air.\nA human logs in there once (Handline never touches credentials).": "Could not start: account 'Work' is not logged in on MacBook Air.",
		"could not type into %1: no server running on /private/tmp/tmux-501/handline-85e06073":                              "Could not start: its terminal is gone.",
		"the terminal did not open":                                 "Could not start: the terminal did not open.",
		"node 0123456789abcdef is not linked to this main computer": "Could not start: its machine is offline.",
	} {
		set("STALLED", "wake", "3 "+lifecycle.WakeStall+": "+why, "why", why)
		if n := needs("worker"); n == nil || n.Kind != "no_session" || n.Title != "Woke but didn't start" || n.Text != text || n.Detail != why {
			t.Fatalf("wakes that started nothing, in plain words: %+v", n)
		}
	}
	set("STALLED", "trust", "worker's terminal is showing claude's "+lifecycle.TrustStall+" for /w/tree (account a, recorded worktree /w/tree) - nothing was typed into it", "folder", "/w/tree")
	if n := needs("worker"); n == nil || n.Kind != "trust" || n.Title != "Waiting for folder trust" ||
		n.Text != "Claude Code is asking whether to trust the files in /w/tree. Only you can answer it, in the terminal." {
		t.Fatalf("a folder-trust prompt: %+v", n)
	}
	// The text comes from the stored facts, never from the detail's words; a stall raised before they were kept still has a card.
	set("STALLED", "trust", "worker's terminal is showing a folder-trust prompt for /elsewhere (account a)")
	if n := needs("worker"); n == nil || n.Text != "Claude Code is asking whether to trust the files in its folder. Only you can answer it, in the terminal." {
		t.Fatalf("a trust stall without facts: %+v", n)
	}
	writeVendor(t, home, "coder", "codex")
	coder := teamtest.Key(t, home, "coder")
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, stop_kind, detail, updated) VALUES(?, 'STALLED', 'trust', '', 1700)", coder); err != nil {
		t.Fatal(err)
	}
	if n := needs(coder); n == nil || n.Text != "Codex is asking whether to trust the files in its folder. Only you can answer it, in the terminal." {
		t.Fatalf("a Codex trust stall: %+v", n)
	}
	if _, err := d.Exec("UPDATE agent_state SET stop_kind = 'dialog' WHERE agent = ?", coder); err != nil {
		t.Fatal(err)
	}
	if n := needs(coder); n == nil || n.Text != "Codex is asking a question. Only you can answer it, in the terminal." {
		t.Fatalf("a Codex start-up dialog: %+v", n)
	}
	set("IDLE", "", "")
	// The healer at its last rung stops the agent as "stuck"; a start or a turn ends the stop.
	if _, _, err := sessionstate.Failed(d, "worker", sessionstate.Cause{Kind: verdict.StuckStuck, What: "stuck after restarts", Why: "its turn is hung"}); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n == nil || n.Kind != "stuck" || n.Since == 0 || n.Title != "Stopped answering" || strings.HasPrefix(n.Text, "stuck") || n.Detail != "its turn is hung" {
		t.Fatalf("stuck past every step: %+v", n)
	}
	if _, err := sessionstate.Started(d, "worker"); err != nil {
		t.Fatal(err)
	}
	if needs("worker") != nil {
		t.Fatal("the card goes when the stop ends")
	}
}

// Every kind a session file can say has a title of at most 40 characters.
func TestEveryKindASessionSaysHasAShortTitle(t *testing.T) {
	for _, waiting := range []string{"permission", "question", "usage limit", "a dialog"} {
		kind := peerinbox.Session{Status: "waiting", WaitingFor: waiting}.NeedsKind()
		if title := titles[kind]; title == "" || utf8.RuneCountInString(title) > 40 {
			t.Errorf("%s (%s): %q", waiting, kind, title)
		}
	}
}

func TestTheLimitDialogIsTheDaemonsOnlyWhileItCanActOnIt(t *testing.T) {
	wall := tick.Trigger{Fired: true, Kind: "usage"}
	for _, c := range []struct {
		name    string
		atLimit bool
		t       tick.Trigger
		ago     int64
		failed  bool
		want    bool
	}{
		{"its last turn ended on the limit", true, tick.Trigger{}, 0, false, true},
		{"the 5-hour reading fires", false, wall, 0, false, true},
		{"the weekly reading fires", false, tick.Trigger{Fired: true, Kind: "usage_7d"}, 0, false, true},
		{"another trigger fires", false, tick.Trigger{Fired: true, Kind: "context"}, 0, false, false},
		{"nothing fires", false, tick.Trigger{}, 0, false, false},
		{"a close just failed", true, wall, closeTriesBackS - 1, true, false},
		{"a close failed a while ago", true, wall, closeTriesBackS, true, true},
	} {
		if got := limitHandled(c.atLimit, c.t, c.ago, c.failed); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// A Chat agent's need is its open stream prompt alone: its hooks' wait file and Notification name the same ask again.
func TestAChatAgentNeedsAPersonWhileItsStreamPromptIsOpen(t *testing.T) {
	home, err := os.MkdirTemp("", "ny") // short: the holder's socket path is bound
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	sock := paths.ChatSocket(home, "worker")
	os.MkdirAll(filepath.Dir(sock), 0o700)
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	os.WriteFile(holder.PidFile(sock), []byte(strconv.Itoa(os.Getpid())), 0o600)
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'RUNNING', 1)"); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(home, "waiting"), 0o755)
	os.WriteFile(filepath.Join(home, "waiting", "worker.json"), []byte(`{"tool": "Bash", "command": "make", "since": 1690}`), 0o644)
	if err := hooks.Apply(d, home, "worker", "Notification", map[string]any{"notification_type": "permission_prompt"}, "n1", 1700); err != nil {
		t.Fatal(err)
	}
	needs := (&Parts{db: d, home: home, notified: true}).needsYou()
	if n := needs("worker"); n != nil {
		t.Fatalf("the hooks raised a Chat agent's card: %+v", n)
	}
	if _, err := d.Exec(`INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen)
		VALUES('worker', 'permission', 'f1', 't', '[]', '{"source":"stream","tool":"Bash","command":"make"}', 1, 1720, 1720)`); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n == nil || n.Kind != "permission" || n.Source != "stream" || n.Since != 1720 || n.Text != "Bash: make" {
		t.Fatalf("%+v", n)
	}
	_, _ = d.Exec(`UPDATE p_7031.prompt_blocks SET kind = 'question', title = 'Pick a color', detail = '{"source":"stream","tool":"AskUserQuestion"}'`)
	if n := needs("worker"); n == nil || n.Kind != "question" || n.Text != "Pick a color" {
		t.Fatalf("%+v", n)
	}
	if _, err := d.Exec("UPDATE p_7031.prompt_blocks SET gone_at = 1730"); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n != nil {
		t.Fatalf("an answered ask still needs someone: %+v", n)
	}
}

// An agent whose hl screen waits on a person's answer to capture an app needs them while the ask is open, though its session runs.
func TestACaptureAskNeedsAPersonWhileOpen(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'RUNNING', 1);
		INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen)
		VALUES('worker', 'permission', 'f1', 'Capture Safari', '[]', '{"source":"capture"}', 1, 1720, 1720)`); err != nil {
		t.Fatal(err)
	}
	needs := (&Parts{db: d, home: home}).needsYou()
	if n := needs("worker"); n == nil || n.Kind != "permission" || n.Source != "capture" || n.Since != 1720 || n.Text != "Capture Safari" {
		t.Fatalf("%+v", n)
	}
	if _, err := d.Exec("UPDATE p_7031.prompt_blocks SET gone_at = 1730"); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n != nil {
		t.Fatalf("an answered ask still needs someone: %+v", n)
	}
}

// hl screen asks in the background, so the agent can stand at a question when a person answers the capture: the question still needs them.
func TestAnAnsweredCaptureLeavesTheQuestionTheAgentWaitsOn(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'RUNNING', 1);
		INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen, gone_at, answered_at, answer_ok)
		VALUES('worker', 'permission', 'f1', 'Capture Safari', '[]', '{"source":"capture"}', 1, 1680, 1680, 1710, 1710, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "waiting"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "waiting", "worker.json"), []byte(`{"tool": "AskUserQuestion", "command": "which one", "since": 1700}`), 0o644); err != nil {
		t.Fatal(err)
	}
	needs := (&Parts{db: d, home: home}).needsYou()
	if n := needs("worker"); n == nil || n.Kind != "question" || n.Since != 1700 {
		t.Fatalf("the question went with the capture's answer: %+v", n)
	}
	if _, err := d.Exec(`UPDATE p_7031.prompt_blocks SET detail = '{"source":"hook"}'`); err != nil {
		t.Fatal(err)
	}
	if n := needs("worker"); n != nil {
		t.Fatalf("a wait whose own card was answered still needs someone: %+v", n)
	}
}
