package macask

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A held command runs until its holder lets go, ends the read when it ends on its own, and is gone after a cancel: never orphaned.
func TestAHeldCommandLivesAsLongAsItsHolder(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())
	out, wait, err := held(ctx, "/bin/sh", "-c", `echo $$ > "$1"; echo up; exec sleep 30`, "sh", pidFile)
	if err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 3)
	if _, err := io.ReadFull(out, line); err != nil || string(line) != "up\n" {
		t.Fatalf("the command did not start: %q %v", line, err)
	}
	time.Sleep(300 * time.Millisecond) // it still runs: the job that holds it did not read its stdin as closed
	b, _ := os.ReadFile(pidFile)
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if pid == 0 || syscall.Kill(pid, 0) != nil {
		t.Fatalf("the command ended while held: pid %d", pid)
	}
	cancel()
	_, _ = io.Copy(io.Discard, out)
	_ = wait()
	for i := 0; syscall.Kill(pid, 0) == nil; i++ {
		if i > 50 {
			t.Fatal("the command outlived its holder")
		}
		time.Sleep(100 * time.Millisecond)
	}

	out, wait, err = held(context.Background(), "/bin/sh", "-c", "echo bye")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan []byte)
	go func() { b, _ := io.ReadAll(out); done <- b }()
	select {
	case b := <-done:
		if string(b) != "bye\n" {
			t.Fatalf("read %q", b)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a command that ended on its own did not end the read")
	}
	_ = wait()
}
