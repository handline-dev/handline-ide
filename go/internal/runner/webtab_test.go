package runner

import (
	"strings"
	"testing"
)

// A web tab's endpoint the master gives an agent here is swapped for one on this machine's loopback; any other answer is left as it is.
func TestAWebTabsEndpointIsServedOnTheRunner(t *testing.T) {
	r := &Runner{}
	t.Cleanup(func() {
		if r.tabs != nil {
			r.tabs.Close()
		}
	})
	master := "http://127.0.0.1:4100/" + strings.Repeat("0a", 32)
	got, err := r.swapEndpoint("ann", "webtab.open", map[string]any{"tab": "t1", "endpoint": master, "machine": "Mac mini"})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	here, _ := m["endpoint"].(string)
	if !strings.HasPrefix(here, "http://127.0.0.1:") || here == master || m["tab"] != "t1" || m["machine"] != "Mac mini" {
		t.Fatalf("swapped: %v", m)
	}
	if again, _ := r.swapEndpoint("ann", "webtab.mine", map[string]any{"tab": "t1", "endpoint": master}); again.(map[string]any)["endpoint"] != here {
		t.Fatalf("the same page has another endpoint: %v", again)
	}
	other := map[string]any{"endpoint": master, "tab": "t1"}
	if same, _ := r.swapEndpoint("ann", "task.show", other); same.(map[string]any)["endpoint"] != master {
		t.Fatalf("another call's answer changed: %v", same)
	}
	if none, _ := r.swapEndpoint("ann", "webtab.mine", map[string]any{"tab": nil, "endpoint": nil}); none.(map[string]any)["endpoint"] != nil {
		t.Fatalf("no tab: %v", none)
	}
}
