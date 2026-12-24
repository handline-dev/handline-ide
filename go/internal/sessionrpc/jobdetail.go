package sessionrpc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// jobDetail is what the session's transcript says of one piece of background work: the command it was given (a subagent's prompt's
// first line) and when its call returned. It is read when asked and never stored: a command can hold a secret.
type jobDetail struct {
	command string
	started int64
}

// transcriptLine is the part of a transcript line that tells a job's call apart.
type transcriptLine struct {
	Timestamp string `json:"timestamp"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Result *struct {
		TaskID           string `json:"taskId"`
		BackgroundTaskID string `json:"backgroundTaskId"`
		AgentID          string `json:"agentId"`
		Prompt           string `json:"prompt"`
	} `json:"toolUseResult"`
}

// transcriptDetails finds each of ids (a job's id as agent.jobs gives it) in the transcript at path: the call that started it is the tool
// result naming the id, and its command the input of the tool use that result answers. An id the transcript does not name is left out.
func transcriptDetails(path string, ids []string) map[string]jobDetail {
	out := map[string]jobDetail{}
	if path == "" || len(ids) == 0 {
		return out
	}
	useOf := map[string]string{} // tool_use id -> job id
	if err := eachLine(path, func(line []byte) {
		if !bytes.Contains(line, []byte(`"toolUseResult"`)) || !containsAny(line, ids) {
			return
		}
		var l transcriptLine
		if json.Unmarshal(line, &l) != nil || l.Result == nil {
			return
		}
		id := firstNonEmpty(l.Result.TaskID, l.Result.BackgroundTaskID, l.Result.AgentID)
		if id == "" || !slices.Contains(ids, id) {
			return
		}
		d := out[id] // the first call naming it began it: a later result, a poll or a notice, does not start it again
		if at, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil && d.started == 0 {
			d.started = at.Unix()
		}
		if l.Result.AgentID != "" && d.command == "" {
			d.command, _, _ = strings.Cut(strings.TrimSpace(l.Result.Prompt), "\n")
		}
		out[id] = d
		var items []struct {
			ToolUseID string `json:"tool_use_id"`
		}
		if json.Unmarshal(l.Message.Content, &items) == nil && len(items) > 0 && items[0].ToolUseID != "" {
			useOf[items[0].ToolUseID] = id
		}
	}); err != nil {
		return out
	}
	var uses []string
	for use, id := range useOf {
		if out[id].command == "" {
			uses = append(uses, use)
		}
	}
	if len(uses) == 0 {
		return out
	}
	_ = eachLine(path, func(line []byte) {
		if !bytes.Contains(line, []byte(`"tool_use"`)) || !containsAny(line, uses) {
			return
		}
		var l transcriptLine
		if json.Unmarshal(line, &l) != nil {
			return
		}
		var items []struct {
			Type  string `json:"type"`
			ID    string `json:"id"`
			Input struct {
				Command string `json:"command"`
			} `json:"input"`
		}
		if json.Unmarshal(l.Message.Content, &items) != nil {
			return
		}
		for _, it := range items {
			if id := useOf[it.ID]; it.Type == "tool_use" && id != "" && it.Input.Command != "" {
				d := out[id]
				d.command = it.Input.Command
				out[id] = d
			}
		}
	})
	return out
}

// eachLine calls f with each line of the file at path, whatever its length.
func eachLine(path string, f func([]byte)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	r := bufio.NewReaderSize(file, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			f(line)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func containsAny(line []byte, words []string) bool {
	for _, w := range words {
		if bytes.Contains(line, []byte(w)) {
			return true
		}
	}
	return false
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
