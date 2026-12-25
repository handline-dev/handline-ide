package team

import "testing"

func TestToolMarksNameOnlyAccountsOfDifferentToolsSharingALabel(t *testing.T) {
	vendors := map[string]string{"c1": "claude", "c2": "codex", "c3": "claude", "c4": "claude"}
	of := func(a string) string { return vendors[a] }

	got := ToolMarks(map[string]string{"c1": "eha", "c2": " EHA ", "c3": "work", "c4": "dana"}, of)
	if len(got) != 2 || got["c1"] != ToolTitle("claude") || got["c2"] != ToolTitle("codex") {
		t.Fatalf("a shared label across tools marks both: %v", got)
	}
	if got := ToolMarks(map[string]string{"c1": "eha", "c3": "eha", "c4": "dana"}, of); len(got) != 0 {
		t.Fatalf("a label shared inside one tool is left alone: %v", got)
	}
	if got := ToolMarks(map[string]string{"c1": "a", "c2": "b"}, of); len(got) != 0 {
		t.Fatalf("distinct labels are left alone: %v", got)
	}
	if WithTool("eha", "") != "eha" || WithTool("eha", "Codex") != "eha (Codex)" {
		t.Fatal("WithTool")
	}
}
