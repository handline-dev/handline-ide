//go:build !darwin

package runner

import (
	"os"
	"strings"
)

// bootID is this machine's boot id, which another boot changes.
func bootID() string {
	b, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b))
}

// OnBattery is false: only a Mac's power source is read.
func OnBattery() bool { return false }

func batteryUntil(<-chan struct{}) bool { return false }

// OnMeteredLink is "": only a Mac's network is read.
func OnMeteredLink() string { return "" }

func meteredUntil(<-chan struct{}) string { return "" }
