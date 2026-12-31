//go:build fakes

package fake

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/term"
	termfake "github.com/handline/handline/go/agentctl/term/fake"
)

func TestFakeReportsSessionAndTurnsThroughHooks(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "hl")
	log := filepath.Join(dir, "hooks")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"$2\" >> \"$FAKE_HOOK_LOG\"\ncat >> \"$FAKE_HOOK_LOG\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	argv := append(Agent{}.LaunchArgv("/bin/sh", agent.LaunchArgs{}), "hello \"world\"")
	command := exec.Command(argv[0], argv[1:]...)
	command.Env = append(os.Environ(), "HANDLINE_BIN=", "HANDLINE_RUNNER_HL="+bin, "HANDLINE_FAKE_CONFIG_DIR="+dir, "BENCH_FAKE_PROOF=1", "FAKE_HOOK_LOG="+log)
	command.Stdin = strings.NewReader("next turn\n")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v", output, err)
	}
	if !strings.Contains(string(output), "fake completed: next turn") {
		t.Fatalf("completed turn missing: %s", output)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"SessionStart", "UserPromptSubmit", "Stop", "UserPromptSubmit", "Stop"}
	if len(lines) != len(want)*2 {
		t.Fatalf("hooks: %s", data)
	}
	var session string
	var turns []string
	for index, kind := range want {
		if lines[index*2] != kind {
			t.Fatalf("hooks: %s", data)
		}
		var payload struct {
			Session string `json:"session_id"`
			Prompt  string `json:"prompt"`
			Source  string `json:"source"`
			Reason  string `json:"reason"`
		}
		if err := json.Unmarshal([]byte(lines[index*2+1]), &payload); err != nil {
			t.Fatal(err)
		}
		if index == 0 {
			session = payload.Session
		}
		if session == "" || payload.Session != session {
			t.Fatalf("session: %+v", payload)
		}
		if index == 0 && payload.Source != "startup" {
			t.Fatalf("source: %+v", payload)
		}
		if index == 1 && payload.Prompt != `hello "world"` || index == 3 && payload.Prompt != "next turn" {
			t.Fatalf("prompt: %+v", payload)
		}
		if kind == "Stop" && !strings.HasPrefix(payload.Reason, "fake-") {
			t.Fatalf("stop has no turn ID: %+v", payload)
		}
		if kind == "Stop" {
			turns = append(turns, payload.Reason)
		}
	}
	files, err := filepath.Glob(filepath.Join(dir, "sessions", "*.proof.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("proof files %v: %v", files, err)
	}
	proof, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(proof)), "\n")
	if len(rows) != len(turns)+1 {
		t.Fatalf("proof: %s", proof)
	}
	for index, turn := range turns {
		var completed struct{ Kind, Turn string }
		if err := json.Unmarshal([]byte(rows[index+1]), &completed); err != nil || completed.Kind != "completed" || completed.Turn != turn {
			t.Fatalf("proof does not name stop %s: %+v %v", turn, completed, err)
		}
	}
}

func TestFakeRefusesATurnAtTheUsageWall(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "hl")
	log := filepath.Join(dir, "hooks")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"$2\" >> \"$FAKE_HOOK_LOG\"\ncat >> \"$FAKE_HOOK_LOG\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "limits.json"), []byte(`{"usedPercent":100}`), 0600); err != nil {
		t.Fatal(err)
	}
	argv := append(Agent{}.LaunchArgv("/bin/sh", agent.LaunchArgs{}), "work on the task")
	command := exec.Command(argv[0], argv[1:]...)
	command.Env = append(os.Environ(), "HANDLINE_BIN=", "HANDLINE_RUNNER_HL="+bin, "HANDLINE_FAKE_CONFIG_DIR="+dir, "BENCH_FAKE_PROOF=", "FAKE_HOOK_LOG="+log)
	output, err := command.CombinedOutput()
	if err != nil || strings.Contains(string(output), "fake reply:") || strings.Contains(string(output), "fake completed:") {
		t.Fatalf("refused turn: %s: %v", output, err)
	}
	data, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(data), "StopFailure\n") || !strings.Contains(string(data), `"error": "rate_limit"`) {
		t.Fatalf("hooks: %s: %v", data, err)
	}
	if files, err := filepath.Glob(filepath.Join(dir, "sessions", "*.proof.jsonl")); err != nil || len(files) != 0 {
		t.Fatalf("proof without bench opt-in: %v %v", files, err)
	}
}

func TestFakeAcceptsALongTerminalLine(t *testing.T) {
	probe := `import os, pty, select, signal, sys, time
pid, fd = pty.fork()
if pid == 0:
    os.execv('/bin/sh', ['/bin/sh', '-c', sys.argv[1], 'fake'])
try:
    data = b''
    deadline = time.monotonic() + 10
    sent = False
    while time.monotonic() < deadline:
        if select.select([fd], [], [], 0.2)[0]:
            data += os.read(fd, 65536)
        if not sent and b'fake> ' in data:
            os.write(fd, b'x' * 1300 + b'end-marker\n')
            sent = True
        if b'fake reply: ' + b'x' * 1300 + b'end-marker' in data:
            sys.exit(0)
    sys.exit('long terminal line was not taken')
finally:
    os.kill(pid, signal.SIGTERM)
    os.waitpid(pid, 0)
`
	command := exec.Command("python3", "-c", probe, script)
	command.Env = append(os.Environ(), "HANDLINE_BIN=", "HANDLINE_RUNNER_HL=", "HANDLINE_FAKE_CONFIG_DIR="+t.TempDir())
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", output, err)
	}
}

func TestFakeShowsTheTasksInItsLaunchContext(t *testing.T) {
	task := "T" + "42"
	args := agent.LaunchArgs{Preamble: "your open tasks:\n  " + task + " doing P2 - a task\nlast messages:\n  T999 queued P2 - not a task\n"} // local-ref-ok
	argv := Agent{}.LaunchArgv("/bin/sh", args)
	command := exec.Command(argv[0], argv[1:]...)
	command.Env = append(os.Environ(), "HANDLINE_BIN=", "HANDLINE_RUNNER_HL=", "HANDLINE_FAKE_CONFIG_DIR="+t.TempDir())
	output, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), " "+task+":doing") || strings.Contains(string(output), "T999:queued") { // local-ref-ok
		t.Fatalf("context: %s: %v", output, err)
	}
}

func TestAccountFaultState(t *testing.T) {
	dir := t.TempDir()
	account := Agent{}
	if account.CredentialModified(dir) != nil {
		t.Fatal("a new fake account has no credential timestamp")
	}
	for _, transition := range []struct {
		argv    []string
		present bool
	}{{account.LogoutArgv(), false}, {account.LoginArgv(), true}} {
		command := exec.Command(transition.argv[0], transition.argv[1:]...)
		command.Env = append(os.Environ(), "HANDLINE_FAKE_CONFIG_DIR="+dir)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v", output, err)
		}
		if present, known := account.CredentialPresent(dir); !known || present != transition.present {
			t.Fatalf("present=%v known=%v", present, known)
		}
		if got := account.CredentialModified(dir); (got != nil) != transition.present {
			t.Fatalf("credential timestamp %v after login=%v", got, transition.present)
		}
	}
	earlier := time.Now().Add(-time.Minute)
	credential := filepath.Join(dir, "credential")
	if err := os.Chtimes(credential, earlier, earlier); err != nil {
		t.Fatal(err)
	}
	before := *account.CredentialModified(dir)
	if err := os.WriteFile(filepath.Join(dir, "limits.json"), []byte(`{"usedPercent":100,"resetInMinutes":30}`), 0600); err != nil {
		t.Fatal(err)
	}
	limits, ok := account.Limits(dir)
	if !ok || len(limits.Windows) != 1 || limits.Windows[0].Pct != 100 || limits.Windows[0].Reset < time.Now().Add(29*time.Minute).Unix() {
		t.Fatalf("limits=%+v ok=%v", limits, ok)
	}
	if err := os.Remove(filepath.Join(dir, "limits.json")); err != nil {
		t.Fatal(err)
	}
	limits, ok = account.Limits(dir)
	if !ok || limits.Windows[0].Pct != 0 {
		t.Fatalf("limits=%+v ok=%v", limits, ok)
	}
	if err := os.WriteFile(filepath.Join(dir, "logged-out"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if account.CredentialModified(dir) != nil {
		t.Fatal("a logged-out account reported a credential timestamp")
	}
	argv, ok := account.WebLoginArgv()
	if !ok {
		t.Fatal("fake web login unavailable")
	}
	command := exec.Command(argv[0], argv[1:]...)
	command.Dir = dir
	command.Stdin = strings.NewReader("code\n")
	output, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "https://login.fake.invalid/authorize") {
		t.Fatalf("web login %q: %v", output, err)
	}
	if present, known := account.CredentialPresent(dir); !present || !known {
		t.Fatal("web login did not clear the logged-out state")
	}
	if after := account.CredentialModified(dir); after == nil || *after <= before {
		t.Fatalf("web login timestamp: %v", after)
	}
}

type rig struct {
	t         *testing.T
	tm        termfake.Fake
	h         string
	mu        sync.Mutex
	delivered []string
}

// newRig starts the fake CLI in a fake pane, as a launch types its line into a fresh shell.
func newRig(t *testing.T, prompt string) *rig { return newRigWith(t, prompt, agent.LaunchArgs{}) }

func newRigWith(t *testing.T, prompt string, args agent.LaunchArgs) *rig {
	a := Agent{}
	argv := append(a.LaunchArgv(a.Binary(), args), a.PromptArgv(prompt)...)
	quoted := make([]string, len(argv))
	for i, s := range argv {
		quoted[i] = "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
	}
	r := &rig{t: t, tm: termfake.Fake{Place: term.Place{Key: t.TempDir()}}}
	h, why := r.tm.CreateTerminal("exec "+strings.Join(quoted, " "), t.TempDir(), "x", "f.one")
	if h == "" {
		t.Fatal(why)
	}
	r.h = h
	t.Cleanup(func() { r.tm.CloseTerminal(h, true) })
	return r
}

func (r *rig) screen() []string { return r.tm.ReadScreen(r.h, 20).Tail }

func (r *rig) waitFor(cond func([]string) bool, what string) {
	r.t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond(r.screen()) {
			return
		}
	}
	r.t.Fatalf("%s: %q", what, r.screen())
}

func (r *rig) idle(tail []string) bool {
	return !(Screen{}).TurnOnScreen(tail) && strings.HasSuffix(tail[len(tail)-1], Prompt)
}

func (r *rig) port() *Port {
	return Agent{}.Deliver(agent.DeliverEnv{
		Where: func(string) (agent.Place, error) { return agent.Place{}, nil },
		Typeable: func(string) string {
			if (Screen{}).TurnOnScreen(r.screen()) {
				return "a turn is running"
			}
			return ""
		},
		TypeIn:      func(_, text string) error { r.tm.Send(r.h, text, true); return nil },
		OnDelivered: func(_, op string) { r.mu.Lock(); r.delivered = append(r.delivered, op); r.mu.Unlock() },
	}).(*Port)
}

func TestTheFakeTakesItsLaunchPromptAsAFirstTurnAndShowsTheTurnOnScreen(t *testing.T) {
	r := newRig(t, "work 1")
	r.waitFor(func(tail []string) bool { return (Screen{}).TurnOnScreen(tail) }, "the launch prompt runs as a turn")
	if w, known := (Screen{}).WorkingOnScreen(r.screen()); !w || !known {
		t.Fatal("working is known")
	}
	r.waitFor(r.idle, "the turn ends at the prompt")
	if !strings.Contains(strings.Join(r.screen(), "\n"), "fake reply: work 1") {
		t.Fatalf("%q", r.screen())
	}
}

func TestTheFakePortWritesNowHoldsBehindATurnAndAnswersARepeatWithTheFirstReceipt(t *testing.T) {
	r := newRig(t, "")
	r.waitFor(r.idle, "ready")
	p := r.port()
	if !p.Structured("f.one") || !p.Live("f.one") {
		t.Fatal("a structured, live session")
	}
	rc, err := p.Send("f.one", "op1", "work 1", delivery.Queue)
	if err != nil || rc.State != delivery.Sent || rc.UUID != delivery.UUIDFor("op1") {
		t.Fatalf("idle: written at once: %+v %v", rc, err)
	}
	r.waitFor(func(tail []string) bool { return (Screen{}).TurnOnScreen(tail) }, "the message is a turn")
	if again, _ := p.Send("f.one", "op1", "other", delivery.Queue); again != rc {
		t.Fatalf("a repeat writes nothing: %+v", again)
	}
	held, _ := p.Send("f.one", "op2", "second", delivery.Queue)
	if held.State != delivery.Queued {
		t.Fatalf("held behind the turn: %+v", held)
	}
	gone, _ := p.Send("f.one", "op3", "never", delivery.Queue)
	if w, ok, _ := p.Withdraw("f.one", "op3"); !ok || w.State != delivery.Withdrawn || gone.State != delivery.Queued {
		t.Fatalf("a held message is withdrawn: %+v %v", w, ok)
	}
	if _, ok, _ := p.Withdraw("f.one", "op1"); ok {
		t.Fatal("a written message is not withdrawn")
	}
	now, _ := p.Send("f.one", "op4", "joins", delivery.Now)
	if now.State != delivery.Sent {
		t.Fatalf("now joins the running turn: %+v", now)
	}
	r.waitFor(func(tail []string) bool { return strings.Contains(strings.Join(tail, "\n"), "fake reply: second") }, "the held one is written when the turn ends")
	if s := strings.Join(r.screen(), "\n"); strings.Contains(s, "never") {
		t.Fatalf("the withdrawn one never reached the CLI: %q", s)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.Join(r.delivered, ",") != "op1,op4,op2" {
		t.Fatalf("delivered %v", r.delivered)
	}
}

func TestPromoteWritesAHeldMessageNow(t *testing.T) {
	r := newRig(t, "work 2")
	r.waitFor(func(tail []string) bool { return (Screen{}).TurnOnScreen(tail) }, "a turn")
	p := r.port()
	if rc, _ := p.Send("f.one", "op", "pushed", delivery.Queue); rc.State != delivery.Queued {
		t.Fatalf("%+v", rc)
	}
	if rc, err := p.Promote("f.one", "op"); err != nil || rc.State != delivery.Sent {
		t.Fatalf("%+v %v", rc, err)
	}
	if rc, _ := p.Promote("f.one", "op"); rc.State != delivery.Sent {
		t.Fatalf("promoting a written one answers its receipt: %+v", rc)
	}
	if _, ok := agent.Lookup(Vendor); !ok {
		t.Fatal("the fake registers its account facts")
	}
}

func TestAShTurnRunsTheCommandInTheSessionAndGoesBackToIdle(t *testing.T) {
	r := newRig(t, "")
	r.waitFor(r.idle, "the fake starts at the prompt")
	if _, err := r.port().Send("f.one", "op1", "sh echo hi; exit 3", delivery.Now); err != nil {
		t.Fatal(err)
	}
	r.waitFor(func(tail []string) bool {
		return strings.Contains(strings.Join(tail, "\n"), "fake reply: sh echo hi") && r.idle(tail)
	}, "the sh turn ends at the prompt")
	out := strings.Join(r.screen(), "\n")
	if !strings.Contains(out, "\nhi\nfake exit: 3\n") {
		t.Fatalf("the output and exit code sit between the working and reply lines: %q", out)
	}
}

// The fake runs no sandbox, but it keeps the folders its launch hid, one per line, so a run can see the wall was handed over.
func TestTheFakeKeepsTheFoldersItsLaunchHid(t *testing.T) {
	r := newRigWith(t, "sh printf 'DENY[%s]' \"$HANDLINE_FAKE_DENY_READ\"", agent.LaunchArgs{Hide: []string{"/a/people/p1", "/b/it's"}})
	r.waitFor(r.idle, "the turn ends at the prompt")
	if got := strings.Join(r.screen(), ""); !strings.Contains(got, "DENY[/a/people/p1") || !strings.Contains(got, "/b/it's]") {
		t.Fatalf("%q", r.screen())
	}
}

// The fake's screen reads as having no background work once it shows a prompt, and as unreadable while it shows nothing.
func TestTheFakeScreenHasNoBackgroundWork(t *testing.T) {
	if running, known := (Screen{}).ScreenBackground([]string{"fake reply: x", Prompt}); running != "" || !known {
		t.Fatalf("%q %v", running, known)
	}
	if _, known := (Screen{}).ScreenBackground(nil); known {
		t.Fatal("an empty screen is not read")
	}
}

func TestFakeResumesTheSessionAndAnswersTheRefusedPrompt(t *testing.T) {
	dir := t.TempDir()
	run := func(extra ...string) string {
		argv := append(Agent{}.LaunchArgv("/bin/sh", agent.LaunchArgs{}), extra...)
		command := exec.Command(argv[0], argv[1:]...)
		command.Env = append(os.Environ(), "HANDLINE_BIN=", "HANDLINE_RUNNER_HL=", "HANDLINE_FAKE_CONFIG_DIR="+dir, "BENCH_FAKE_PROOF=1")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v", output, err)
		}
		return string(output)
	}
	limits := filepath.Join(dir, "limits.json")
	if err := os.WriteFile(limits, []byte(`{"usedPercent":100}`), 0600); err != nil {
		t.Fatal(err)
	}
	first := run("work on the task")
	if strings.Contains(first, "fake reply:") {
		t.Fatalf("refused turn answered: %s", first)
	}
	session := ""
	for _, line := range strings.Split(first, "\n") {
		session = strings.TrimPrefix(line, "fake session: ")
		if session != line {
			break
		}
	}
	if session == "" {
		t.Fatalf("no session: %s", first)
	}
	if err := os.Remove(limits); err != nil {
		t.Fatal(err)
	}
	out := run("--resume", session)
	for _, want := range []string{"fake session: " + session, "fake reply: work on the task", "fake completed: work on the task"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q: %s", want, out)
		}
	}
	proofs, err := filepath.Glob(filepath.Join(dir, "sessions", "*.proof.jsonl"))
	if err != nil || len(proofs) != 2 {
		t.Fatalf("proof files %v: %v", proofs, err)
	}
	wantHash := fmt.Sprintf("%x", sha256.Sum256([]byte("work on the task")))
	completed := 0
	for _, file := range proofs {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "work on the task") {
			t.Fatalf("proof contains prompt text: %s", data)
		}
		rows := strings.Split(strings.TrimSpace(string(data)), "\n")
		var start struct {
			Kind, Session string
			At            int64
		}
		if err := json.Unmarshal([]byte(rows[0]), &start); err != nil || start.Kind != "start" || start.Session != session || start.At == 0 {
			t.Fatalf("start proof %s: %+v %v", data, start, err)
		}
		for _, row := range rows[1:] {
			var receipt struct {
				Kind, Turn string
				Lines      []string
			}
			if err := json.Unmarshal([]byte(row), &receipt); err != nil {
				t.Fatal(err)
			}
			if receipt.Kind == "completed" && strings.HasPrefix(receipt.Turn, "fake-") && slices.Contains(receipt.Lines, wantHash) {
				completed++
			}
		}
	}
	if completed != 1 {
		t.Fatalf("completed proof count %d", completed)
	}
	if out := run("--resume", session); strings.Contains(out, "fake reply:") {
		t.Fatalf("answered prompt replayed again: %s", out)
	}
}

func TestFakeProofMarksWrappedWordsExactly(t *testing.T) {
	dir := t.TempDir()
	argv := append(Agent{}.LaunchArgv("/bin/sh", agent.LaunchArgs{}), "msg from someone: wallwait30")
	command := exec.Command(argv[0], argv[1:]...)
	command.Env = append(os.Environ(), "HANDLINE_BIN=", "HANDLINE_RUNNER_HL=", "HANDLINE_FAKE_CONFIG_DIR="+dir, "BENCH_FAKE_PROOF=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", output, err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "sessions", "*.proof.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("proof files %v: %v", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("proof: %s", data)
	}
	var completed struct{ Lines []string }
	if err := json.Unmarshal([]byte(lines[1]), &completed); err != nil {
		t.Fatal(err)
	}
	long := fmt.Sprintf("%x", sha256.Sum256([]byte("wallwait30")))
	short := fmt.Sprintf("%x", sha256.Sum256([]byte("wallwait3")))
	if !slices.Contains(completed.Lines, long) || slices.Contains(completed.Lines, short) {
		t.Fatalf("wrong tokens: %+v", completed.Lines)
	}
}
