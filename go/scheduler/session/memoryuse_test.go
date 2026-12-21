package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCodexPatchNotesEveryMemoryFileExceptTheIndex(t *testing.T) {
	home, agent := t.TempDir(), "writer"
	dir := memoryDir(home, agent)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := map[string]any{
		"tool_name": "apply_patch", "cwd": dir,
		"tool_input": map[string]any{"command": "*** Begin Patch\n*** Add File: first.md\n+text\n*** Update File: MEMORY.md\n*** Delete File: second.md\n*** Add File: ../outside.md\n+text\n*** End Patch"},
	}
	if err := NoteMemoryUse(home, agent, raw, 1234); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(filepath.Dir(dir), memoryUseFile))
	if err != nil {
		t.Fatal(err)
	}
	var notes map[string]int64
	if err := json.Unmarshal(body, &notes); err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 || notes["first.md"] != 1234 || notes["second.md"] != 1234 {
		t.Errorf("notes = %v", notes)
	}
}
