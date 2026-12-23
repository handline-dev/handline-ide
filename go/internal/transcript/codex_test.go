package transcript

import (
	"bytes"
	"math"
	"os"
	"testing"
)

func TestCodexRolloutShowsCommandsPatchesAndReplies(t *testing.T) {
	board := newRows(t)
	fixture, err := os.ReadFile("testdata/codex-rollout.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for line := range bytes.SplitSeq(fixture, []byte{'\n'}) {
		if err := RecordUnder(board.DB, "agent", "", line); err != nil {
			t.Fatal(err)
		}
	}
	for _, line := range []string{
		`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"The file is ready."}]}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"wrapper code"}}`,
		`{"type":"response_item","payload":{"type":"reasoning","encrypted_content":"opaque"}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"A prompt."}]}}}`,
	} {
		if _, rows := RowsUnder([]byte(line), ""); len(rows) != 0 {
			t.Fatalf("unexpected rows for %s: %v", line, rows)
		}
	}
	thought := []byte(`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"Reasoning","summary_text":["Checked the callers."]}}}`)
	if err := RecordUnder(board.DB, "agent", "child-session", thought); err != nil {
		t.Fatal(err)
	}
	replies, err := RepliesIn(board.DB, "agent", 0, math.MaxInt64, 0)
	if err != nil || len(replies) != 1 || replies[0].Text != "The file is ready." || replies[0].At != 1767225602 {
		t.Fatalf("replies: %+v, %v", replies, err)
	}
	steps, err := board.tools("agent", ToolWindow{Limit: 10})
	if err != nil || len(steps) != 4 {
		t.Fatalf("steps: %+v, %v", steps, err)
	}
	command, patch, child, thinking := steps[0], steps[1], steps[2], steps[3]
	if command.Name != "Bash" || command.Text != "printf ready" || command.Output == nil || *command.Output != "ready" {
		t.Fatalf("command: %+v", command)
	}
	if patch.Name != "Edit" || patch.Text != "example.go" || patch.Added != 2 || patch.Removed != 1 || patch.Diff == nil {
		t.Fatalf("patch: %+v", patch)
	}
	if child.Name != "Agent" || child.UseID != "child-session" || !thinking.Thinking || thinking.Text != "Checked the callers." || thinking.Parent != child.ID {
		t.Fatalf("subagent steps: %+v, %+v", child, thinking)
	}
}

func TestCodexChildKeepsItsParentWhenTheRunnerReportsTheSpawnLater(t *testing.T) {
	board := newRows(t)
	child := []byte(`{"type":"event_msg","timestamp":"2026-01-01T00:00:00Z","payload":{"type":"item_completed","item":{"type":"Reasoning","summary_text":["Checked."]}}}`)
	if err := RecordUnder(board.DB, "agent", "child", child); err != nil {
		t.Fatal(err)
	}
	parent := []byte(`{"type":"event_msg","timestamp":"2026-01-01T00:00:00Z","payload":{"type":"item_completed","item":{"type":"SubAgentActivity","kind":"started","agent_thread_id":"child"}}}`)
	if err := RecordUnder(board.DB, "agent", "", parent); err != nil {
		t.Fatal(err)
	}
	rows, err := board.tools("agent", ToolWindow{Seqs: []int64{1}})
	if err != nil || len(rows) != 1 || rows[0].Parent != ItemID(rows[0].At, ItemTool, 2) {
		t.Fatalf("child read on its own page: %+v, %v", rows, err)
	}
}
