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

// Release is version's release without its build stamp (0.1.517 of 0.1.517+1a2b3c4), the Mac app's version of that build; "" for a
// version that is not a release, as a checkout's is not.
func Release(version string) string {
	if _, ok := release(version); !ok {
		return ""
	}
	v, _, _ := strings.Cut(version, "+")
	return v
}

// AppVersions is the version the app of each lent Mac online runs, as its newest heartbeat says.
func (r *Registry) AppVersions() []string {
	r.mu.Lock()
	apps := map[string]string{}
	for node, h := range r.beats {
		if a := h.beat.App; a != nil && a.Version != "" {
			apps[node] = a.Version
		}
	}
	r.mu.Unlock()
	var out []string
	for node, v := range apps {
		if r.State(node).Up {
			out = append(out, v)
		}
	}
	return out
}
