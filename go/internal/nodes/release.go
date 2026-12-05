package nodes

import (
	"strconv"
	"strings"
)

// Newer is whether release a is newer than b, each a release's dotted numbers (0.1.517) with any build stamp after "+" left out
// (0.1.516+1a2b3c4); false when either is not a release, as a checkout's bare sha is not.
func Newer(a, b string) bool {
	x, okA := release(a)
	y, okB := release(b)
	if !okA || !okB {
		return false
	}
	for i := range max(len(x), len(y)) {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p > q
		}
	}
	return false
}

func release(v string) ([]int, bool) {
	v, _, _ = strings.Cut(v, "+")
	v, _, _ = strings.Cut(v, "-") // a pre-release's numbers, as the app reads them
	if v == "" {
		return nil, false
	}
	parts := strings.Split(v, ".")
	out := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out[i] = n
	}
	return out, len(out) > 1
}

// AppVersions is every version the apps of the lent Macs online run or have ready, as their newest heartbeats say; with channel, only
// those of apps on that update channel (or not saying theirs), since another channel's numbers are never offered on this one.
func (r *Registry) AppVersions(channel string) []string {
	now := r.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, h := range r.beats {
		a := h.beat.App
		if a == nil || now.Sub(h.at) > OfflineAfter || channel != "" && a.Channel != "" && a.Channel != channel {
			continue
		}
		out = append(out, a.Version, a.Ready)
	}
	return out
}
