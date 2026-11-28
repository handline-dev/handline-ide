package daemon

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The media a LAN address's interface is, as connection.addresses tells it; "" is neither or not known.
const (
	mediumWiFi     = "wifi"
	mediumEthernet = "ethernet"
)

// portMedium is the medium of a macOS hardware port by its name: Wi-Fi (AirPort on older systems), or a port whose name says Ethernet or
// LAN (a USB adapter's "USB 10/100/1000 LAN"); anything else, a Thunderbolt Bridge among them, is "".
func portMedium(port string) string {
	switch {
	case port == "Wi-Fi" || port == "AirPort":
		return mediumWiFi
	case strings.Contains(port, "Ethernet") || strings.Contains(port, "LAN"):
		return mediumEthernet
	}
	return ""
}

// hardwarePorts reads `networksetup -listallhardwareports`: each device's medium, by its device name (en0).
func hardwarePorts(out string) map[string]string {
	media := map[string]string{}
	port := ""
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if v, ok := strings.CutPrefix(line, "Hardware Port: "); ok {
			port = v
		} else if v, ok := strings.CutPrefix(line, "Device: "); ok && port != "" {
			if m := portMedium(port); m != "" {
				media[v] = m
			}
			port = ""
		}
	}
	return media
}

// sysMedium is a Linux interface's medium from /sys/class/net under root: wifi with a phy80211 or wireless entry, ethernet for a card
// (a device entry, no bridge or bonding) whose type is 1 (ARPHRD_ETHER), else "": a docker or libvirt bridge is type 1 too.
func sysMedium(root, iface string) string {
	dir := filepath.Join(root, iface)
	has := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
	if has("phy80211") || has("wireless") {
		return mediumWiFi
	}
	if !has("device") || has("bridge") || has("bonding") {
		return ""
	}
	if b, err := os.ReadFile(filepath.Join(dir, "type")); err == nil && strings.TrimSpace(string(b)) == "1" {
		return mediumEthernet
	}
	return ""
}

// listPorts runs networksetup; a test stands in for it. A run that fails reads as no ports: every LAN address's medium is then null.
var listPorts = func() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "networksetup", "-listallhardwareports").Output()
	return string(out)
}

// macPorts keeps networksetup's answer a minute, as the address list is read every few seconds.
var macPorts struct {
	mu    sync.Mutex
	media map[string]string
	at    time.Time
}

// mediumFor is a connection.addresses row's medium: its interface's for a LAN address, else ""; a test stands in for it.
var mediumFor = func(a netAddress) string {
	if a.Kind != kindLAN {
		return ""
	}
	return mediumOf(a.Iface)
}

// mediumOf is the medium of a LAN interface on this machine, "" when it is neither Wi-Fi nor Ethernet or cannot be told. Only the read
// of connection.addresses asks it, never the doors.
func mediumOf(iface string) string {
	switch runtime.GOOS {
	case "darwin":
		macPorts.mu.Lock()
		defer macPorts.mu.Unlock()
		if macPorts.media == nil || time.Since(macPorts.at) >= time.Minute {
			macPorts.media, macPorts.at = hardwarePorts(listPorts()), time.Now()
		}
		return macPorts.media[iface]
	case "linux":
		return sysMedium("/sys/class/net", iface)
	}
	return ""
}
