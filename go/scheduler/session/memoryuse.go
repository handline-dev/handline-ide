package session

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/kit/atomicfile"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/paths"
)

const (
	memoryIndex   = "MEMORY.md"
	memoryUseFile = "memory-use.json"
)

func memoryDir(home, agent string) string {
	return filepath.Join(paths.AgentDir(home, agent), "memory")
}

// memoryRel is the path a tool call names, relative to the agent's memory folder; ok false when it names something else.
func memoryRel(home, agent, path string) (string, bool) {
	if path == "" {
		return "", false
	}
	root, target := paths.Realpath(memoryDir(home, agent)), paths.Realpath(path)
	if !strings.HasPrefix(target, root+"/") {
		return "", false
	}
	return target[len(root)+1:], true
}

// renoteS is how recently a noted memory file is not noted again: a day's granularity is all the stale rule needs.
const renoteS = 24 * 3600

// NoteMemoryUse records that the agent read or wrote one of its memory files, the index aside, in
// agents/<name>/memory-use.json ({path relative to the folder: unix seconds}), for `hl memory status`.
// The read-modify-write holds a lock that waits, as two PostToolUse hooks of one turn can run at once.
func NoteMemoryUse(home, agent string, raw map[string]any, now int64) error {
	tool, _ := raw["tool_name"].(string)
	input, _ := raw["tool_input"].(map[string]any)
	var files []string
	switch tool {
	case "apply_patch":
		cwd, _ := raw["cwd"].(string)
		files = codex.PatchPaths(input, cwd)
	case "Read", "Write", "Edit", "MultiEdit":
		path, _ := input["file_path"].(string)
		files = []string{path}
	}
	var notes []string
	for _, path := range files {
		if rel, ok := memoryRel(home, agent, path); ok && rel != memoryIndex {
			notes = append(notes, rel)
		}
	}
	if len(notes) == 0 {
		return nil
	}
	f := filepath.Join(paths.AgentDir(home, agent), memoryUseFile)
	if lock, err := os.OpenFile(f+".lock", os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		defer lock.Close()
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
	}
	used := map[string]any{}
	if b, err := os.ReadFile(f); err == nil {
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		var v any
		if d.Decode(&v) == nil {
			if m, ok := v.(map[string]any); ok {
				used = m
			}
		}
	}
	changed := false
	for _, rel := range notes {
		if v, ok := used[rel]; ok {
			then, ok := wholeSeconds(v)
			if !ok {
				return fmt.Errorf("%s: %v is not a time", rel, v) // the file is left as it is
			}
			if now-then < renoteS {
				continue
			}
		}
		used[rel] = json.Number(strconv.FormatInt(now, 10))
		changed = true
	}
	if !changed {
		return nil
	}
	return atomicfile.Write(f, indented(used, "")+"\n")
}

// wholeSeconds reads a stored time (decoded with UseNumber) as whole seconds: null, false, "", [] and {} are 0, true is 1,
// a number is truncated, a string must be an integer; ok false for anything else.
func wholeSeconds(v any) (int64, bool) {
	switch x := v.(type) {
	case nil:
		return 0, true
	case bool:
		return map[bool]int64{true: 1}[x], true
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, true
		}
		if f, err := x.Float64(); err == nil {
			return int64(f), true
		}
	case string:
		if x == "" {
			return 0, true
		}
		if n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return n, true
		}
	case []any:
		return 0, len(x) == 0
	case map[string]any:
		return 0, len(x) == 0
	}
	return 0, false
}

// indented is v as JSON with sorted keys, each level one space deeper than at.
func indented(v any, at string) string {
	in := at + " "
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return "{}"
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = in + jsontext.Spaced(k, false, true) + ": " + indented(x[k], in)
		}
		return "{\n" + strings.Join(parts, ",\n") + "\n" + at + "}"
	case []any:
		if len(x) == 0 {
			return "[]"
		}
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = in + indented(e, in)
		}
		return "[\n" + strings.Join(parts, ",\n") + "\n" + at + "]"
	}
	return jsontext.Spaced(v, true, true)
}
