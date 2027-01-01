package github

import (
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sys/unix"
)

// swappedNumbers remembers only swaps made by this process; folder locks order its use.
var swappedNumbers sync.Map

// lockPerson serializes changing or checking one person's connection across daemon processes.
func lockPerson(home, person string) (func(), error) {
	dir := filepath.Join(home, "locks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(dir, "github-"+person+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX); err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() { _ = unix.Flock(int(file.Fd()), unix.LOCK_UN); _ = file.Close() }, nil
}
