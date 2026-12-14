package github

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// PushSeat is what a push of a session's worktree runs as, the session's gh folder (GH_CONFIG_DIR) being dir under home: the seat of
// the person whose folder it is while they are connected here; false while they are not (the not-connected folder, a connection dropped
// since), so the push is not made and the branch never goes up as the machine's own git.
func PushSeat(home, dir string) (Seat, bool) {
	person := filepath.Base(dir)
	if d := Dir(home, person); d == "" || d != filepath.Clean(dir) {
		return Seat{}, false
	}
	w, ok := Connected(home, person)
	if !ok {
		return Seat{}, false
	}
	const connected = true
	return SeatAs(home, person, "", w, connected), true
}

// Environ is base (KEY=value entries) with s applied: what it unsets and sets dropped from base, its variables added, and its git
// settings after those base carries. A count of git settings git would refuse is dropped with them, so the seat's own still hold.
func (s Seat) Environ(base []string) []string {
	n := 0
	out := make([]string, 0, len(base)+len(s.Env)+2*len(s.Git)+1)
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		if k == "GIT_CONFIG_COUNT" {
			if c, err := strconv.Atoi(v); err == nil && c >= 0 {
				n = c
			} else {
				n = 0
			}
			continue
		}
		if _, set := s.Env[k]; set || slices.Contains(s.Unset, k) {
			continue
		}
		out = append(out, kv)
	}
	for _, k := range slices.Sorted(maps.Keys(s.Env)) {
		out = append(out, k+"="+s.Env[k])
	}
	for _, c := range s.Git {
		out = append(out, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n, c.Key), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n, c.Value))
		n++
	}
	if len(s.Git) > 0 || n > 0 {
		out = append(out, "GIT_CONFIG_COUNT="+strconv.Itoa(n))
	}
	return out
}
