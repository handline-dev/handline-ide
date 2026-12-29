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

// flaggedMetered is what `ifconfig -v` of one interface marks in its eflags line, the system's own word: MarkCellular for expensive
// (a phone's hotspot or tether), else MarkLowData for constrained (Low Data Mode), else "".
func flaggedMetered(ifconfig string) string {
	for _, line := range strings.Split(ifconfig, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "eflags=") {
			continue
		}
		switch {
		case strings.Contains(line, "EXPENSIVE"):
			return MarkCellular
		case strings.Contains(line, "CONSTRAINED"):
			return MarkLowData
		}
		return ""
	}
	return ""
}
