package runner

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// bootID is when this machine last started, which another boot changes.
func bootID() string {
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return ""
	}
	return fmt.Sprint(tv.Sec)
}

// OnBattery is whether this Mac draws from its battery now (pmset -g ps).
func OnBattery() bool { return batteryUntil(nil) }

func batteryUntil(stop <-chan struct{}) bool {
	return probeValue(stop, func(ctx context.Context) bool {
		cmd := exec.CommandContext(ctx, "pmset", "-g", "ps")
		cmd.WaitDelay = time.Second
		out, err := cmd.Output()
		return err == nil && strings.Contains(string(out), "'Battery Power'")
	})
}

// OnMeteredLink is the mark on the Mac's main network (flaggedMetered): the system's expensive or constrained mark of its interface
// (ifconfig -v), which is what Network.framework's path reports. "" when it carries none or could not be read.
func OnMeteredLink() string { return meteredUntil(nil) }

func meteredUntil(stop <-chan struct{}) string {
	return probeValue(stop, func(ctx context.Context) string {
		return meteredRead(ctx)
	})
}

func meteredRead(ctx context.Context) string {
	cmd := exec.CommandContext(ctx, "scutil", "--nwi")
	cmd.WaitDelay = time.Second
	nwi, err := cmd.Output()
	if err != nil {
		return ""
	}
	name := primaryInterface(string(nwi))
	if name == "" {
		return ""
	}
	cmd = exec.CommandContext(ctx, "ifconfig", "-v", name)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return flaggedMetered(string(out))
}
