package team

import (
	"reflect"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestCodexMCPConfig(t *testing.T) {
	shared := `{"mcpServers":{
		"lookup":{"command":"old"},
		"web":{"type":"http","url":"https://example.test/mcp","headers":{"Authorization":"Bearer ${WEB_TOKEN}","X-Example":"${WEB_HEADER}"}},
		"secret":{"command":"demo","args":["--token","credentials-go-here"]},
		"literal":{"command":"demo","env":{"SOME_TOKEN":"credentials-go-here"}},
		"legacy":{"type":"sse","url":"https://example.test/sse"}
	}}`
	own := `{"mcpServers":{"lookup":{"command":"new","args":["--format","a \"b\""],"env":{"LOOKUP_TOKEN":"${LOOKUP_TOKEN}"}}}}`
	override, skipped := CodexMCPConfig(shared, own)
	if skipped != 3 {
		t.Fatalf("skipped %d, want 3", skipped)
	}
	var decoded struct {
		Servers map[string]map[string]any `toml:"mcp_servers"`
	}
	if _, err := toml.Decode(override, &decoded); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{
		"lookup": {"command": "new", "args": []any{"--format", `a "b"`}, "env_vars": []any{"LOOKUP_TOKEN"}},
		"web": {"url": "https://example.test/mcp", "bearer_token_env_var": "WEB_TOKEN",
			"env_http_headers": map[string]any{"X-Example": "WEB_HEADER"}},
	}
	if !reflect.DeepEqual(decoded.Servers, want) {
		t.Fatalf("got %#v, want %#v", decoded.Servers, want)
	}
}
