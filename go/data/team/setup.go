package team

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// The kinds of a person's own setup (setup.scan), in the order a card lists them.
const (
	SetupInstructions = "instructions"
	SetupSkills       = "skills"
	SetupCommands     = "commands"
	SetupSubagents    = "subagents"
	SetupPlugins      = "plugins"
	SetupPermissions  = "permissions"
	SetupMCPServers   = "mcp_servers"
	SetupHooks        = "hooks"
)

var setupKinds = []string{SetupInstructions, SetupSkills, SetupCommands, SetupSubagents, SetupPlugins, SetupPermissions, SetupMCPServers, SetupHooks}

// SetupItem is one thing in the person's own Claude Code or Codex folder that BringSetup can copy into Handline's shared folder.
type SetupItem struct {
	// ID is what BringSetup takes: kind, tool and name.
	ID   string
	Name string
	// From is the tool whose folder holds it: claude or codex.
	From string
	// Detail is what tells two of a kind apart beyond the name: allow or deny for a rule, what a server runs or reaches, a hook's event.
	Detail string
	// Ticked is whether a card ticks it to begin with: not a server that needs a key, not a hook, not one SameName skips.
	Ticked bool
	// NeedsKey is a server (or hook) that held a key as text: it is brought with a reference in the key's place, and Keys are the
	// variables to put in through secret.set.
	NeedsKey bool
	Keys     []string
	// SameName is one whose name the shared folder already has for something else: Handline's is kept and this one is not brought.
	SameName bool
}

// SetupKind is one kind of the person's setup: Count is how many of its items can be brought, Items all of them.
type SetupKind struct {
	Kind  string
	Count int
	Items []SetupItem
}

// found is a SetupItem and how to bring it: a file or folder copied (copy), or a change to the shared settings or mcp.json (apply),
// which does nothing when the shared file has it already.
type found struct {
	kind  string
	item  SetupItem
	copy  func() error
	apply func(*setupFiles) error
}

// setupFiles is the shared settings and mcp.json a bring changes, and the person's folders nothing may be written in.
type setupFiles struct {
	home, user            string
	settings, mcp         *jobj
	settingsDirty         bool
	mcpDirty              bool
	settingsPath, mcpPath string
	ownRoots              []string
}

// bringMu keeps two brings from writing the shared files at once.
var bringMu sync.Mutex

func (f *setupFiles) shared(vendor string, parts ...string) string {
	return filepath.Join(append([]string{f.home, "shared", ConfigDirName(vendor)}, parts...)...)
}

func (f *setupFiles) own(dir string, parts ...string) string {
	return filepath.Join(append([]string{f.user, dir}, parts...)...)
}

// readObjectFile is a JSON object file as an ordered object, an empty one when there is none; an error when it is there but is not one.
func readObjectFile(path string) (*jobj, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return newJobj(), nil
	}
	if err != nil {
		return nil, err
	}
	v, err := decodeOrdered(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s could not be read: %w", path, err)
	}
	o, ok := v.(*jobj)
	if !ok {
		return nil, fmt.Errorf("%s is not a JSON object", path)
	}
	return o, nil
}

func openSetupFiles(home, user string) (*setupFiles, error) {
	if user == "" {
		return nil, errors.New("the user Handline runs as has no home folder")
	}
	f := &setupFiles{home: home, user: user}
	for _, d := range []string{".claude", ".codex"} {
		if real, err := filepath.EvalSymlinks(f.own(d)); err == nil {
			f.ownRoots = append(f.ownRoots, real)
		}
	}
	f.settingsPath = f.shared(DefaultVendor, "settings.json")
	f.mcpPath = filepath.Join(home, "shared", "mcp.json")
	for _, p := range []string{f.settingsPath, f.mcpPath, f.shared("codex", "AGENTS.md")} {
		if f.insideOwn(p) {
			return nil, fmt.Errorf("%s is inside your own Claude Code or Codex folder; Handline changes nothing there", filepath.Dir(p))
		}
	}
	return f, f.reload()
}

// reload reads the shared settings and mcp.json again.
func (f *setupFiles) reload() error {
	var err error
	if f.settings, err = readObjectFile(f.settingsPath); err != nil {
		return err
	}
	f.mcp, err = readObjectFile(f.mcpPath)
	f.settingsDirty, f.mcpDirty = false, false
	return err
}

// insideOwn is whether path, links followed, is in the person's ~/.claude or ~/.codex: a shared folder linked there by hand.
func (f *setupFiles) insideOwn(path string) bool {
	at, rest := path, ""
	for {
		real, err := filepath.EvalSymlinks(at)
		if err == nil {
			real = filepath.Join(real, rest)
			for _, root := range f.ownRoots {
				if real == root || strings.HasPrefix(real, root+string(filepath.Separator)) {
					return true
				}
			}
			return false
		}
		parent := filepath.Dir(at)
		if parent == at {
			return false
		}
		rest = filepath.Join(filepath.Base(at), rest)
		at = parent
	}
}

func (f *setupFiles) save() error {
	if f.settingsDirty {
		if err := writeFileAtomic(f.settingsPath, []byte(encodeIndent(f.settings)+"\n"), 0o644); err != nil {
			return err
		}
	}
	if f.mcpDirty {
		if err := writeFileAtomic(f.mcpPath, []byte(encodeIndent(f.mcp)+"\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// block is o[key] as an object, made when there is none; nil when it is there and something else, which a bring leaves alone.
func block(o *jobj, key string) *jobj {
	switch v := o.vals[key].(type) {
	case *jobj:
		return v
	case nil:
		b := newJobj()
		o.set(key, b)
		return b
	}
	return nil
}

// ScanSetup is what the person's own ~/.claude and ~/.codex (under user) hold that Handline's shared folder (under home) does not
// have yet, by kind. A kind with nothing to bring is left out, so none at all is an empty list. Nothing under user is written; of
// ~/.claude.json only mcpServers is read.
func ScanSetup(home, user string) ([]SetupKind, error) {
	f, err := openSetupFiles(home, user)
	if err != nil {
		return nil, err
	}
	return groupSetup(scanSetup(f)), nil
}

// BringSetup copies the items ScanSetup names by the given ids into the shared folder, and answers the ones it brought and the variables
// they read that a person puts in through secret.set. An id ScanSetup no longer names (brought already, or gone) and one SameName
// skips are passed over. Files and folders are copied first, each on its own; the settings and servers are then written in one step
// from the shared files read again, so a launch writing them meanwhile loses nothing. Nothing under user is written, moved or linked.
func BringSetup(home, user string, ids []string) (brought, keys []string, err error) {
	bringMu.Lock()
	defer bringMu.Unlock()
	f, err := openSetupFiles(home, user)
	if err != nil {
		return nil, nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var picked, applied []found
	for _, fd := range scanSetup(f) {
		if want[fd.item.ID] && !fd.item.SameName {
			picked = append(picked, fd)
		}
	}
	for _, fd := range picked {
		if fd.copy == nil {
			applied = append(applied, fd)
			continue
		}
		if err := fd.copy(); err != nil {
			return brought, keysOf(brought, picked), fmt.Errorf("%s: %w", fd.item.Name, err)
		}
		brought = append(brought, fd.item.ID)
	}
	if len(applied) > 0 {
		if err := f.reload(); err != nil {
			return brought, keysOf(brought, picked), err
		}
		for _, fd := range applied {
			if err := fd.apply(f); err != nil {
				return brought, keysOf(brought, picked), fmt.Errorf("%s: %w", fd.item.Name, err)
			}
		}
		if err := f.save(); err != nil {
			return brought, keysOf(brought, picked), err
		}
		for _, fd := range applied {
			brought = append(brought, fd.item.ID)
		}
	}
	return brought, keysOf(brought, picked), nil
}

// keysOf is the variables the brought items read.
func keysOf(brought []string, picked []found) []string {
	var keys []string
	for _, fd := range picked {
		if !contains(brought, fd.item.ID) {
			continue
		}
		for _, k := range fd.item.Keys {
			if !contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

func scanSetup(f *setupFiles) []found {
	var out []found
	out = append(out, scanInstructions(f)...)
	out = append(out, scanEntries(f, SetupSkills, []entrySource{{"claude", ".claude", "skills", false}, {"codex", ".codex", "skills", false}}, "skills")...)
	out = append(out, scanEntries(f, SetupCommands, []entrySource{{"claude", ".claude", "commands", true}, {"codex", ".codex", "prompts", true}}, "commands")...)
	out = append(out, scanEntries(f, SetupSubagents, []entrySource{{"claude", ".claude", "agents", true}}, "agents")...)
	own := ownClaudeSettings(f)
	out = append(out, scanPlugins(f, own)...)
	out = append(out, scanPermissions(f, own)...)
	out = append(out, scanMCPServers(f)...)
	out = append(out, scanHooks(f, own)...)
	seen := map[string]bool{}
	kept := out[:0]
	for _, fd := range out { // the same rule or hook listed twice is one item
		if !seen[fd.item.ID] {
			seen[fd.item.ID] = true
			kept = append(kept, fd)
		}
	}
	return kept
}

func groupSetup(all []found) []SetupKind {
	out := []SetupKind{}
	for _, kind := range setupKinds {
		k := SetupKind{Kind: kind, Items: []SetupItem{}}
		for _, fd := range all {
			if fd.kind != kind {
				continue
			}
			k.Items = append(k.Items, fd.item)
			if !fd.item.SameName {
				k.Count++
			}
		}
		if k.Count > 0 {
			out = append(out, k)
		}
	}
	return out
}

func setupID(kind, from, name string) string { return kind + ":" + from + ":" + name }

func newFound(kind, from, name string) found {
	return found{kind: kind, item: SetupItem{ID: setupID(kind, from, name), Name: name, From: from, Ticked: true}}
}

// sameName marks fd as skipped for a name the shared folder has.
func (fd found) sameName() found {
	fd.item.SameName, fd.item.Ticked = true, false
	return fd
}

// scanInstructions is each tool's own instructions file: ~/.claude/CLAUDE.md to the Claude accounts', ~/.codex/AGENTS.md to the Codex
// accounts'.
func scanInstructions(f *setupFiles) []found {
	var out []found
	for _, s := range []struct{ vendor, dir, file string }{{"claude", ".claude", "CLAUDE.md"}, {"codex", ".codex", "AGENTS.md"}} {
		if fd, ok := entryFound(f, SetupInstructions, s.vendor, s.file, s.file, f.own(s.dir, s.file), f.shared(s.vendor, s.file)); ok {
			out = append(out, fd)
		}
	}
	return out
}

// entrySource is a folder of the person's whose entries (a skill's folder, a command's file) are items: files only ending in .md
// when mdOnly, a dot name never.
type entrySource struct {
	vendor, dir, sub string
	mdOnly           bool
}

// scanEntries is the entries of each source folder, each copied to the Claude shared folder's sub (which Codex accounts link too).
// A name two sources share is offered once: the later one is left out when it holds the same, and skipped as SameName when not.
func scanEntries(f *setupFiles, kind string, sources []entrySource, sub string) []found {
	var out []found
	offered := map[string]string{}
	for _, s := range sources {
		entries, err := os.ReadDir(f.own(s.dir, s.sub))
		if err != nil {
			continue
		}
		for _, e := range entries {
			src := f.own(s.dir, s.sub, e.Name())
			st, err := os.Stat(src)
			if err != nil || strings.HasPrefix(e.Name(), ".") || !st.IsDir() && (!st.Mode().IsRegular() || s.mdOnly && !strings.HasSuffix(e.Name(), ".md")) {
				continue
			}
			name := e.Name()
			if !st.IsDir() {
				name = strings.TrimSuffix(name, ".md")
			}
			if first, dup := offered[e.Name()]; dup {
				if treeHash(first) != treeHash(src) {
					out = append(out, newFound(kind, s.vendor, name).sameName())
				}
				continue
			}
			if fd, ok := entryFound(f, kind, s.vendor, name, e.Name(), src, f.shared(DefaultVendor, sub, e.Name())); ok {
				out = append(out, fd)
				offered[e.Name()] = src
			}
		}
	}
	return out
}

// entryFound is the item for a file or folder src that is brought as dst, its id keyed by the entry's own file name: none when src
// is not there or dst holds the same already, SameName when dst holds something else.
func entryFound(f *setupFiles, kind, from, name, file, src, dst string) (found, bool) {
	if _, err := os.Stat(src); err != nil {
		return found{}, false
	}
	fd := newFound(kind, from, name)
	fd.item.ID = setupID(kind, from, file)
	if _, err := os.Lstat(dst); err == nil {
		if treeHash(dst) == treeHash(src) {
			return found{}, false
		}
		return fd.sameName(), true
	}
	fd.copy = func() error {
		if f.insideOwn(dst) {
			return fmt.Errorf("%s is inside your own Claude Code or Codex folder; Handline changes nothing there", filepath.Dir(dst))
		}
		return copyTree(src, dst)
	}
	return fd, true
}
