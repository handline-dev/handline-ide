package lock

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestATerminalHoldDoesNotNestAndEndsWithRelease(t *testing.T) {
	home := t.TempDir()
	h := TakeTerminal(home, "worker")
	if h == nil {
		t.Fatal("not taken")
	}
	if TakeTerminal(home, "worker") != nil {
		t.Fatal("a hold nested")
	}
	if TakeTerminal(home, "other") == nil {
		t.Fatal("another agent's terminal is free")
	}
	h.Release()
	if again := TakeTerminal(home, "worker"); again == nil {
		t.Fatal("not free after release")
	} else {
		again.Release()
	}
}

func TestReleaseUnlocksWhileTheFileStillHasAnotherReference(t *testing.T) {
	home := t.TempDir()
	hold := TakeSingleton(home, "worker")
	if hold == nil {
		t.Fatal("not taken")
	}
	t.Cleanup(hold.Release)
	duplicate, err := unix.Dup(int(hold.f.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(duplicate)

	hold.Release()
	next := TakeSingleton(home, "worker")
	if next == nil {
		t.Fatal("the duplicate descriptor kept the released lock held")
	}
	next.Release()
}

func TestSingletonRecordsItsHolder(t *testing.T) {
	home := t.TempDir()
	h := TakeSingleton(home, "daemon")
	if h == nil {
		t.Fatal("not taken")
	}
	if TakeSingleton(home, "daemon") != nil {
		t.Fatal("two daemons")
	}
	b, _ := os.ReadFile(filepath.Join(home, "locks", "daemon.lock"))
	if len(b) != pidWidth+1 {
		t.Fatalf("the pid is written at a fixed width: %q", b)
	}
	if want := fmt.Sprintf("%-*d\n", pidWidth, os.Getpid()); string(b) != want {
		t.Fatalf("the file names its holder: %q, want %q", b, want)
	}
	h.Release()
	if again := TakeSingleton(home, "daemon"); again == nil {
		t.Fatal("not free after release")
	} else {
		again.Release()
	}
}

func TestHolderIsTheLiveProcessTheFileNames(t *testing.T) {
	home := t.TempDir()
	if Holder(home, "daemon") != 0 {
		t.Fatal("a holder where none ever was")
	}
	h := TakeSingleton(home, "daemon")
	if got := Holder(home, "daemon"); got != os.Getpid() {
		t.Fatalf("holder %d, want %d", got, os.Getpid())
	}
	h.Release()
	os.WriteFile(filepath.Join(home, "locks", "daemon.lock"), []byte(fmt.Sprintf("%-*d\n", pidWidth, 1<<30)), 0o600)
	if Holder(home, "daemon") != 0 {
		t.Fatal("a pid that is gone holds nothing")
	}
	old := filepath.Join(home, "locks", "daemon.lock")
	os.WriteFile(old, []byte(fmt.Sprintf("%-*d\n", pidWidth, os.Getpid())), 0o600)
	past := time.Now().Add(-time.Hour)
	os.Chtimes(old, past, past)
	if Holder(home, "daemon") != 0 {
		t.Fatal("a process started after the file was written does not hold it")
	}
}

func TestAnUnattemptableLockIsNotTaken(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	if TakeSingleton(file, "daemon") != nil {
		t.Fatal("a lock taken where no folder can be made")
	}
}

func TestAliveIsTrueForAProcessThatExistsEvenIfAnotherUsersAndFalseOtherwise(t *testing.T) {
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		pid  int
		want bool
	}{
		{"this process", os.Getpid(), true},
		{"pid 1, another user's: kill says EPERM", 1, true},
		{"a child that exited and was reaped", gone.Process.Pid, false},
		{"pid 0 names the process group, not a process", 0, false},
		{"a negative pid names a group", -1, false},
	} {
		if got := Alive(c.pid); got != c.want {
			t.Errorf("%s (pid %d): Alive = %v, want %v", c.name, c.pid, got, c.want)
		}
	}
}
