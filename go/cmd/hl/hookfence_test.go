package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/pairsock/pairsocktest"
)

const noDaemon = false

func TestHookHoldsItsFenceUntilTheEventIsSpooled(t *testing.T) {
	r := hookRig(t, noDaemon)
	cmd := exec.Command(r.hl, "hook", "UserPromptSubmit")
	cmd.Dir = r.root
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HANDLINE_TEST_ROOT=" + r.root, "HANDLINE_HOME=" + r.home, "HANDLINE_AGENT=a.one"}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	end := time.Now().Add(5 * time.Second)
	for {
		hold := lock.TryHookFence(r.home, "a.one")
		if hold == nil {
			break
		}
		hold.Release()
		if time.Now().After(end) {
			t.Fatal("hook never took its fence")
		}
		time.Sleep(10 * time.Millisecond)
	}
	before := time.Now().UnixMicro()
	if _, err := io.WriteString(stdin, `{"session_id":"s","hook_us":1}`); err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	hold := lock.TryHookFence(r.home, "a.one")
	if hold == nil {
		t.Fatal("hook kept its fence after exiting")
	}
	hold.Release()
	if _, err := os.Stat(filepath.Join(r.home, "hook-spool.jsonl")); err != nil {
		t.Fatal(err)
	}
	q, err := storetest.OpenAt(t, paths.DBFile(r.home))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	recorder := &hooks.Recorder{DB: q, Home: r.home, Log: t.Logf}
	if _, err := recorder.Ingest(); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := q.QueryRow("SELECT payload FROM events WHERE agent='a.one' AND kind='UserPromptSubmit'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var event struct {
		HookUS int64 `json:"hook_us"`
	}
	if err := json.Unmarshal([]byte(raw), &event); err != nil || event.HookUS < before || event.HookUS > time.Now().UnixMicro() {
		t.Fatalf("stored stamp=%d err=%v", event.HookUS, err)
	}
}

func TestPermissionHookReleasesItsFenceBeforeWaiting(t *testing.T) {
	r := hookRig(t, noDaemon)
	listener := pairsocktest.NewListener()
	t.Cleanup(func() { listener.Close() })
	control, err := listener.Control()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close() })
	asked, release := make(chan struct{}), make(chan struct{})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				scan := bufio.NewScanner(conn)
				for scan.Scan() {
					var call struct {
						ID     json.RawMessage `json:"id"`
						Method string          `json:"method"`
					}
					if json.Unmarshal(scan.Bytes(), &call) != nil {
						return
					}
					if call.Method == "permission.ask" {
						close(asked)
						<-release
					}
					_, _ = fmt.Fprintf(conn, `{"jsonrpc":"2.0","id":%s,"result":{}}`+"\n", call.ID)
				}
			}()
		}
	}()
	cmd := exec.Command(r.hl, "hook", "PermissionRequest")
	cmd.Dir = r.root
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HANDLINE_TEST_ROOT=" + r.root, "HANDLINE_HOME=" + r.home, "HANDLINE_AGENT=a.one", "HANDLINE_DAEMON_FD=3"}
	cmd.ExtraFiles = []*os.File{control}
	cmd.Stdin = strings.NewReader(`{"session_id":"s","tool_name":"Bash","tool_input":{"command":"test"}}`)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		close(release)
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("permission question did not arrive")
	}
	hold := lock.TryHookFence(r.home, "a.one")
	close(release)
	if hold == nil {
		t.Fatal("permission question retained the hook fence")
	}
	hold.Release()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
