package sim

import (
	"math"
	"time"

	"golang.org/x/sys/unix"
)

// watch wakes a wait when an entry of a folder is added or removed, or a process it was given ends.
type watch struct {
	fds  []int // the folder's inotify, then a pidfd for each process
	gone bool  // a process it was given had ended already
}

func watchHolds(dir string) (*watch, error) {
	in, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	if _, err := unix.InotifyAddWatch(in, dir, unix.IN_CREATE|unix.IN_DELETE|unix.IN_MOVED_FROM|unix.IN_MOVED_TO); err != nil {
		unix.Close(in)
		return nil, err
	}
	return &watch{fds: []int{in}}, nil
}

// exit adds pid's end to what wakes the wait; a pid that cannot be watched wakes it at once, so the hold is read again.
func (w *watch) exit(pid int) {
	pfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		w.gone = true
		return
	}
	w.fds = append(w.fds, pfd)
}

func (w *watch) wait(d time.Duration) {
	deadline := time.Now().Add(d)
	polls := make([]unix.PollFd, len(w.fds))
	for i, fd := range w.fds {
		polls[i] = unix.PollFd{Fd: int32(fd), Events: unix.POLLIN}
	}
	if w.gone { // read the hold again soon: it may still list a process that has ended and is not yet reaped
		time.Sleep(min(d, time.Second))
		return
	}
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return
		}
		if _, err := unix.Poll(polls, int(min(left.Milliseconds()+1, math.MaxInt32))); err != unix.EINTR {
			return
		}
	}
}

func (w *watch) close() {
	for _, fd := range w.fds {
		unix.Close(fd)
	}
}
