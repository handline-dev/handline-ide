package claudecode

import (
	"os"
	"strings"
)

// AllowHomeSocket lets a sandboxed agent connect to the daemon's socket: its path in sandbox.network.allowUnixSockets,
// once.
func (h Hooks) AllowHomeSocket() error {
	data, err := h.readObject()
	if err != nil {
		return err
	}
	if h.allowHomeSocket(data) {
		return h.write(data)
	}
	return nil
}

func (h Hooks) allowHomeSocket(data *Object) bool {
	network := data.block("sandbox").block("network")
	allowed, ok := network.vals["allowUnixSockets"].([]any)
	if !ok {
		allowed = []any{}
	}
	want := realpath(h.Socket)
	for _, e := range allowed {
		if s, ok := e.(string); ok && realpath(expandUser(s)) == want {
			return false
		}
	}
	network.Set("allowUnixSockets", append(allowed, h.Socket))
	return true
}

// expandUser is Path.expanduser for `~` and `~/...`.
func expandUser(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return home + p[1:]
}

// within is whether child is parent or under it.
func within(child, parent string) bool {
	return child == parent || strings.HasPrefix(child, strings.TrimSuffix(parent, "/")+"/")
}

// AllowHomeWrites lets a sandboxed agent write anywhere under the home: the home in
// sandbox.filesystem.allowWrite, in place of entries under it, and a denyWrite that is exactly the home taken out. A denyWrite on a
// parent guards more than the home: it stays, and is answered as a blocker for the founder to decide.
func (h Hooks) AllowHomeWrites() (changed bool, blockers []string, err error) {
	data, err := h.readObject()
	if err != nil {
		return false, nil, err
	}
	const ensureASCII = false
	before := Dumps(data, 0, ensureASCII)
	blockers = h.allowHomeWrites(data)
	if Dumps(data, 0, ensureASCII) == before {
		return false, blockers, nil
	}
	return true, blockers, h.write(data)
}

func (h Hooks) allowHomeWrites(data *Object) (blockers []string) {
	real := realpath(h.Home)
	fs := data.block("sandbox").block("filesystem")
	asPath := func(e any) (string, bool) {
		s, ok := e.(string)
		if !ok {
			return "", false
		}
		return realpath(expandUser(s)), true
	}
	list := func(k string) []any {
		l, _ := fs.vals[k].([]any)
		return l
	}
	var allow []any
	have := false
	for _, e := range list("allowWrite") {
		p, ok := asPath(e)
		if ok && within(p, real) && p != real {
			continue
		}
		have = have || (ok && p == real)
		allow = append(allow, e)
	}
	if !have {
		allow = append(allow, h.Home)
	}
	fs.Set("allowWrite", allow)
	if _, has := fs.Get("denyWrite"); has {
		var deny []any
		for _, e := range list("denyWrite") {
			if p, ok := asPath(e); !ok || p != real {
				deny = append(deny, e)
			}
		}
		if deny == nil {
			deny = []any{}
		}
		fs.Set("denyWrite", deny)
	}
	for _, e := range list("denyWrite") {
		if p, ok := asPath(e); ok && within(real, p) {
			blockers = append(blockers, e.(string))
		}
	}
	return blockers
}
