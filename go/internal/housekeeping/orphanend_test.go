package housekeeping

import (
	"io"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/scheduler/procload"
)

func TestTerminateConfirmsItsChildEnded(t *testing.T) {
	child := exec.Command("sh", "-c", "trap '' TERM; printf ready; exec sleep 60")
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = child.Wait(); close(done) }()
	t.Cleanup(func() { _ = child.Process.Kill() })
	ready := make([]byte, len("ready"))
	if _, err := io.ReadFull(output, ready); err != nil || string(ready) != "ready" {
		t.Fatalf("child did not become ready: %q %v", ready, err)
	}
	out, err := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(child.Process.Pid)).Output()
	if err != nil {
		t.Fatal(err)
	}
	start, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.TrimSpace(string(out)), time.Local)
	if err != nil {
		t.Fatal(err)
	}
	thing := Thing{Procs: []procload.Proc{{PID: child.Process.Pid, Start: start.Unix(), Cmd: "sleep"}}}
	stopped := make(chan struct{})
	close(stopped)
	if err := (&Orphans{Done: stopped}).waitEnded(thing.Procs); err == nil {
		t.Fatal("a process that still runs was reported as ended")
	}
	const confirm = true
	if err := (&Orphans{}).terminate(thing, confirm); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("child did not end")
	}
	if err := (&Orphans{}).terminate(thing, confirm); err == nil {
		t.Fatal("an already-ended process was reported as stopped")
	}
	if err := (&Orphans{Done: stopped}).kill(thing); err != nil {
		t.Fatalf("manual stop of an already-ended process changed: %v", err)
	}
}
