// Package sysres reads the machine: its RAM, its load against its cores and the free space of a volume. What each process uses, and
// whose it is, is procload's.
package sysres

import (
	"context"
	"runtime"
	"syscall"
	"time"
)

// Machine is the whole machine; a figure that could not be read is 0.
type Machine struct {
	RAMTotal, RAMUsed, RAMFree int64
	Load1                      float64
	Cores                      int
	DiskFree, DiskTotal        int64
	// Pressure is how macOS judges the memory: 1 normal, PressureWarning, 4 critical; 0 elsewhere.
	Pressure int
}

// PressureWarning is the lowest Pressure at which the machine is short of memory.
const PressureWarning = 2

// Read measures this machine's RAM and load once; its cores are counted even when the rest cannot be read.
func Read() (Machine, error) {
	return ReadContext(context.Background())
}

// ReadContext measures the machine with a cancellable process read.
func ReadContext(ctx context.Context) (Machine, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	type result struct {
		machine Machine
		err     error
	}
	done := make(chan result, 1)
	go func() {
		m, err := thisMachine(ctx)
		done <- result{m, err}
	}()
	select {
	case got := <-done:
		got.machine.Cores = runtime.NumCPU()
		return got.machine, got.err
	case <-ctx.Done():
		return Machine{Cores: runtime.NumCPU()}, ctx.Err()
	}
}

// ReadUntil stops waiting when the caller shuts down, even when an operating-system read cannot be killed yet.
func ReadUntil(stop <-chan struct{}) (Machine, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ReadContext(ctx)
}

// Loop calls fn with the time now and then every every until stop is closed.
func Loop(stop <-chan struct{}, every time.Duration, fn func(now int64)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		fn(time.Now().Unix())
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

// StatfsFree is the free (to this user) and total bytes of the volume holding path.
func StatfsFree(path string) (int64, int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), int64(s.Blocks) * int64(s.Bsize), nil
}
