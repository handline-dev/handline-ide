package opencode

import (
	"encoding/json"
	"fmt"
	"strings"
)

// mapper joins ACP chunks and emits complete chat records.
type mapper struct {
	emit       func(any) error
	chunkKind  string
	chunkID    string
	chunk      strings.Builder
	toolNames  map[string]string
	toolInputs map[string]map[string]any
	toolSent   map[string]bool
}

func newMapper(emit func(any) error) *mapper {
	return &mapper{emit: emit, toolNames: map[string]string{}, toolInputs: map[string]map[string]any{}, toolSent: map[string]bool{}}
}

func (m *mapper) flush() error {
	if m.chunkKind == "" {
		return nil
	}
	err := m.emit(map[string]any{"type": m.chunkKind, "text": m.chunk.String()})
	m.chunkKind, m.chunkID = "", ""
	m.chunk.Reset()
	return err
}

func stringField(value map[string]any, name string) string {
	text, _ := value[name].(string)
	return text
}

func objectField(value map[string]any, name string) map[string]any {
	object, _ := value[name].(map[string]any)
	return object
}

func chatTool(name string, input map[string]any) (string, map[string]any) {
	switch name {
	case "shell", "bash":
		return "Bash", input
	case "read":
		name = "Read"
	case "write":
		name = "Write"
	case "edit":
		name = "Edit"
	default:
		return name, input
	}
	converted := make(map[string]any, len(input))
	for key, value := range input {
		if key == "path" {
			key = "file_path"
		}
		converted[key] = value
	}
	return name, converted
}

func (m *mapper) update(update map[string]any) error {
	kind := stringField(update, "sessionUpdate")
	if kind == "agent_message_chunk" || kind == "agent_thought_chunk" {
		rowKind := "text"
		if kind == "agent_thought_chunk" {
			rowKind = "thinking"
		}
		id := stringField(update, "messageId")
		if m.chunkKind != rowKind || m.chunkID != id {
			if err := m.flush(); err != nil {
				return err
			}
			m.chunkKind, m.chunkID = rowKind, id
		}
		m.chunk.WriteString(stringField(objectField(update, "content"), "text"))
		return nil
	}
	if err := m.flush(); err != nil {
		return err
	}
	if kind != "tool_call" && kind != "tool_call_update" {
		return nil
	}
	id := stringField(update, "toolCallId")
	if id == "" {
		return nil
	}
	if name := stringField(update, "name"); name != "" {
		m.toolNames[id] = name
	} else if m.toolNames[id] == "" {
		m.toolNames[id] = stringField(update, "kind")
	}
	if input := objectField(update, "rawInput"); input != nil {
		m.toolInputs[id] = input
	}
	status := stringField(update, "status")
	if !m.toolSent[id] && (status == "in_progress" || status == "completed" || status == "failed") {
		name, input := chatTool(m.toolNames[id], m.toolInputs[id])
		if err := m.emit(map[string]any{"type": "tool_use", "id": id, "tool": name, "input": input}); err != nil {
			return err
		}
		m.toolSent[id] = true
	}
	if status == "completed" || status == "failed" {
		var output []string
		content, _ := update["content"].([]any)
		for _, item := range content {
			block, _ := item.(map[string]any)
			if text := stringField(objectField(block, "content"), "text"); text != "" {
				output = append(output, text)
			}
		}
		if err := m.emit(map[string]any{"type": "tool_result", "id": id, "ok": status == "completed", "text": strings.Join(output, "\n")}); err != nil {
			return err
		}
		delete(m.toolNames, id)
		delete(m.toolInputs, id)
		delete(m.toolSent, id)
	}
	return nil
}

func decodeObject(line []byte) (map[string]any, error) {
	var value map[string]any
	if err := json.Unmarshal(line, &value); err != nil {
		return nil, fmt.Errorf("invalid ACP message: %w", err)
	}
	return value, nil
}
