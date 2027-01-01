package daemon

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

func TestLoginPathIsNotAvailableOnNetwork(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	daemon, err := Start(Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer daemon.Close()
	owner := rpc.Caller{Role: "owner", Kind: "device", Key: "owner"}
	_, err = daemon.newServer("network").Dispatch(owner, "test", "", "daemon.login_path", map[string]any{"path": "/new"})
	if err == nil {
		t.Fatal("network owner could update the local PATH")
	}
}

func TestLocalLoginPathRefreshesMasterDiscovery(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	daemon, err := Start(Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Auth: fakeAuth{key: "test-key"}})
	if err != nil {
		t.Fatal(err)
	}
	defer daemon.Close()
	if slices.Contains(daemon.ownLook().clis, "claude") {
		t.Fatal("CLI found before PATH update")
	}
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "claude"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	client, server := net.Pipe()
	defer client.Close()
	go func() { daemon.local.Serve(rpc.NewLineTransport(server), 0); server.Close() }()
	reader := bufio.NewReader(client)
	for _, request := range []map[string]any{
		{"jsonrpc": "2.0", "id": 1, "method": "hello", "params": map[string]any{"client": "test", "protocol": 1, "key": "test-key"}},
		{"jsonrpc": "2.0", "id": 2, "method": "daemon.login_path", "params": map[string]any{"path": folder}},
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
		if reply["error"] != nil {
			t.Fatalf("call: %v", reply)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(daemon.ownLook().clis, "claude") {
		if time.Now().After(deadline) {
			t.Fatal("master discovery was not refreshed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
