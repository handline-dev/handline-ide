package opencode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestMain(tests *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "acp" {
		fakeACP()
		return
	}
	os.Exit(tests.Run())
}

func fakeACP() {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var request map[string]any
		if json.Unmarshal(scanner.Bytes(), &request) != nil {
			return
		}
		id, method := request["id"], stringField(request, "method")
		var result any
		switch method {
		case "initialize":
			result = map[string]any{}
		case "session/new":
			result = map[string]any{"sessionId": "session", "configOptions": []any{map[string]any{"id": "model", "currentValue": "local/model"}}}
		case "session/prompt":
			_ = writeJSON(os.Stdout, map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"update": map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "a", "content": map[string]any{"type": "text", "text": "done"}}}})
			result = map[string]any{"stopReason": "end_turn", "usage": map[string]any{"inputTokens": 2, "outputTokens": 1}}
		default:
			continue
		}
		_ = writeJSON(os.Stdout, map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
}

func TestBridgeRunsOneTurn(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	input, writer := io.Pipe()
	reader, output := io.Pipe()
	finished := make(chan error, 1)
	go func() {
		finished <- Bridge(input, output, executable, "")
		output.Close()
	}()
	go func() {
		_, _ = io.WriteString(writer, "{\"type\":\"noop\"}\n{\"type\":\"user\",\"uuid\":\"u\",\"text\":\"hello\"}\n")
	}()
	scanner := bufio.NewScanner(reader)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if strings.Contains(scanner.Text(), `"type":"result"`) {
			writer.Close()
		}
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	all := strings.Join(lines, "\n")
	if !strings.Contains(all, `"hl":"opencode-init"`) || !strings.Contains(all, `"text":"done"`) || !strings.Contains(all, `"req":"u"`) {
		t.Fatalf("frames: %s", all)
	}
}

func TestBridgeQueuesLaunchPromptAndReturnsUsage(t *testing.T) {
	var input, output bytes.Buffer
	bridge := &bridgeState{input: &input, output: &output, pending: map[int]bridgeRequest{}, asks: map[string]permissionRequest{}}
	bridge.mapper = newMapper(bridge.emit)
	if err := bridge.user(map[string]any{"type": "user", "uuid": "first", "text": "hello"}); err != nil {
		t.Fatal(err)
	}
	bridge.pending[1] = bridgeRequest{kind: "session"}
	bridge.next = 1
	if err := bridge.receive(map[string]any{"id": float64(1), "result": map[string]any{
		"sessionId": "session", "configOptions": []any{map[string]any{"id": "model", "currentValue": "local/model"}},
	}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(input.String(), `"method":"session/prompt"`) || bridge.active != "first" {
		t.Fatalf("prompt: %s, active %q", input.String(), bridge.active)
	}
	if err := bridge.receive(map[string]any{"method": "session/update", "params": map[string]any{"update": map[string]any{"sessionUpdate": "usage_update", "cost": map[string]any{"amount": 0.0002, "currency": "USD"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := bridge.receive(map[string]any{"id": float64(2), "result": map[string]any{"stopReason": "end_turn", "usage": map[string]any{"inputTokens": 50, "outputTokens": 3, "cachedReadTokens": 150, "thoughtTokens": 2}}}); err != nil {
		t.Fatal(err)
	}
	var usageFound bool
	for _, row := range strings.Split(strings.TrimSpace(output.String()), "\n") {
		usage, ok := (Driver{}).Usage([]byte(row))
		if ok {
			usageFound = true
			if usage.Model != "local/model" || usage.Request != "first" || usage.Input != 50 || usage.CacheRead != 150 || usage.Output != 5 || usage.Thinking != 2 || usage.ReportedUSD == nil || *usage.ReportedUSD != 0.0002 {
				t.Fatalf("usage: %+v", usage)
			}
		}
	}
	if !usageFound || bridge.active != "" {
		t.Fatalf("missing usage or still active: %s", output.String())
	}
}

func TestBridgeInitCarriesItsLaunch(t *testing.T) {
	for _, launch := range []string{"", "launch-id"} {
		var input, output bytes.Buffer
		bridge := &bridgeState{input: &input, output: &output, start: launch, pending: map[int]bridgeRequest{}, asks: map[string]permissionRequest{}}
		bridge.mapper = newMapper(bridge.emit)
		if err := bridge.finish(bridgeRequest{kind: "session"}, map[string]any{"sessionId": "session", "configOptions": []any{map[string]any{"id": "model", "currentValue": "local/model"}}}); err != nil {
			t.Fatal(err)
		}
		line, _, _ := strings.Cut(output.String(), "\n")
		event := (Driver{}).Read([]byte(line))
		if event.SessionID != "session" || event.Start != launch {
			t.Fatalf("event %+v", event)
		}
	}
}

func TestPermissionAnswerUsesOptionKind(t *testing.T) {
	var input, output bytes.Buffer
	bridge := &bridgeState{input: &input, output: &output, asks: map[string]permissionRequest{}}
	if err := bridge.permission(float64(4), map[string]any{"toolCall": map[string]any{"name": "shell", "rawInput": map[string]any{"command": "ls"}}, "options": []any{
		map[string]any{"kind": "allow_once", "optionId": "once"}, map[string]any{"kind": "reject_once", "optionId": "no"},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := bridge.user(map[string]any{"type": "answer", "request": "4", "allow": true}); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(input.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	outcome := objectField(objectField(response, "result"), "outcome")
	if stringField(outcome, "optionId") != "once" || !strings.Contains(output.String(), `"tool":"Bash"`) {
		t.Fatalf("response: %s, ask: %s", input.String(), output.String())
	}
}

func TestSteeringThatFindsIdleWaitsForPriorPromptResponse(t *testing.T) {
	var input, output bytes.Buffer
	bridge := &bridgeState{input: &input, output: &output, session: "session", model: "local/model", active: "first", next: 2,
		pending: map[int]bridgeRequest{1: {kind: "prompt", uuid: "first"}, 2: {kind: "steer", uuid: "second", text: "next"}}, asks: map[string]permissionRequest{}}
	bridge.mapper = newMapper(bridge.emit)
	if err := bridge.receive(map[string]any{"id": float64(2), "result": map[string]any{"outcome": "promptRequired"}}); err != nil {
		t.Fatal(err)
	}
	if input.Len() != 0 || bridge.active != "first" {
		t.Fatalf("prompt started before previous response: %s", input.String())
	}
	if err := bridge.receive(map[string]any{"id": float64(1), "result": map[string]any{"stopReason": "end_turn"}}); err != nil {
		t.Fatal(err)
	}
	if bridge.active != "second" || !strings.Contains(input.String(), `"method":"session/prompt"`) {
		t.Fatalf("next prompt: %s, active %q", input.String(), bridge.active)
	}
}

// Bridge runs one ACP session and translates between it and the holder's line protocol.
func Bridge(input io.Reader, output io.Writer, executable, resume string) error {
	return bridgeCommand(input, output, exec.CommandContext(context.Background(), executable, "acp"), resume)
}
