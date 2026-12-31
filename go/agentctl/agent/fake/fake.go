//go:build fakes

// Package fake is the agent CLI of the fakes build (vendor "fake"): a scripted sh session that does only what agent.Agent and agent.Port
// ask, so the conformance run can play the fixtures that need an agent without Claude Code. A message is a turn: the screen says
// "fake working: <text>" until the reply, then shows the prompt again. "work <n>" keeps the turn running n seconds.
// "sh <command>" runs the command with sh in the session (its cwd and env, so hl acts as that agent) and the turn stays busy until
// it ends; its output and "fake exit: <code>" are printed between the working and reply lines.
package fake

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/term"
)

// Vendor is the vendor an agent's row names to run on the fake.
const Vendor = "fake"

// Prompt is the line the fake shows when no turn runs; Working starts the line of a turn in progress.
const (
	Prompt  = "fake> "
	Working = "fake working: "
)

// script is the fake CLI. $1 is the launch prompt, which it takes as a first message. It keeps a session record, as Claude Code does,
// in the config dir's sessions folder: the daemon takes a terminal agent's session to run only from that file (its directory, a live
// process, and the status idle or busy around a turn). "--resume <session>" before the prompt keeps that session's id; a message the usage wall
// refused is kept in the session's pending folder and answered first when the session is resumed.
const script = `if [ -t 0 ]; then saved_tty=$(stty -g); stty -icanon min 1 time 0; trap 'stty "$saved_tty"' EXIT; fi
d="${HANDLINE_FAKE_CONFIG_DIR:-.}/sessions"; mkdir -p "$d"
s="fake-$$"; [ "$1" = "--resume" ] && [ -n "$2" ] && { s="$2"; shift 2; }
t="$d/$$.jsonl"; : > "$t"; proof=""; q="$d/$s.pending"; mkdir -p "$q"
if [ "${BENCH_FAKE_PROOF:-}" = 1 ]; then proof="$d/$$.proof.jsonl"; : > "$proof"; python3 -c 'import json,sys,time; print(json.dumps(dict(kind="start", session=sys.argv[1], at=time.time_ns()//1000000, tasks=sys.argv[2].split())))' "$s" "$HANDLINE_FAKE_TASKS" >> "$proof"; fi
hook() { bin="${HANDLINE_RUNNER_HL:-$HANDLINE_BIN}"; [ -n "$bin" ] || return 0; python3 -c 'import json,sys; p=dict(session_id=sys.argv[1], transcript_path=sys.argv[2], prompt=sys.argv[3]); p.update(source="startup") if sys.argv[4] == "SessionStart" else None; p.update(error="rate_limit") if sys.argv[4] == "StopFailure" else None; p.update(reason=sys.argv[5]) if sys.argv[4] == "Stop" and sys.argv[5] else None; print(json.dumps(p))' "$s" "$t" "$2" "$1" "$3" | "$bin" hook "$1" >/dev/null; }
rec() { printf '{"cwd":"%s","sessionId":"%s","status":"%s","updatedAt":%s000}' "$PWD" "$s" "$1" "$(date +%s)" > "$d/$$.json.tmp" && mv "$d/$$.json.tmp" "$d/$$.json"; }
turn() { rec busy; hook UserPromptSubmit "$1"; if python3 -c 'import json,sys; sys.exit(0 if json.load(open(sys.argv[1])).get("usedPercent", 0) >= 100 else 1)' "${HANDLINE_FAKE_CONFIG_DIR:-.}/limits.json" 2>/dev/null; then printf '%s' "$1" > "$q/$(python3 -c 'import time; print(time.time_ns())')"; printf 'fake limit reached\n'; rec idle; hook StopFailure ""; return; fi; printf 'fake working: %s\n' "$1"; case "$1" in "work "*) sleep "${1#work }";; "sh "*) out=$(sh -c "${1#sh }" 2>&1 </dev/null); rc=$?; printf '%s\nfake exit: %s\n' "$out" "$rc";; esac; printf 'fake reply: %s\n' "$1"; rec idle; turn_id=""; [ -n "$proof" ] && turn_id="fake-$(python3 -c 'import uuid; print(uuid.uuid4().hex)')"; if hook Stop "" "$turn_id"; then if [ -n "$proof" ]; then python3 -c 'import hashlib,json,re,sys; words=sys.argv[2].splitlines()+re.findall(r"[A-Za-z0-9_]+", sys.argv[2]); print(json.dumps(dict(kind="completed", turn=sys.argv[1], lines=sorted(set(hashlib.sha256(word.encode()).hexdigest() for word in words)))))' "$turn_id" "$1" >> "$proof" || return; fi; printf 'fake completed: %s\n' "$1"; fi; }
rec idle
hook SessionStart ""
printf 'fake session: %s\n' "$s"
printf 'fake context: %s %s %s\n' "$s" "$(python3 -c 'import time; print(time.time_ns() // 1000000)')" "$HANDLINE_FAKE_TASKS"
for f in "$q"/*; do [ -f "$f" ] || continue; p=$(cat "$f"); rm -f "$f"; printf 'fake resumed: %s\n' "$p"; turn "$p"; done
[ -n "$1" ] && { printf 'fake launch: %s\n' "$1"; turn "$1"; }
printf 'fake> '
while IFS= read -r line; do turn "$line"; printf 'fake> '; done`

type Agent struct{}

func init() {
	agent.Register(Agent{})
	agent.RegisterAgent(Vendor, func(agent.Host) agent.Agent { return Agent{} })
}

var _ agent.Agent = Agent{}

func (Agent) Name() string          { return Vendor }
func (Agent) ConfigDirName() string { return ".fake" }
func (Agent) ConfigDirEnv() string  { return "HANDLINE_FAKE_CONFIG_DIR" }
func (Agent) LoginArgv() []string {
	return []string{"sh", "-c", `rm -f "$HANDLINE_FAKE_CONFIG_DIR/logged-out" && : > "$HANDLINE_FAKE_CONFIG_DIR/credential"`}
}
func (Agent) LogoutArgv() []string {
	return []string{"sh", "-c", `mkdir -p "$HANDLINE_FAKE_CONFIG_DIR" && touch "$HANDLINE_FAKE_CONFIG_DIR/logged-out"`}
}
func (Agent) WebLoginArgv() ([]string, bool) {
	return []string{"/bin/sh", "-c", `printf 'https://login.fake.invalid/authorize\n'; read code; [ -n "$code" ] && rm -f logged-out && : > credential`}, true
}
func (Agent) CredentialPresent(dir string) (bool, bool) {
	_, err := os.Stat(filepath.Join(dir, "logged-out"))
	return os.IsNotExist(err), err == nil || os.IsNotExist(err)
}
func (account Agent) CredentialModified(dir string) *float64 {
	if present, known := account.CredentialPresent(dir); !known || !present {
		return nil
	}
	info, err := os.Stat(filepath.Join(dir, "credential"))
	if err != nil {
		return nil
	}
	stamp := float64(info.ModTime().UnixNano()) / float64(time.Second)
	return &stamp
}
func (Agent) IsResume([]string) bool             { return false }
func (Agent) ResumeArgv(session string) []string { return []string{"--resume", session} }
func (Agent) ResumeFile(string, string) string   { return "" }

// Limits is the fake account's own figures, written as it goes: a fresh window nothing of which is used. It makes the vendor metered, so
// an account of it takes any agent and a person's seat gets one.
func (Agent) Limits(dir string) (agent.Limits, bool) {
	now := time.Now()
	window := agent.LimitWindow{Minutes: 300, Reset: now.Add(5 * time.Hour).Unix()}
	data, err := os.ReadFile(filepath.Join(dir, "limits.json"))
	if err == nil {
		var state struct {
			UsedPercent    float64 `json:"usedPercent"`
			ResetInMinutes int     `json:"resetInMinutes"`
		}
		if json.Unmarshal(data, &state) != nil {
			return agent.Limits{}, false
		}
		window.Pct = state.UsedPercent
		window.Reset = now.Add(time.Duration(state.ResetInMinutes) * time.Minute).Unix()
	} else if !os.IsNotExist(err) {
		return agent.Limits{}, false
	}
	return agent.Limits{At: now.Unix(), Windows: []agent.LimitWindow{window}}, true
}

func (Agent) Binary() string                                  { return "/bin/sh" }
func (Agent) Screen() term.Driver                             { return Screen{} }
func (Agent) Hooks() agent.Hooks                              { return nil }
func (Agent) AutoModeArgv() []string                          { return nil }
func (Agent) PermissionModeArgv(string) []string              { return nil }
func (Agent) LaunchEnv(agent.LaunchEnvArgs) map[string]string { return map[string]string{} }
func (Agent) PromptArgv(prompt string) []string               { return []string{prompt} }
func (Agent) TranscriptDir(string, string) (string, bool)     { return "", false }

// LaunchArgv runs the script; what follows it (PromptArgv) is its $1.
// It runs no sandbox: the folders its session may not read are only kept in $HANDLINE_FAKE_DENY_READ, one per line, so a conformance
// run can tell whether the launch handed the wall over.
func (Agent) LaunchArgv(exe string, args agent.LaunchArgs) []string {
	deny := "'" + strings.ReplaceAll(strings.Join(args.Hide, "\n"), "'", `'"'"'`) + "'"
	tasks := "'" + strings.Join(contextTasks(args.Preamble), " ") + "'"
	return []string{exe, "-c", "export HANDLINE_FAKE_DENY_READ=" + deny + " HANDLINE_FAKE_TASKS=" + tasks + "\n" + script, Vendor}
}

var taskInContext = regexp.MustCompile(`^  (T[0-9]+) (doing|queued|draft) `)

func contextTasks(preamble string) []string {
	var tasks []string
	section := false
	for _, line := range strings.Split(preamble, "\n") {
		if line == "your open tasks:" {
			section = true
			continue
		}
		if section && !strings.HasPrefix(line, "  ") {
			break
		}
		if section {
			if match := taskInContext.FindStringSubmatch(line); match != nil {
				tasks = append(tasks, match[1]+":"+match[2])
			}
		}
	}
	return tasks
}

// Screen is the fake's wording: a turn is a last line that starts with Working, and nothing on it is a dialog or a question.
type Screen struct{ term.Blind }

func (Screen) Name() string { return Vendor }

func (Screen) WorkingOnScreen(tail []string) (bool, bool) {
	for i := len(tail) - 1; i >= 0; i-- {
		// a pipe echoes no newline after the typed line, so a turn starts on the prompt's line
		if l := strings.TrimPrefix(strings.TrimRight(tail[i], " "), Prompt); l != "" {
			return strings.HasPrefix(l, Working), true
		}
	}
	return false, false
}

// ScreenBackground: the fake runs no work behind its prompt, and says so once its screen shows anything.
func (Screen) ScreenBackground(tail []string) (string, bool) {
	_, known := Screen{}.WorkingOnScreen(tail)
	return "", known
}

func (s Screen) TurnOnScreen(tail []string) bool { w, _ := s.WorkingOnScreen(tail); return w }

// Deliver types a message into the fake's terminal (it has no inbox) and settles it at once: the fake reads every line it is typed,
// so a write is a delivery. A message sent with Queue while a turn runs is held, and written when the turn ends or it is promoted.
func (Agent) Deliver(env agent.DeliverEnv) agent.Port {
	return &Port{env: env, receipts: map[string]delivery.Receipt{}, held: map[string]string{}, poll: 100 * time.Millisecond}
}

type Port struct {
	env      agent.DeliverEnv
	poll     time.Duration
	mu       sync.Mutex
	receipts map[string]delivery.Receipt // agent+"\x00"+op
	held     map[string]string           // agent+"\x00"+op -> text
}

func key(agent, op string) string { return agent + "\x00" + op }

func (*Port) Structured(string) bool { return true }

func (p *Port) Live(a string) bool {
	if p.env.Where == nil {
		return false
	}
	_, err := p.env.Where(a)
	return err == nil
}

// busy is whether a turn runs now: the terminal is not typeable while one does.
func (p *Port) busy(a string) bool { return p.env.Typeable != nil && p.env.Typeable(a) != "" }

func (p *Port) Send(a, op, text string, d delivery.Delivery) (delivery.Receipt, error) {
	p.mu.Lock()
	if r, ok := p.receipts[key(a, op)]; ok {
		p.mu.Unlock()
		return r, nil
	}
	if d != delivery.Now && p.busy(a) {
		r := delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Queued}
		p.receipts[key(a, op)], p.held[key(a, op)] = r, text
		p.mu.Unlock()
		go p.writeWhenIdle(a, op)
		return r, nil
	}
	p.mu.Unlock()
	return p.write(a, op, text)
}

func (p *Port) write(a, op, text string) (delivery.Receipt, error) {
	if err := p.env.TypeIn(a, text); err != nil {
		return delivery.Receipt{}, err
	}
	r := delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Sent}
	p.mu.Lock()
	p.receipts[key(a, op)] = r
	delete(p.held, key(a, op))
	p.mu.Unlock()
	if p.env.OnDelivered != nil {
		p.env.OnDelivered(a, op)
	}
	return r, nil
}

func (p *Port) writeWhenIdle(a, op string) {
	for {
		time.Sleep(p.poll)
		p.mu.Lock()
		text, ok := p.held[key(a, op)]
		p.mu.Unlock()
		if !ok {
			return // withdrawn or promoted
		}
		if !p.busy(a) {
			if _, err := p.write(a, op, text); err != nil && p.env.OnFailed != nil {
				p.env.OnFailed(a, op, err.Error(), false)
			}
			return
		}
	}
}

func (p *Port) Withdraw(a, op string) (delivery.Receipt, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, known := p.receipts[key(a, op)]
	if _, held := p.held[key(a, op)]; held || known && r.State == delivery.Withdrawn {
		r = delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Withdrawn}
		p.receipts[key(a, op)] = r
		delete(p.held, key(a, op))
		return r, true, nil
	}
	return r, false, nil
}

func (p *Port) Promote(a, op string) (delivery.Receipt, error) {
	p.mu.Lock()
	text, held := p.held[key(a, op)]
	r := p.receipts[key(a, op)]
	p.mu.Unlock()
	if !held {
		return r, nil
	}
	return p.write(a, op, text)
}
