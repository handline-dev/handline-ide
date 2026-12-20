package adminwrites

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

func TestSetupScanListsTheKindsAndSetupBringCopiesThePicked(t *testing.T) {
	r := newRig(t)
	user := t.TempDir()
	was := agent.UserHome
	agent.UserHome = func() string { return user }
	t.Cleanup(func() { agent.UserHome = was })
	if got := r.result(r.one("setup.scan", `{}`)); len(got["kinds"].([]any)) != 0 || got["recent_asks"] != true {
		t.Fatalf("nothing to bring, and recent asks on by default: %v", got)
	}
	if err := os.MkdirAll(filepath.Join(user, ".claude", "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		filepath.Join(user, ".claude", "agents", "critic.md"): "critic\n",
		filepath.Join(user, ".claude.json"):                   `{"mcpServers":{"gh":{"command":"gh-mcp","env":{"GH_TOKEN":"ghp` + `_a1B2c3D4e5F6g7H8i9J0k1L2m3N4"}}}}`,
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	kinds := r.result(r.one("setup.scan", `{}`))["kinds"].([]any)
	if len(kinds) != 2 {
		t.Fatalf("%v", kinds)
	}
	sub, mcp := kinds[0].(map[string]any), kinds[1].(map[string]any)
	critic := sub["items"].([]any)[0].(map[string]any)
	gh := mcp["items"].([]any)[0].(map[string]any)
	if sub["kind"] != "subagents" || sub["count"] != float64(1) || critic["ticked"] != true || !reflect.DeepEqual(critic["keys"], []any{}) {
		t.Fatalf("subagents %v", sub)
	}
	if gh["needs_key"] != true || gh["ticked"] != false || !reflect.DeepEqual(gh["keys"], []any{"GH_TOKEN"}) || gh["detail"] != "gh-mcp" {
		t.Fatalf("gh %v", gh)
	}
	res := r.result(r.one("setup.bring", `{"items":["`+critic["id"].(string)+`","`+gh["id"].(string)+`"],"request_id":"b1"}`))
	if !reflect.DeepEqual(res["brought"], []any{critic["id"], gh["id"]}) || !reflect.DeepEqual(res["keys"], []any{"GH_TOKEN"}) {
		t.Fatalf("%v", res)
	}
	if _, err := os.Stat(filepath.Join(r.home, "shared", ".claude", "agents", "critic.md")); err != nil {
		t.Fatal(err)
	}
	if m := r.one("setup.bring", `{"items":[],"request_id":"b2"}`); m["error"] == nil {
		t.Fatalf("an empty pick is refused: %v", m)
	}
}
