package team

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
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
	mcpFile   = "mcp_servers.json"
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

func entryHash(entry any) string {
	h := sha256.Sum256([]byte(encodeSorted(entry)))
	return hex.EncodeToString(h[:])[:16]
}

// MCPServers are the servers a folder's .mcp.json names, as {name: hash of its whole entry (the command, args and environment
// included)}; empty when there is no readable file.
func MCPServers(folder string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(expand(folder), ".mcp.json"))
	if err != nil {
		return out
	}
	v, err := decodeOrdered(string(b))
	if err != nil {
		return out
	}
	o, ok := v.(*jobj)
	if !ok {
		return out
	}
	servers, ok := o.vals["mcpServers"].(*jobj)
	if !ok {
		return out
	}
	for _, k := range servers.keys {
		out[k] = entryHash(servers.vals[k])
	}
	return out
}

func (t *Trust) approvedMCP() map[string]bool {
	out := map[string]bool{}
	raw, ok := t.Store.Get(trustNS, mcpFile)
	if !ok || raw == "" {
		return out
	}
	v, err := decodeOrdered(raw)
	if err != nil {
		return out
	}
	list, _ := v.([]any)
	for _, x := range list {
		if s, ok := x.(string); ok {
			out[s] = true
		}
	}
	return out
}

// MCPApproved are the servers in a folder's .mcp.json a launch may enable without the vendor asking: the folder is under a
// declared root and the founder approved that server's entry as it is now. An agent can write the file in its desk, so a
// name alone is never enough.
func (t *Trust) MCPApproved(folder string) []string {
	out := []string{}
	if !t.IsDeclared(folder) {
		return out
	}
	done := t.approvedMCP()
	for n, h := range MCPServers(folder) {
		if done[n+":"+h] {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// MCPUnapproved are the servers MCPApproved leaves to the vendor's own question.
func (t *Trust) MCPUnapproved(folder string) []string {
	approved := map[string]bool{}
	for _, n := range t.MCPApproved(folder) {
		approved[n] = true
	}
	out := []string{}
	for n := range MCPServers(folder) {
		if !approved[n] {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// ApproveMCP is the founder approving every server in a folder's .mcp.json as it reads now, by content.
func (t *Trust) ApproveMCP(folder string) (bool, string) {
	if !t.IsDeclared(folder) {
		return false, folder + " is not inside a declared root; `hl trust add` it first"
	}
	servers := MCPServers(folder)
	if len(servers) == 0 {
		return false, folder + " has no readable .mcp.json with servers"
	}
	keep := t.approvedMCP()
	names := make([]string, 0, len(servers))
	for n, h := range servers {
		keep[n+":"+h] = true
		names = append(names, n)
	}
	list := make([]string, 0, len(keep))
	for k := range keep {
		list = append(list, k)
	}
	sort.Strings(list)
	arr := make([]any, len(list))
	for i, x := range list {
		arr[i] = x
	}
	if err := t.Store.Put(trustNS, mcpFile, encodeCompactSpaced(arr)); err != nil {
		return false, err.Error()
	}
	sort.Strings(names)
	return true, "approved: " + strings.Join(names, ", ")
}

// encodeCompactSpaced is a JSON list with ", " between items, each item compact.
func encodeCompactSpaced(list []any) string {
	parts := make([]string, len(list))
	for i, x := range list {
		var b strings.Builder
		writeValue(&b, x)
		parts[i] = b.String()
	}
	return "[" + strings.Join(parts, ", ") + "]"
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
