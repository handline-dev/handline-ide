package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// hookRig is a rig with a migrated database, the Go hook switched on unless off, and the test process as the founder.
func hookRig(t *testing.T, on bool) *rig {
	r := newRig(t)
	t.Setenv("HANDLINE_TEST_ROOT", r.root)
	t.Setenv("HANDLINE_AGENT", "")
	d, err := storetest.OpenAt(t, paths.DBFile(r.home))
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if on {
		if err := protected.New(r.home).Put("switches", "go_hook", "on"); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func preToolUse(tool string, input map[string]any) string {
	b, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "session_id": "s", "tool_name": tool, "tool_input": input})
	return string(b)
}

func TestHookDeniesInTheHookFormat(t *testing.T) {
	r := hookRig(t, true)
	out, errs, code := r.runIn(preToolUse("Bash", map[string]any{"command": "hl say worker \"`whoami`\""}), asAgent, "hook", "PreToolUse")
	want := `{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": ` +
		`"Refused: nothing in this command ran, including any heredoc or file write in it.`
	if code != 0 || errs != "" || !strings.HasPrefix(out, want) || !strings.HasSuffix(out, "\"}}\n") {
		t.Fatalf("exit %d, err %q\n got  %s\n want %s...", code, errs, out, want)
	}
}

func TestCodexHookRefusesDeniedTools(t *testing.T) {
	const hooksEnabled = true
	r := hookRig(t, hooksEnabled)
	env := (codex.Driver{}).LaunchEnv(agent.LaunchEnvArgs{Disallowed: []string{"Bash", "Write", "mcp__example__write", "Bash(foo,mcp__example__read,bar)"}})
	sessionEnv := append(slices.Clone(asAgent), codex.DeniedToolsEnv+"="+env[codex.DeniedToolsEnv])
	for tool, denied := range map[string]bool{"Bash": true, "apply_patch": true, "mcp__example__write": true, "mcp__example__read": false} {
		out, errs, code := r.runIn(preToolUse(tool, map[string]any{"command": "ls"}), sessionEnv, "hook", "PreToolUse")
		if code != 0 || errs != "" || strings.Contains(out, `"permissionDecision": "deny"`) != denied {
			t.Errorf("%s: exit %d, stderr %q, stdout %q", tool, code, errs, out)
		}
	}
}

// A command a shared run covers, started outside hl use, is refused naming the hl use line; with no run, or through hl use, it is not.
func TestHookRefusesACommandASharedRunCovers(t *testing.T) {
	r := hookRig(t, true)
	r.daemon(nil)
	in := preToolUse("Bash", map[string]any{"command": "npx playwright test"})
	if out, _, _ := r.runIn(in, asAgent, "hook", "PreToolUse"); strings.TrimSpace(out) != "{}" {
		t.Fatalf("no run: %q", out)
	}
	r.daemon(map[string]string{"run.list": `{"runs": [{"kind": "mac:shots", "name": "shots", "cmds": ["@browser"], "at_once": 1, ` +
		`"set_by": "a2", "why": "one browser"}], "presets": []}`})
	if out, _, _ := r.runIn(in, asAgent, "hook", "PreToolUse"); !strings.Contains(out, `"permissionDecision": "deny"`) || !strings.Contains(out, "hl use shots -- npx playwright test") {
		t.Fatalf("covered: %q", out)
	}
	through := preToolUse("Bash", map[string]any{"command": "hl use shots -- npx playwright test"})
	if out, _, _ := r.runIn(through, asAgent, "hook", "PreToolUse"); strings.TrimSpace(out) != "{}" {
		t.Fatalf("through hl use: %q", out)
	}
}

// A Bash call let through whose command names hl use tells the daemon its tool call id and command, and its end that it ended unless
// it runs in the background; another call tells nothing.
func TestHookTellsAnHlUseCall(t *testing.T) {
	const goHook, waits, background = true, false, true
	r := hookRig(t, goHook)
	calls := r.daemon(nil)
	hook := func(event, use, command string, inBackground bool) {
		b, _ := json.Marshal(map[string]any{"hook_event_name": event, "session_id": "s", "tool_name": "Bash", "tool_use_id": use,
			"tool_input": map[string]any{"command": command, "run_in_background": inBackground}})
		if out, _, _ := r.runIn(string(b), asAgent, "hook", event); strings.TrimSpace(out) != "{}" {
			t.Fatalf("%s %s: %q", event, command, out)
		}
	}
	hook("PreToolUse", "u0", "ls", waits)
	hook("PreToolUse", "u1", "hl use heavy -- go test ./a/...", waits)
	hook("PostToolUse", "u1", "hl use heavy -- go test ./a/...", waits)
	hook("PostToolUse", "u2", "hl use heavy -- go test ./b/...", background)
	var told []string
	for _, m := range calls() {
		if m["method"] == "lease.call" {
			p := m["params"].(map[string]any)
			told = append(told, fmt.Sprint(p["use"], " ", p["command"], " ", p["ended"]))
		}
	}
	if want := []string{"u1 hl use heavy -- go test ./a/... <nil>", "u1 <nil> true"}; !slices.Equal(told, want) {
		t.Fatalf("told %q", told)
	}
}

// While the policy shares heavy runs, a command the workspace learned heavy is steered to hl use heavy as a test run is.
func TestHookSteersACommandLearnedHeavy(t *testing.T) {
	const on = true
	r := hookRig(t, on)
	r.daemon(map[string]string{"run.list": `{"runs": [], "presets": [], "share_heavy": true, "heavy_commands": ["gen.py"]}`})
	in := preToolUse("Bash", map[string]any{"command": "python3 tools/gen.py --n 4"})
	if out, _, _ := r.runIn(in, asAgent, "hook", "PreToolUse"); !strings.Contains(out, "hl use heavy -- python3 tools/gen.py --n 4") {
		t.Fatalf("learned: %q", out)
	}
	r.daemon(map[string]string{"run.list": `{"runs": [], "presets": [], "share_heavy": false, "heavy_commands": []}`})
	if out, _, _ := r.runIn(in, asAgent, "hook", "PreToolUse"); strings.TrimSpace(out) != "{}" {
		t.Fatalf("not sharing: %q", out)
	}
}

func TestHookLetsThroughWithEmptyJSON(t *testing.T) {
	r := hookRig(t, true)
	for name, c := range map[string]struct {
		env   []string
		stdin string
	}{
		"a safe command":   {asAgent, preToolUse("Bash", map[string]any{"command": "ls"})},
		"no agent":         {nil, preToolUse("Write", map[string]any{"file_path": "/nowhere/f.py"})},
		"not JSON":         {asAgent, "{nope"},
		"nothing on stdin": {asAgent, ""},
	} {
		if out, errs, code := r.runIn(c.stdin, c.env, "hook", "PreToolUse"); code != 0 || errs != "" || out != "{}\n" {
			t.Errorf("%s: exit %d, out %q, err %q", name, code, out, errs)
		}
	}
}

// Every hook event is answered by hl itself, with exit 0, whatever the switch says.
func TestHookHandlesEveryEvent(t *testing.T) {
	r := hookRig(t, false)
	r.daemon(nil)
	for _, args := range [][]string{{"hook", "PreToolUse"}, {"hook", "Stop"}, {"hook", "commit"}, {"hook", "Notification"},
		{"hook", "TeammateIdle"}, {"hook", "PreToolUse", "x"}, {"hook"}} {
		if out, _, code := r.runIn("{}", asAgent, args...); code != 0 {
			t.Errorf("%v: %q %d", args, out, code)
		}
	}
	// The event the payload names wins over the argument.
	guarded := preToolUse("Bash", map[string]any{"command": "hl say worker \"`whoami`\""})
	if out, _, _ := r.runIn(guarded, asAgent, "hook", "PostToolUse"); !strings.Contains(out, `"permissionDecision": "deny"`) {
		t.Errorf("the payload's PreToolUse was not guarded: %q", out)
	}
}

// A Stop is never refused, a current task with no recorded wait included: it is recorded and let through.
func TestAStopIsLetThroughAndRecorded(t *testing.T) {
	r := hookRig(t, false)
	calls := r.daemon(nil)
	d, err := storetest.OpenAt(t, paths.DBFile(r.home))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, q := range []sqltext.SQL{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'job', 'a.one', 'human', 1)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a.one', 'RUNNING', 1, 7)",
	} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if out, _, _ := r.runIn(`{"hook_event_name": "Stop", "session_id": "s1"}`, asAgent, "hook", "Stop"); out != "{}\n" {
		t.Fatalf("refused: %q", out)
	}
	recorded := 0
	for _, c := range calls() {
		if c["method"] == "hook.record" {
			recorded++
		}
	}
	if recorded != 1 {
		t.Fatalf("the stop is recorded: %d", recorded)
	}
}

// codex's Esc fires Interrupt: it is recorded as the Stop that ends a turn.
func TestAnInterruptIsRecordedAsAStop(t *testing.T) {
	r := hookRig(t, false)
	calls := r.daemon(nil)
	if out, _, _ := r.runIn(`{"hook_event_name": "Interrupt", "session_id": "s1"}`, asAgent, "hook", "Interrupt"); out != "{}\n" {
		t.Fatalf("%q", out)
	}
	var kinds []any
	for _, c := range calls() {
		if c["method"] == "hook.record" {
			kinds = append(kinds, c["params"].(map[string]any)["kind"])
		}
	}
	if len(kinds) != 1 || kinds[0] != "Stop" {
		t.Fatalf("%v", kinds)
	}
}

func TestNotificationReachesTheDaemon(t *testing.T) {
	r := hookRig(t, false)
	calls := r.daemon(nil)
	note := `{"hook_event_name": "Notification", "session_id": "s1", "notification_type": "permission_prompt", "message": "Claude needs your permission"}`
	if out, _, code := r.runIn(note, asAgent, "hook", "Notification"); code != 0 || out != "{}\n" {
		t.Fatalf("%q %d", out, code)
	}
	got := calls()
	if len(got) != 1 || got[0]["method"] != "hook.record" {
		t.Fatalf("calls %v", got)
	}
	if p := got[0]["params"].(map[string]any); p["kind"] != "Notification" || p["data"].(map[string]any)["notification_type"] != "permission_prompt" {
		t.Fatalf("params %v", p)
	}
}

func postToolUse(event, tool string, input map[string]any, more map[string]any) string {
	m := map[string]any{"hook_event_name": event, "session_id": "s", "tool_name": tool, "tool_input": input}
	for k, v := range more {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestPostToolUseRecordsClearsItsWaitAndNotesWhatItUsed(t *testing.T) {
	r := hookRig(t, true)
	calls := r.daemon(nil)
	wait := filepath.Join(r.home, "waiting", "a.one.json")
	if err := os.MkdirAll(filepath.Dir(wait), 0o755); err != nil {
		t.Fatal(err)
	}
	mem := filepath.Join(paths.AgentDir(r.home, "a.one"), "memory")
	if err := os.MkdirAll(mem, 0o755); err != nil {
		t.Fatal(err)
	}
	// Another tool finishing is not an answer to the prompt the Bash call raised; that call finishing is.
	held := `{"tool": "Bash", "command": "make", "since": 5}`
	if err := os.WriteFile(wait, []byte(held), 0o644); err != nil {
		t.Fatal(err)
	}
	read := postToolUse("PostToolUse", "Read", map[string]any{"file_path": filepath.Join(mem, "topic.md")}, nil)
	if out, errs, code := r.runIn(read, asAgent, "hook", "PostToolUse"); code != 0 || errs != "" || out != "{}\n" {
		t.Fatalf("read: %q %q %d", out, errs, code)
	}
	if _, err := os.Stat(wait); err != nil {
		t.Fatal("another tool's call took the wait away")
	}
	use, err := os.ReadFile(filepath.Join(paths.AgentDir(r.home, "a.one"), "memory-use.json"))
	if err != nil || !regexp.MustCompile(`^\{\n "topic\.md": \d+\n\}\n$`).Match(use) {
		t.Fatalf("memory use %q %v", use, err)
	}
	bg := postToolUse("PostToolUse", "Bash", map[string]any{"command": "make", "run_in_background": true},
		map[string]any{"tool_response": "Command running in background with ID: b7x. Output is being written to: /tmp/s/tasks/b7x.output", "tool_use_id": "tu1"})
	if out, _, code := r.runIn(bg, asAgent, "hook", "PostToolUse"); code != 0 || out != "{}\n" {
		t.Fatalf("bg: %q %d", out, code)
	}
	if _, err := os.Stat(wait); err == nil {
		t.Fatal("the call that raised the wait finished and it stayed")
	}
	got := calls()
	if len(got) != 2 || got[0]["method"] != "hook.record" {
		t.Fatalf("calls %v", got)
	}
	p := got[1]["params"].(map[string]any)
	if p["agent"] != "a.one" || p["kind"] != "PostToolUse" || p["request_id"] == "" || p["data"].(map[string]any)["tool_use_id"] != "tu1" {
		t.Fatalf("params %v", p)
	}
}

func TestPostToolUseSpoolsWhenTheDaemonDoesNotAnswer(t *testing.T) {
	r := hookRig(t, true)
	in := postToolUse("PostToolUseFailure", "Read", map[string]any{"file_path": "/x"}, nil)
	if out, _, code := r.runIn(in, asAgent, "hook", "PostToolUseFailure"); code != 0 || out != "{}\n" {
		t.Fatalf("%q %d", out, code)
	}
	b, err := os.ReadFile(filepath.Join(r.home, "hook-spool.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var line map[string]any
	if json.Unmarshal(b, &line) != nil || line["agent"] != "a.one" || line["kind"] != "PostToolUseFailure" || line["request_id"] == "" ||
		line["data"].(map[string]any)["tool_name"] != "Read" || !strings.HasSuffix(string(b), "}\n") {
		t.Fatalf("spooled %q", b)
	}
}

// The PermissionRequest hook is recorded, then returns the founder's answer from permission.ask as the hook's decision; with no answer it
// returns nothing, and the agent's own dialog shows. A call whose connection breaks before a reply (a daemon restart) asks the same
// question again, so its card comes back; an answer, the hour running out or a refusal asks nothing more.
func TestThePermissionHookReturnsTheFoundersAnswer(t *testing.T) {
	ask := `{"hook_event_name": "PermissionRequest", "session_id": "s", "tool_name": "Bash", "tool_input": {"command": "rm -rf node_modules"}}`
	allow := `{"hookSpecificOutput": {"decision": {"behavior": "allow"}, "hookEventName": "PermissionRequest"}}`
	for _, c := range []struct {
		result, want string
		asks         int
	}{
		{`{"behavior": "allow"}`, allow, 1},
		{`{"behavior": "deny", "message": "The founder said no: use the script"}`,
			`{"hookSpecificOutput": {"decision": {"behavior": "deny", "message": "The founder said no: use the script"}, "hookEventName": "PermissionRequest"}}`, 1},
		{`{"behavior": null}`, `{}`, 1},
		{`error:down`, `{}`, 1},
		{`drop then {"behavior": "allow"}`, allow, 2},
		{`drop then {"behavior": null}`, `{}`, 2},
	} {
		r := hookRig(t, false)
		calls := r.daemon(map[string]string{"permission.ask": c.result})
		out, _, code := r.runIn(ask, asAgent, "hook", "PermissionRequest")
		if code != 0 || out != c.want+"\n" {
			t.Errorf("%s: exit %d\n got  %q\n want %q", c.result, code, out, c.want)
		}
		var methods []string
		asks := 0
		key := ""
		for _, m := range calls() {
			methods = append(methods, m["method"].(string))
			if m["method"] == "permission.ask" {
				asks++
				p := m["params"].(map[string]any)
				k, _ := p["ask"].(string)
				if k == "" || key != "" && k != key { // one key for every try
					t.Errorf("%s: asked with key %q, the try before with %q", c.result, k, key)
				}
				key = k
				if p["tool"] != "Bash" || p["input"].(map[string]any)["command"] != "rm -rf node_modules" {
					t.Errorf("asked with %v", p)
				}
			}
		}
		if !strings.Contains(strings.Join(methods, " "), "hook.record") || asks != c.asks {
			t.Errorf("%s: asked %d times, want %d: calls %v", c.result, asks, c.asks, methods)
		}
	}
}

// An Always allow's rule comes back as a session rule the running session applies.
func TestAnAlwaysAllowAppliesItsRuleToTheSession(t *testing.T) {
	ask := `{"hook_event_name": "PermissionRequest", "session_id": "s", "tool_name": "Bash", "tool_input": {"command": "npm test"}}`
	r := hookRig(t, false)
	r.daemon(map[string]string{"permission.ask": `{"behavior": "allow", "rule": {"tool": "Bash", "content": "npm test"}}`})
	out, _, code := r.runIn(ask, asAgent, "hook", "PermissionRequest")
	want := `{"hookSpecificOutput": {"decision": {"behavior": "allow", "updatedPermissions": [{"behavior": "allow", "destination": "session", ` +
		`"rules": [{"ruleContent": "npm test", "toolName": "Bash"}], "type": "addRules"}]}, "hookEventName": "PermissionRequest"}}`
	if code != 0 || out != want+"\n" {
		t.Errorf("exit %d\n got  %q\n want %q", code, out, want)
	}
}

func TestAQuestionIsLeftToTheTerminal(t *testing.T) {
	ask := `{"hook_event_name": "PermissionRequest", "session_id": "s", "tool_name": "AskUserQuestion", "tool_input": {"questions": []}}`
	r := hookRig(t, false)
	calls := r.daemon(map[string]string{"permission.ask": `{"behavior": "allow"}`})
	out, _, code := r.runIn(ask, asAgent, "hook", "PermissionRequest")
	if code != 0 || out != "{}\n" {
		t.Errorf("exit %d, got %q", code, out)
	}
	for _, m := range calls() {
		if m["method"] == "permission.ask" {
			t.Errorf("asked the founder: %v", m["params"])
		}
	}
}

// The Stop hook answers with the nudge the daemon returned from hook.record, and with nothing when it returned none.
func TestAStopAnswersWithTheNudgeTheDaemonReturns(t *testing.T) {
	stop := `{"hook_event_name": "Stop", "session_id": "s1"}`
	r := hookRig(t, false)
	r.daemon(map[string]string{"hook.record": `{"accepted": true, "said": "", "nudge": "answer with hl say"}`})
	want := jsontext.Spaced(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "Stop", "additionalContext": "answer with hl say"}}, true, true)
	env := append(slices.Clone(asAgent), "CODEX_HOME="+r.root)
	if out, _, code := r.runIn(stop, env, "hook", "Stop"); code != 0 || strings.TrimSpace(out) != want {
		t.Fatalf("exit %d, out %q, want %s", code, out, want)
	}
	r = hookRig(t, false)
	r.daemon(nil)
	if out, _, code := r.runIn(stop, asAgent, "hook", "Stop"); code != 0 || out != "{}\n" {
		t.Fatalf("no nudge from the daemon: exit %d, out %q", code, out)
	}
}

func TestCodexStopContinuesAndInterruptDoesNot(t *testing.T) {
	const hooksEnabled = false
	r := hookRig(t, hooksEnabled)
	r.daemon(map[string]string{"hook.record": `{"nudge": "answer with hl say"}`})
	env := append(slices.Clone(asAgent), "CODEX_HOME="+r.root)
	for event, want := range map[string]string{
		"Stop":      "{\"decision\": \"block\", \"reason\": \"answer with hl say\"}\n",
		"Interrupt": "{}\n",
	} {
		input := fmt.Sprintf(`{"hook_event_name": %q, "session_id": "s1", "turn_id": "turn"}`, event)
		if out, _, code := r.runIn(input, env, "hook", event); code != 0 || out != want {
			t.Errorf("%s: exit %d, got %q, want %q", event, code, out, want)
		}
	}
}

func TestCodexSubagentHooksDispatchToTheDaemon(t *testing.T) {
	const hooksEnabled = false
	r := hookRig(t, hooksEnabled)
	calls := r.daemon(map[string]string{"subagent.start": `{"deny":"over pace"}`})
	env := append(slices.Clone(asAgent), "CODEX_HOME="+r.root)
	spawn := preToolUse("collaborationspawn_agent", map[string]any{"task_name": "review", "message": "do not forward"})
	if out, _, code := r.runIn(spawn, env, "hook", "PreToolUse"); code != 0 || !strings.Contains(out, `"permissionDecisionReason": "over pace"`) {
		t.Fatalf("spawn: exit %d, got %q", code, out)
	}
	for _, input := range []string{
		`{"hook_event_name": "SubagentStart", "session_id": "s", "turn_id": "turn", "agent_id": "child", "transcript_path": "/child-rollout"}`,
		`{"hook_event_name": "SubagentStop", "session_id": "s", "turn_id": "turn", "agent_id": "child", "transcript_path": "/rollout", "agent_transcript_path": "/child-rollout", "last_assistant_message": "do not forward"}`,
		`{"hook_event_name": "SessionEnd", "session_id": "s", "reason": "other"}`,
	} {
		if out, _, code := r.runIn(input, env, "hook"); code != 0 || out != "{}\n" {
			t.Fatalf("%s: exit %d, got %q", input, code, out)
		}
	}
	var reported []string
	for _, call := range calls() {
		switch call["method"] {
		case "subagent.start":
			params := call["params"].(map[string]any)
			if params["description"] != "review" || params["run_in_background"] != true || params["message"] != nil {
				t.Errorf("spawn params: %v", params)
			}
			reported = append(reported, "guard")
		case "hook.record":
			params := call["params"].(map[string]any)
			event := params["kind"].(string)
			data := params["data"].(map[string]any)
			if event == "SubagentStart" && (data["agent_id"] != "child" || data["transcript_path"] != "/child-rollout") {
				t.Errorf("%s: data %v", event, data)
			}
			if event == "SubagentStop" && (data["agent_id"] != "child" || data["transcript_path"] != "/rollout" ||
				data["agent_transcript_path"] != "/child-rollout" || data["last_assistant_message"] != nil) {
				t.Errorf("%s: data %v", event, data)
			}
			reported = append(reported, event)
		}
	}
	if !slices.Equal(reported, []string{"guard", "SubagentStart", "SubagentStop", "SessionEnd"}) {
		t.Errorf("reported %v", reported)
	}
}

// An Agent call's start goes to the daemon with what the call said of the subagent, and nothing it did not say.
func TestAnAgentCallsStartCarriesItsDescriptionTypeAndBackground(t *testing.T) {
	r := hookRig(t, true)
	calls := r.daemon(nil)
	in := preToolUse("Agent", map[string]any{"description": "Review the diff", "subagent_type": "Explore", "run_in_background": true, "prompt": "p"})
	if out, _, _ := r.runIn(in, asAgent, "hook", "PreToolUse"); strings.TrimSpace(out) != "{}" {
		t.Fatalf("refused: %q", out)
	}
	var params map[string]any
	for _, c := range calls() {
		if c["method"] == "subagent.start" {
			params, _ = c["params"].(map[string]any)
		}
	}
	if params["description"] != "Review the diff" || params["subagent_type"] != "Explore" || params["run_in_background"] != true || params["session_id"] != "s" {
		t.Fatalf("subagent.start: %v", params)
	}
	if _, ok := params["prompt"]; ok {
		t.Fatalf("the prompt went too: %v", params)
	}
}

// A subagent's type is defined when an agents folder the session reads has a file naming it: the shared one, the account's, or the
// repository's, from a folder inside it too. A folder inside one and a linked one are read; the file's name says nothing, and a folder above the repository is not read.
func TestASubagentsTypeIsDefinedByItsFile(t *testing.T) {
	root := t.TempDir()
	home, account, repo := filepath.Join(root, "home"), filepath.Join(root, "account"), filepath.Join(root, "repo")
	put := func(dir, file, name string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte("---\nname: "+name+"\ndescription: x\n---\nname: body\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(home, "shared", ".claude", "agents"), "shared.md", "go-reviewer")
	put(filepath.Join(root, "linked", "review"), "own.md", `"mine"`)
	if err := os.Mkdir(account, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "linked"), filepath.Join(account, "agents")); err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(repo, ".claude", "agents"), "file-name.md", "repo-reviewer")
	put(filepath.Join(root, ".claude", "agents"), "above.md", "above")
	in := filepath.Join(repo, "pkg", "deep")
	for _, d := range []string{in, filepath.Join(repo, ".git")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dirs := agentDefDirs(home, account, in)
	for typ, want := range map[string]bool{"go-reviewer": true, "mine": true, "repo-reviewer": true,
		"file-name": false, "body": false, "above": false, "general-purpose": false, "": false} {
		if got := subagentDefined(typ, dirs); got != want {
			t.Errorf("%q: defined %v, want %v", typ, got, want)
		}
	}
}

// Only a dropped connection asks again: a refusal, a daemon that is not there, the call's own deadline or an unreadable reply end the
// question.
func TestOnlyADroppedConnectionAsksAgain(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{hlclient.ErrNoReply, true},
		{&net.OpError{Op: "read", Err: syscall.ECONNRESET}, true},
		{&net.OpError{Op: "read", Err: os.ErrDeadlineExceeded}, false},
		{&hlclient.RPCError{Code: "refused"}, false},
		{&hlclient.DaemonDown{Why: "x"}, false},
		{errors.New("the daemon sent what is not JSON"), false},
	} {
		if got := hlclient.BrokenOff(c.err); got != c.want {
			t.Errorf("%v: %v, want %v", c.err, got, c.want)
		}
	}
}

// A command that goes round Handline to a macOS permission is refused, naming what to use, with no daemon to ask.
func TestHookRefusesAWayRoundToAPermission(t *testing.T) {
	r := hookRig(t, true)
	out, _, _ := r.runIn(preToolUse("Bash", map[string]any{"command": "screencapture -x /tmp/a.png"}), asAgent, "hook", "PreToolUse")
	if !strings.Contains(out, `"permissionDecision": "deny"`) || !strings.Contains(out, "hl screen shot") {
		t.Fatalf("%q", out)
	}
}

func TestPictureSumsHashThePicturesAPromptNames(t *testing.T) {
	dir := t.TempDir()
	one, two := filepath.Join(dir, "before.png"), filepath.Join(dir, "after.PNG")
	for p, b := range map[string]string{one: "one", two: "two"} {
		if err := os.WriteFile(p, []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := pictureSums("Look at " + one + " and (" + two + "), and " + one + " again, and /nowhere/x.png.")
	h := func(s string) string { x := sha256.Sum256([]byte(s)); return hex.EncodeToString(x[:]) }
	if len(got) != 2 || got[0] != h("one") || got[1] != h("two") {
		t.Fatalf("%v", got)
	}
}
