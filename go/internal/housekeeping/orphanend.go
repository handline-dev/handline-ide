package housekeeping

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/scheduler/procload"
)

// kill ends a tree a person stops, or one the sweep ends where no End says otherwise.
func (o *Orphans) kill(t Thing) error {
	if o.Kill != nil {
		return o.Kill(t)
	}
	const confirm = false
	return o.terminate(t, confirm)
}

func (o *Orphans) sweepKill(t Thing) error {
	if o.Kill != nil {
		return o.Kill(t)
	}
	const confirm = true
	return o.terminate(t, confirm)
}

// terminate ends a tree: a simulator by shutting its device down, anything else by a SIGTERM to every member and a SIGKILL to those
// still there a moment later.
func (o *Orphans) terminate(t Thing, confirm bool) error {
	if program(t.Procs[0]) == "launchd_sim" {
		udid := simulatorUDID(t.Procs[0].Cmd)
		if udid == "" {
			return errors.New("its device cannot be told")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return exec.CommandContext(ctx, "xcrun", "simctl", "shutdown", udid).Run()
	}
	var failed []error
	signalled := false
	procs, err := stillThose(t.Procs)
	if err != nil {
		return err
	}
	if confirm && len(procs) == 0 {
		return errors.New("the processes already ended")
	}
	for _, p := range procs {
		if err := syscall.Kill(p.PID, syscall.SIGTERM); err == nil {
			signalled = true
		} else if !errors.Is(err, syscall.ESRCH) {
			failed = append(failed, err)
		}
	}
	select {
	case <-o.Done:
	case <-time.After(2 * time.Second):
	}
	if procs, err = stillThose(procs); err != nil {
		return errors.Join(append(failed, err)...)
	}
	for _, p := range procs {
		if !confirm && syscall.Kill(p.PID, 0) != nil {
			continue
		}
		if err := syscall.Kill(p.PID, syscall.SIGKILL); err == nil {
			signalled = true
		} else if !errors.Is(err, syscall.ESRCH) {
			failed = append(failed, err)
		}
	}
	if confirm {
		if err := o.waitEnded(procs); err != nil {
			failed = append(failed, err)
		}
		if !signalled {
			failed = append(failed, errors.New("no process was ended"))
		}
	}
	return errors.Join(failed...)
}

// waitEnded confirms that the processes which needed SIGKILL really went away.
func (o *Orphans) waitEnded(procs []procload.Proc) error {
	until := time.NewTimer(2 * time.Second)
	defer until.Stop()
	for len(procs) > 0 {
		var err error
		if procs, err = stillThose(procs); err != nil {
			return err
		}
		if len(procs) == 0 {
			return nil
		}
		select {
		case <-o.Done:
			return errors.New("daemon stopped before the processes ended")
		case <-until.C:
			return errors.New("the processes did not end")
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// stillThose is which of procs run as the same process now, by when each began: a pid seen at a sample may be another's since.
func stillThose(procs []procload.Proc) ([]procload.Proc, error) {
	if len(procs) == 0 {
		return nil, nil
	}
	pids := make([]string, len(procs))
	for i, p := range procs {
		pids[i] = strconv.Itoa(p.PID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-o", "pid=,lstart=", "-p", strings.Join(pids, ","))
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if exit := (*exec.ExitError)(nil); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) { // 1: none of them runs
		return nil, err
	}
	began := map[int]int64{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 6 {
			continue
		}
		pid, e1 := strconv.Atoi(f[0])
		start, e2 := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(f[1:], " "), time.Local)
		if e1 == nil && e2 == nil {
			began[pid] = start.Unix()
		}
	}
	return slices.DeleteFunc(slices.Clone(procs), func(p procload.Proc) bool { return began[p.PID] != p.Start }), nil
}

// simulatorUDID is the device in a launchd_sim's command line (.../CoreSimulator/Devices/<udid>/...).
func simulatorUDID(cmd string) string {
	_, rest, ok := strings.Cut(cmd, "/CoreSimulator/Devices/")
	if !ok {
		return ""
	}
	udid, _, ok := strings.Cut(rest, "/")
	if !ok {
		return ""
	}
	return udid
}

// lsofCwd is the working directory of a process, "" when it cannot be read.
func lsofCwd(ctx context.Context, pid int) string {
	cmd := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-Fn", "-p", strconv.Itoa(pid))
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") {
			return line[1:]
		}
	}
	return ""
}
