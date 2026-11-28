package hlclient

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// restartingHome is a home whose daemon lock names a live process, as while a daemon stops or starts.
func restartingHome(t *testing.T) string {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "locks"), 0o755)
	os.WriteFile(filepath.Join(home, "locks", "daemon.lock"), []byte(fmt.Sprintf("%-16d\n", os.Getpid())), 0o600)
	return home
}

func TestACallWaitsForARestartingDaemonAndSaysSoOnce(t *testing.T) {
	_, to := serve(t, func(m map[string]any) string { return ok(m, `{"n":1}`) })
	var dials, told atomic.Int32
	c := &Client{Home: restartingHome(t), RestartWait: time.Minute, OnWait: func() { told.Add(1) }, Dial: func() (net.Conn, error) {
		if dials.Add(1) <= 3 {
			return nil, errNoDaemon
		}
		return to()
	}}
	got, err := c.Call("x", nil)
	if err != nil || got["n"] != float64(1) || told.Load() != 1 {
		t.Fatalf("got %v %v, told %d", got, err, told.Load())
	}
}

func TestAWriteDroppedByAStoppingDaemonIsAskedAgainUnderTheSameRequestID(t *testing.T) {
	var calls atomic.Int32
	d, to := serve(t, func(m map[string]any) string {
		if m["method"] == "hello" {
			return ok(m, `{}`)
		}
		if calls.Add(1) == 1 {
			return hangUp
		}
		return ok(m, `{"said":"done"}`)
	})
	c := &Client{Home: restartingHome(t), RestartWait: time.Minute, Dial: to}
	if done, said := c.Write("say", map[string]any{"to": "x"}); !done || said != "done" {
		t.Fatalf("write %v %q", done, said)
	}
	var ids []any
	for _, l := range d.lines {
		if l["method"] == "say" {
			ids = append(ids, l["params"].(map[string]any)["request_id"])
		}
	}
	if len(ids) != 2 || ids[0] != ids[1] {
		t.Fatalf("asked %v", ids)
	}
}

func TestADropWithNoDaemonComingBackIsTheDropAfterTheHandover(t *testing.T) {
	var dials atomic.Int32
	_, to := serve(t, func(m map[string]any) string {
		if m["method"] == "hello" {
			return ok(m, `{}`)
		}
		return hangUp
	})
	c := &Client{Home: t.TempDir(), RestartWait: time.Minute, Dial: func() (net.Conn, error) {
		if dials.Add(1) == 1 {
			return to()
		}
		return nil, errNoDaemon
	}}
	start := time.Now()
	_, err := c.Call("x", map[string]any{"request_id": "r1"})
	if took := time.Since(start); err != ErrNoReply || took < handover || took > handover+2*time.Second {
		t.Fatalf("got %v after %v", err, took)
	}
}

func TestADroppedCallWithoutARequestIDIsNotAskedAgain(t *testing.T) {
	var calls atomic.Int32
	_, to := serve(t, func(m map[string]any) string {
		if m["method"] == "hello" {
			return ok(m, `{}`)
		}
		calls.Add(1)
		return hangUp
	})
	c := &Client{Home: restartingHome(t), RestartWait: time.Minute, Dial: to}
	if _, err := c.Call("screen.act", nil); err != ErrNoReply || calls.Load() != 1 {
		t.Fatalf("got %v after %d asks", err, calls.Load())
	}
}
