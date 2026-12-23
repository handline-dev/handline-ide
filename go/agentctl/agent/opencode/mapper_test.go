package opencode

import (
	"encoding/json"
	"testing"
)

func TestMapperJoinsChunksAndPairsTools(t *testing.T) {
	var records []map[string]any
	mapper := newMapper(func(value any) error {
		records = append(records, value.(map[string]any))
		return nil
	})
	for _, raw := range []string{
		`{"sessionUpdate":"agent_message_chunk","messageId":"m","content":{"type":"text","text":"hello "}}`,
		`{"sessionUpdate":"agent_message_chunk","messageId":"m","content":{"type":"text","text":"world"}}`,
		`{"sessionUpdate":"tool_call","toolCallId":"call","name":"shell","status":"pending","rawInput":{"cwd":"/work"}}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"call","status":"in_progress","rawInput":{"command":"ls"}}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"call","status":"completed","content":[{"content":{"type":"text","text":"file"}}]}`,
	} {
		var update map[string]any
		if err := json.Unmarshal([]byte(raw), &update); err != nil {
			t.Fatal(err)
		}
		if err := mapper.update(update); err != nil {
			t.Fatal(err)
		}
	}
	if len(records) != 3 || records[0]["text"] != "hello world" || records[1]["tool"] != "Bash" || records[2]["text"] != "file" || records[2]["ok"] != true {
		t.Fatalf("records: %+v", records)
	}
}
