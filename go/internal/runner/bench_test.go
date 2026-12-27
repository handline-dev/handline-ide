//go:build bench && fakes

package runner

import (
	"os"
	"path/filepath"
	"testing"

	_ "github.com/handline/handline/go/agentctl/agent/fake"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestBenchAccountFaultUsesRunnerHome(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Setenv("HANDLINE_HOME", home)
	config := filepath.Join(home, "accounts", "fake-test", ".fake")
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(config), "vendor"), []byte("fake"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "credential"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got := LoggedInAccounts(home); len(got) != 1 || got[0].Name != "fake-test" {
		t.Fatalf("before logout: %+v", got)
	}
	server := rpc.NewServer(fakeAuth{}, "", 0, "local", t.Logf)
	if testAccountFault == nil {
		t.Fatal("bench registration absent")
	}
	testAccountFault(server, home)
	forwarded := false
	server.Fallback = func(*rpc.Conn, string, map[string]any) (any, error) { forwarded = true; return nil, nil }
	owner := rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}
	if _, err := server.Dispatch(owner, "hl", "", "bench.account_fault", map[string]any{"account": "fake-test", "fault": "logout", "request_id": "one"}); err != nil {
		t.Fatal(err)
	}
	if forwarded {
		t.Fatal("fault was forwarded")
	}
	if _, err := os.Stat(filepath.Join(config, "logged-out")); err != nil {
		t.Fatal(err)
	}
	if got := LoggedInAccounts(home); len(got) != 0 {
		t.Fatalf("after logout: %+v", got)
	}
	if err := os.MkdirAll(filepath.Join(home, "accounts", "real"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Dispatch(owner, "hl", "", "bench.account_fault", map[string]any{"account": "real", "fault": "logout", "request_id": "two"}); err == nil {
		t.Fatal("non-fake account accepted")
	}
}
