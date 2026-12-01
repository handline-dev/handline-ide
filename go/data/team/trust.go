package team

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
)

// Standing consent for folders: which folders hl may answer the vendor's trust prompt for, on the
// founder's own say-so, never inferred from the roster. The declared roots live in the protected store, which no agent can
// write.

const (
	trustNS   = "trust"
	rootsFile = "roots.json"
)

// Trust is the standing consent of one home.
type Trust struct {
	Home  string
	Store *protected.Store
}

// NewTrust is the consent kept for home.
func NewTrust(home string) *Trust { return &Trust{Home: home, Store: protected.New(home)} }

// roots is the stored list as it is, order and keys kept; none when it is missing, unreadable or not a list.
func (t *Trust) roots() []any {
	raw, ok := t.Store.Get(trustNS, rootsFile)
	if !ok {
		return nil
	}
	v, err := decodeOrdered(raw)
	if err != nil {
		return nil
	}
	list, _ := v.([]any)
	return list
}

// ListRoots is every declared root's text, in order.
func (t *Trust) ListRoots() []string {
	var out []string
	for _, r := range t.roots() {
		if o, ok := r.(*jobj); ok {
			if s, ok := o.vals["root"].(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func (t *Trust) save(rows []any) error { return t.Store.Put(trustNS, rootsFile, encodeIndent(rows)) }

func expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return filepath.Join(paths.UserHome(), strings.TrimPrefix(p, "~"))
	}
	return p
}

// resolved is the canonical form a root is stored and matched under: symlinks resolved as far as the path exists. ok is false
// when it cannot be resolved. One function so IsDeclared and Remove can never disagree about what a root's own spelling is.
func resolved(path string) (string, bool) {
	abs, err := filepath.Abs(expand(path))
	if err != nil {
		return "", false
	}
	rest := ""
	for cur := abs; ; cur = filepath.Dir(cur) {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest), true
		}
		if filepath.Dir(cur) == cur {
			return filepath.Clean(abs), true
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
}

func inside(root, target string) bool {
	return target == root || strings.HasPrefix(target, strings.TrimSuffix(root, "/")+"/")
}

// IsDeclared is whether path is inside a root the founder has declared, or one of its worktrees.
func (t *Trust) IsDeclared(path string) bool {
	target, ok := resolved(path)
	if !ok {
		return false
	}
	for _, root := range t.ListRoots() {
		if r, ok := resolved(root); ok && inside(r, target) {
			return true
		}
	}
	return false
}

// Enact is the founder adding a root directly.
func (t *Trust) Enact(root, why string) (bool, string) {
	res, ok := resolved(root)
	if !ok {
		res = expand(root)
	}
	if t.IsDeclared(res) {
		return false, res + " is already inside a declared root"
	}
	why = strings.TrimSpace(why)
	if why == "" {
		why = "added by the founder"
	}
	row := newJobj()
	row.set("root", res)
	row.set("why", why)
	row.set("added_by", protected.Human)
	row.set("added_at", jsonInt(time.Now().Unix()))
	if err := t.save(append(t.roots(), row)); err != nil {
		return false, err.Error()
	}
	return true, res + " is now a declared root"
}
