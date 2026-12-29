package runner

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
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
func OnBattery() bool {
	out, err := exec.Command("pmset", "-g", "ps").Output()
	return err == nil && strings.Contains(string(out), "'Battery Power'")
}

// probeLimit is how long a look at the power source or the input may take.
const probeLimit = 5 * time.Second

// HasBattery is whether this Mac has a battery at all: a laptop (pmset -g ps).
func HasBattery() bool {
	ctx, cancel := context.WithTimeout(context.Background(), probeLimit)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pmset", "-g", "ps").Output()
	return err == nil && strings.Contains(string(out), "InternalBattery")
}

var hidIdle = regexp.MustCompile(`"HIDIdleTime" = (\d+)`)

// InputIdle is how many seconds since a person last used this Mac's keyboard, mouse or trackpad; false when it could not be read.
func InputIdle() (int64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), probeLimit)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ioreg", "-r", "-c", "IOHIDSystem", "-k", "HIDIdleTime", "-d", "1").Output()
	if err != nil {
		return 0, false
	}
	m := hidIdle.FindSubmatch(out)
	if m == nil {
		return 0, false
	}
	ns, err := strconv.ParseInt(string(m[1]), 10, 64)
	return ns / 1e9, err == nil
}

// OnMeteredLink is the mark on the Mac's main network (flaggedMetered): the system's expensive or constrained mark of its interface
// (ifconfig -v), which is what Network.framework's path reports. "" when it carries none or could not be read.
func OnMeteredLink() string {
	ctx, cancel := context.WithTimeout(context.Background(), probeLimit)
	defer cancel()
	nwi, err := exec.CommandContext(ctx, "scutil", "--nwi").Output()
	if err != nil {
		return ""
	}
	name := primaryInterface(string(nwi))
	if name == "" {
		return ""
	}
	out, err := exec.CommandContext(ctx, "ifconfig", "-v", name).Output()
	if err != nil {
		return ""
	}
	return flaggedMetered(string(out))
}
