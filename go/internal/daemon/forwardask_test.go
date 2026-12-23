package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestAForwardedPermissionWaitsForTheOwnerAndClosesWhenTheHookGoes(t *testing.T) {
	t.Parallel()
	const previousDeadline = 50 * time.Millisecond
	const plainScreen = false
	const pressEnter = true
	master, node, home, hl, _ := masterWithRunnerAs(t, nil, func(cfg *runner.Config) {
		cfg.Waits.Forward = previousDeadline
	})
	remote, err := master.nodes.Runner(node)
	if err != nil {
		t.Fatal(err)
	}
	pane, err := remote.Open("bob", home, "export HANDLINE_AGENT=bob")
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(home, "permission.json")
	if err := os.WriteFile(input, []byte(`{"hook_event_name":"PermissionRequest","session_id":"s","tool_name":"Bash","tool_input":{"command":"make build"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wait := func(what string, ready func() bool) {
		t.Helper()
		for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			if ready() {
				return
			}
		}
		screen, _ := remote.Screen(pane, 20, plainScreen)
		t.Fatalf("timed out waiting for %s, runner terminal: %q", what, screen)
	}
	start := func(output string) (int64, string) {
		t.Helper()
		cmd := fmt.Sprintf("%q hook PermissionRequest < %q > %q & hook_pid=$!", hl, input, output)
		if err := remote.Keys(pane, cmd, pressEnter); err != nil {
			t.Fatal(err)
		}
		var id int64
		var prompt string
		wait("the permission prompt", func() bool {
			return master.db.QueryRow("SELECT id, fingerprint FROM prompt_blocks WHERE gone_at IS NULL AND json_extract(detail, '$.ask') IS NOT NULL").Scan(&id, &prompt) == nil
		})
		return id, prompt
	}

	output := filepath.Join(home, "permission.out")
	_, prompt := start(output)
	delay := 4 * previousDeadline
	if os.Getenv("HANDLINE_TEST_FORWARD_75S") == "1" {
		delay = 75 * time.Second
	}
	time.Sleep(delay)
	owner := rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}
	if _, err := master.local.Dispatch(owner, "test", "", "prompt.answer",
		map[string]any{"agent": "bob", "prompt": prompt, "choice": "allow", "request_id": "forwarded-permission-allow"}); err != nil {
		t.Fatal(err)
	}
	wait("allow on the runner", func() bool {
		result, _ := os.ReadFile(output)
		return strings.Contains(string(result), `"behavior": "allow"`)
	})
	t.Logf("Allow after %s reached the original hook", delay)

	id, _ := start(filepath.Join(home, "withdrawn.out"))
	if err := remote.Keys(pane, "kill $hook_pid", pressEnter); err != nil {
		t.Fatal(err)
	}
	wait("the abandoned prompt to close", func() bool {
		var label string
		err := master.db.QueryRow("SELECT answer_label FROM prompt_blocks WHERE id = ? AND gone_at IS NOT NULL", id).Scan(&label)
		return err == nil && label == "Withdrawn"
	})
}
