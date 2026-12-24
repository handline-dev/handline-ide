package runner

import (
	"regexp"
	"strings"
)

var nwiInterface = regexp.MustCompile(`(?m)^\s+(\S+) : flags`)

// primaryInterface is the interface the Mac prefers for traffic, from `scutil --nwi`: the first it lists that is not a tunnel or
// loopback, "" when none.
func primaryInterface(nwi string) string {
	for _, m := range nwiInterface.FindAllStringSubmatch(nwi, -1) {
		if name := m[1]; !strings.HasPrefix(name, "utun") && !strings.HasPrefix(name, "lo") {
			return name
		}
	}
	return ""
}

// flaggedMetered is whether `ifconfig -v` of one interface marks it expensive or constrained in its eflags line: the system's own
// word for a phone's hotspot or tether, and for Low Data Mode.
func flaggedMetered(ifconfig string) bool {
	for _, line := range strings.Split(ifconfig, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "eflags=") {
			return strings.Contains(line, "EXPENSIVE") || strings.Contains(line, "CONSTRAINED")
		}
	}
	return false
}
