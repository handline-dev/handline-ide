package runner

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

type loginPathAuth struct{ agent bool }

func (auth loginPathAuth) AgentOf(int) string {
	if auth.agent {
		return "agent"
	}
	return ""
}
func (loginPathAuth) FounderKeyOK(key string) bool { return key == "test-key" }
func (loginPathAuth) SessionsReadable() error      { return nil }

func TestLoginPathRefreshesRunnerDiscovery(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	poor := t.TempDir()
	t.Setenv("PATH", poor)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	runner, err := Start(Config{Home: t.TempDir(), Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: loginPathAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if slices.Contains(runner.has().CLIs, "claude") {
		t.Fatal("CLI found before PATH update")
	}
	client, server := net.Pipe()
	defer client.Close()
	go func() { runner.local.Serve(rpc.NewLineTransport(server), 0); server.Close() }()
	reader := bufio.NewReader(client)
	call := func(id int, method string, params map[string]any) map[string]any {
		t.Helper()
		request, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := client.Write(append(request, '\n')); err != nil {
			t.Fatal(err)
		}
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var reply map[string]any
		if err := json.Unmarshal(line, &reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	call(1, "hello", map[string]any{"client": "test", "protocol": 1, "key": "test-key"})
	if reply := call(2, "daemon.login_path", map[string]any{"path": bin}); reply["error"] != nil {
		t.Fatalf("call: %v", reply)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(runner.has().CLIs, "claude") {
		if time.Now().After(deadline) {
			t.Fatal("discovery was not refreshed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLoginPathRejectsAgentsAndAnonymousCallers(t *testing.T) {
	for _, test := range []struct {
		name  string
		agent bool
		key   string
	}{
		{"anonymous", false, ""},
		{"agent with founder key", true, "test-key"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
			t.Setenv("HANDLINE_AGENT", "")
			original := t.TempDir()
			t.Setenv("PATH", original)
			runner, err := Start(Config{Home: t.TempDir(), Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: loginPathAuth{agent: test.agent}})
			if err != nil {
				t.Fatal(err)
			}
			defer runner.Close()
			client, server := net.Pipe()
			defer client.Close()
			go func() { runner.local.Serve(rpc.NewLineTransport(server), 123); server.Close() }()
			reader := bufio.NewReader(client)
			for _, request := range []map[string]any{
				{"jsonrpc": "2.0", "id": 1, "method": "hello", "params": map[string]any{"client": "test", "protocol": 1, "key": test.key}},
				{"jsonrpc": "2.0", "id": 2, "method": "daemon.login_path", "params": map[string]any{"path": "/new"}},
			} {
				encoded, _ := json.Marshal(request)
				if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
					t.Fatal(err)
				}
				if _, err := client.Write(append(encoded, '\n')); err != nil {
					t.Fatal(err)
				}
				line, err := reader.ReadBytes('\n')
				if err != nil {
					t.Fatal(err)
				}
				var reply map[string]any
				if err := json.Unmarshal(line, &reply); err != nil {
					t.Fatal(err)
				}
				if request["id"] == 2 && reply["error"] == nil {
					t.Fatalf("accepted: %v", reply)
				}
			}
			if os.Getenv("PATH") != original {
				t.Fatal("refused call changed PATH")
			}
		})
	}
}
