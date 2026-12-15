package codex

import (
	"os"
	"path/filepath"
	"strings"
)

// memoryIndexLines and memoryIndexBytes bound the index the launch line carries, as Claude Code bounds MEMORY.md in its own prompt; the
// agent writes the file, and a launch line past the system's limit would not start.
const (
	memoryIndexLines = 200
	memoryIndexBytes = 25 << 10
)

// memoryInstructions is the agent's memory as codex is told it beside the rules: Claude Code keeps an autoMemoryDirectory by itself and
// codex has none, so the folder, how a memory is kept in it, and its MEMORY.md index as it is at the launch go into the instructions.
// "" with no folder.
func memoryInstructions(dir string) string {
	if dir == "" {
		return ""
	}
	index := "(empty)"
	if b, err := os.ReadFile(filepath.Join(dir, "MEMORY.md")); err == nil && strings.TrimSpace(string(b)) != "" {
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		lines, size := lines[:min(len(lines), memoryIndexLines)], 0
		for i, l := range lines {
			if size += len(l) + 1; size > memoryIndexBytes {
				lines = lines[:i]
				break
			}
		}
		index = strings.Join(lines, "\n")
	}
	return "# Memory\n\n" +
		"Your persistent memory is the folder " + dir + ", kept across your sessions whichever tool runs them. Each memory is one " +
		"Markdown file holding one fact, with frontmatter: name (a short kebab-case slug), description (one line), and metadata.type " +
		"(user, feedback, project or reference). MEMORY.md indexes them, one line per memory: `- [Title](file.md) — hook`.\n" +
		"Read a memory when its line bears on the work. Save what later sessions need and the code does not record as its own file, " +
		"then add its line to MEMORY.md; update a file rather than write a second one, and delete one that turns out wrong.\n\n" +
		"MEMORY.md now:\n" + index
}
