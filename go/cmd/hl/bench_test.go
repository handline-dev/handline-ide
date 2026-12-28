//go:build bench && fakes

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	_ "github.com/handline/handline/go/agentctl/agent/fake"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/lock"
)

func TestOfflineBenchLoginRequiresStoppedDaemon(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	config := filepath.Join(home, "accounts", "fake-test", ".fake")
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(config), "vendor"), []byte("fake"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "logged-out"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	hold := lock.TakeSingleton(home, "daemon")
	if hold == nil {
		t.Fatal("could not take daemon lock")
	}
	if err := offlineLogin(home, "", "fake-test"); err == nil {
		t.Fatal("login ran while daemon held its lock")
	}
	hold.Release()
	if err := offlineLogin(home, "", "fake-test"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(config, "logged-out")); !os.IsNotExist(err) {
		t.Fatalf("logged-out marker: %v", err)
	}
	if _, err := os.Stat(filepath.Join(config, "credential")); err != nil {
		t.Fatal(err)
	}
}

func TestBenchDoorReadsAndDialsTheJoinedMaster(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_BENCH_NET", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err == nil {
			_ = conn.Close()
		}
	}))
	home := t.TempDir()
	addr := strings.TrimPrefix(server.URL, "http://")
	if err := joined.Keep(home, joined.Master{Addrs: []string{addr}, Token: "test-token"}); err != nil {
		t.Fatal(err)
	}
	result, err := inspectBenchDoor(home, true)
	if err != nil || result.Addr != addr || result.FP != "" || result.Error != "" {
		t.Fatalf("door: %+v, %v", result, err)
	}
	server.Close()
	result, err = inspectBenchDoor(home, true)
	if err != nil || result.Error == "" {
		t.Fatalf("closed door: %+v, %v", result, err)
	}
}
