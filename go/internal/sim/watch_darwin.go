package sim

import (
	"time"

	"golang.org/x/sys/unix"
)

// watch wakes a wait when an entry of a folder is added or removed, or a process it was given ends.
type watch struct {
	dir, kq int
	gone    bool // a process it was given had ended already
}

func watchHolds(dir string) (*watch, error) {
	fd, err := unix.Open(dir, unix.O_EVTONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	kq, err := unix.Kqueue()
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	ev := make([]unix.Kevent_t, 1)
	unix.SetKevent(&ev[0], fd, unix.EVFILT_VNODE, unix.EV_ADD|unix.EV_CLEAR)
	ev[0].Fflags = unix.NOTE_WRITE
	if _, err := unix.Kevent(kq, ev, nil, nil); err != nil {
		unix.Close(fd)
		unix.Close(kq)
		return nil, err
	}
	return &watch{dir: fd, kq: kq}, nil
}

// exit adds pid's end to what wakes the wait; a pid that cannot be watched wakes it at once, so the hold is read again.
func (w *watch) exit(pid int) {
	ev := make([]unix.Kevent_t, 1)
	unix.SetKevent(&ev[0], pid, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_ONESHOT)
	ev[0].Fflags = unix.NOTE_EXIT
	if _, err := unix.Kevent(w.kq, ev, nil, nil); err != nil {
		w.gone = true
	}
}

func (w *watch) wait(d time.Duration) {
	deadline := time.Now().Add(d)
	got := make([]unix.Kevent_t, 1)
	if w.gone { // read the hold again soon: it may still list a process that has ended and is not yet reaped
		time.Sleep(min(d, time.Second))
		return
	}
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return
		}
		ts := unix.NsecToTimespec(int64(left))
		if _, err := unix.Kevent(w.kq, nil, got, &ts); err != unix.EINTR {
			return
		}
	}
}

func (w *watch) close() {
	unix.Close(w.kq)
	unix.Close(w.dir)
}
