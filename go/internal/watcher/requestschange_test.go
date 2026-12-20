package watcher

import (
	"reflect"
	"testing"
)

func TestAMacOSAskOnATaskIsKeyedApartFromTheTaskRow(t *testing.T) {
	now := map[string]any{"turn": []map[string]any{
		{"task": int64(5), "source": "comment", "id": "9"},
		{"task": int64(5), "source": "macos", "id": "1"},
	}, "alerts": []map[string]any{}, "running": []map[string]any{}, "later": []map[string]any{}}
	v := requestsChange(nil, now)["view"].(map[string]any)
	if got := v["order"].(map[string]any)["turn"]; !reflect.DeepEqual(got, []string{"t5", "macos:1"}) {
		t.Fatalf("order = %v, want [t5 macos:1]", got)
	}
	if rows := v["rows"].(map[string]any)["turn"].(map[string]any); rows["t5"].(map[string]any)["source"] != "comment" {
		t.Fatalf("t5 = %v, want the comment row", rows["t5"])
	}
}
