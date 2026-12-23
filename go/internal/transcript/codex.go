package transcript

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// codexItem is the part of a completed rollout item that can appear in chat.
// The exec wrapper, user prompts, usage and encrypted reasoning have no rows.
type codexItem struct {
	Type          string   `json:"type"`
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	Command       []string `json:"command"`
	Output        string   `json:"aggregated_output"`
	ExitCode      *int     `json:"exit_code"`
	Stdout        string   `json:"stdout"`
	Stderr        string   `json:"stderr"`
	Summary       []string `json:"summary_text"`
	RawContent    []string `json:"raw_content"`
	AgentThreadID string   `json:"agent_thread_id"`
	Activity      string   `json:"kind"`
	Content       []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Changes map[string]struct {
		Type        string `json:"type"`
		Content     string `json:"content"`
		UnifiedDiff string `json:"unified_diff"`
	} `json:"changes"`
}

func (item codexItem) rows() []Row {
	switch item.Type {
	case "AgentMessage":
		var parts []string
		for _, part := range item.Content {
			if part.Type == "text" {
				parts = append(parts, part.Text)
			}
		}
		return textRow("text", parts)
	case "Reasoning":
		if summary := textRow("thinking", item.Summary); len(summary) > 0 {
			return summary
		}
		return textRow("thinking", item.RawContent)
	case "CommandExecution":
		if item.ID == "" || len(item.Command) == 0 {
			return nil
		}
		command := commandText(item.Command)
		ok := item.Status == "completed" && item.ExitCode != nil && *item.ExitCode == 0
		return []Row{codexUse(item.ID, "Bash", "command", command), codexResult(item.ID, item.Output, ok, nil)}
	case "FileChange":
		return item.fileRows()
	case "SubAgentActivity":
		switch {
		case item.AgentThreadID == "":
			return nil
		case item.Activity == "started":
			return []Row{codexUse(item.AgentThreadID, "Agent", "description", "Subagent")}
		case item.Activity == "completed":
			const completed = true
			return []Row{codexResult(item.AgentThreadID, "", completed, nil)}
		}
	}
	return nil
}

func textRow(kind string, parts []string) []Row {
	if text := strings.TrimSpace(strings.Join(parts, "\n")); text != "" {
		return []Row{{kind, map[string]any{"text": text}}}
	}
	return nil
}

func commandText(args []string) string {
	if len(args) == 3 && (args[1] == "-lc" || args[1] == "-c") {
		switch filepath.Base(args[0]) {
		case "sh", "bash", "zsh":
			return args[2]
		}
	}
	return strings.Join(args, " ")
}

func codexUse(id, tool, field string, value any) Row {
	return Row{"tool_use", map[string]any{"tool_use": map[string]any{"id": id, "tool": tool, "input": map[string]any{field: value}}}}
}

func codexResult(id, output string, ok bool, patch []patchHunk) Row {
	text, dropped := FitOutput(output, ResultMax)
	result := map[string]any{"tool_use_id": id, "ok": ok, "text": text, "truncated": dropped > 0, "dropped_lines": dropped}
	if len(patch) > 0 {
		result["diff"], result["added"], result["removed"] = diffOf(patch)
	}
	return Row{"tool_result", map[string]any{"tool_result": result}}
}

func (item codexItem) fileRows() []Row {
	if item.ID == "" {
		return nil
	}
	var rows []Row
	output := strings.TrimSpace(item.Stdout + "\n" + item.Stderr)
	for _, path := range slices.Sorted(maps.Keys(item.Changes)) {
		change := item.Changes[path]
		id := item.ID + ":" + strconv.Itoa(len(rows)/2)
		tool, patch := "Edit", unifiedHunks(change.UnifiedDiff)
		switch change.Type {
		case "add":
			tool, patch = "Write", wholeFilePatch(change.Content, "+")
		case "delete":
			patch = wholeFilePatch(change.Content, "-")
		}
		rows = append(rows, codexUse(id, tool, "file_path", path), codexResult(id, output, item.Status == "completed", patch))
	}
	return rows
}

func wholeFilePatch(content, prefix string) []patchHunk {
	if content == "" {
		return nil
	}
	hunk := patchHunk{OldStart: 1, NewStart: 1, Lines: strings.Split(strings.TrimSuffix(content, "\n"), "\n")}
	for i, line := range hunk.Lines {
		hunk.Lines[i] = prefix + line
	}
	return []patchHunk{hunk}
}

func unifiedHunks(diff string) []patchHunk {
	var hunks []patchHunk
	for line := range strings.SplitSeq(diff, "\n") {
		if strings.HasPrefix(line, "@@ ") {
			fields := strings.Fields(line)
			if len(fields) < 4 {
				continue
			}
			oldStart, newStart := diffStart(fields[1], "-"), diffStart(fields[2], "+")
			hunks = append(hunks, patchHunk{OldStart: oldStart, NewStart: newStart})
		} else if len(hunks) != 0 && line != "" && strings.ContainsRune(" +-", rune(line[0])) {
			last := &hunks[len(hunks)-1]
			last.Lines = append(last.Lines, line)
		}
	}
	return hunks
}

func diffStart(field, sign string) int {
	start, _, _ := strings.Cut(strings.TrimPrefix(field, sign), ",")
	number, _ := strconv.Atoi(start)
	return number
}

func codexRows(payload json.RawMessage) []Row {
	var event struct {
		Type string    `json:"type"`
		Item codexItem `json:"item"`
		Plan []any     `json:"plan"`
	}
	if json.Unmarshal(payload, &event) != nil {
		return nil
	}
	switch event.Type {
	case "item_completed":
		return event.Item.rows()
	case "plan_update": // the update_plan tool: the whole plan, with no call id
		sum := sha256.Sum256(payload)
		return []Row{codexUse("plan:"+hex.EncodeToString(sum[:6]), codexPlan, "plan", event.Plan)}
	}
	return nil
}
