package procload

import (
	"strconv"
	"strings"
)

// clockTicks is USER_HZ, the unit of /proc's CPU times, fixed at 100 by the kernel's ABI.
const clockTicks = 100

// parseStat reads utime, stime, cutime and cstime from a /proc/<pid>/stat line, in seconds; the command in parentheses may hold
// spaces and parentheses, so the fields are counted from its last ')'.
func parseStat(line string) (own, reaped float64, ok bool) {
	i := strings.LastIndexByte(line, ')')
	if i < 0 {
		return 0, 0, false
	}
	f := strings.Fields(line[i+1:]) // f[0] is the state, field 3; utime is field 14
	if len(f) < 15 {
		return 0, 0, false
	}
	var t [4]float64
	for j := range t {
		v, err := strconv.ParseUint(f[11+j], 10, 64)
		if err != nil {
			return 0, 0, false
		}
		t[j] = float64(v) / clockTicks
	}
	return t[0] + t[1], t[2] + t[3], true
}
