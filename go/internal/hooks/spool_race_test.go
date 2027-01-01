package hooks

import (
	"os"
	"syscall"
	"testing"
)

func TestAppendReopensAFileRenamedAfterOpening(t *testing.T) {
	home := t.TempDir()
	path := spoolPath(home)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Close()
	if err := syscall.Flock(int(locked.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Flock(int(locked.Fd()), syscall.LOCK_UN) }()
	done := make(chan error, 1)
	go func() { done <- appendSpoolLine(home, "new event\n", file) }()
	if err := os.Rename(path, ingesting(home)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ingesting(home)); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(locked.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new event\n" {
		t.Fatalf("spool=%q err=%v", data, err)
	}
}
