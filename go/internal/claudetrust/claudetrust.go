// Package claudetrust marks a folder trusted in a claude account's global config, so a session opens there without the folder-trust
// dialog, and turns off the questions a session would stop on with nobody to answer (dismissKeys).
// The way it writes is IDE A's (github.com/link-removed, src/main/claude/claude-folder-trust-file.ts at dff65d55a, MIT License,
// Copyright (c) 2026 Lovecast Inc.): never create the file, never break claude's own lock, never rewrite a file that does not parse,
// and replace it by a rename from beside it. Unlike IDE A it edits the text in place, so every byte outside the one entry it sets is
// the file's own.
package claudetrust

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Outcome is what Grant did.
type Outcome string

const (
	Granted    Outcome = "granted"
	Unchanged  Outcome = "unchanged"  // already trusted
	Missing    Outcome = "missing"    // no config yet: claude writes its own on first start
	Locked     Outcome = "locked"     // claude held its lock, or kept writing under us; claude asks
	Unreadable Outcome = "unreadable" // not a file, not JSON, or projects is not an object
)

const trustKey = "hasTrustDialogAccepted"

// dismissKeys, each set true at the top of the config, keep claude from stopping on a screen nobody answers:
// resumeReturnDismissed the question whether to resume a long-idle conversation (Claude Code 2.1.322), hasCompletedOnboarding the
// first-run theme and security screens that a config made by a login alone still shows (Claude Code 2.1.331),
// hasSeenAutoModeOutsideReadPrompt the one-time question in auto mode before a read outside the working folders (Claude Code 2.1.331):
// asked once per account, it stopped each agent on its first such read; those reads go to auto mode's own judgment again, and
// Handline's read deny rules and ask rules stand.
var dismissKeys = []string{"resumeReturnDismissed", "hasCompletedOnboarding", "hasSeenAutoModeOutsideReadPrompt"}

// lockWaits are the pauses between tries at claude's lock (IDE A's: 4 retries, factor 2, 50 to 250 ms).
var lockWaits = []time.Duration{50 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond, 250 * time.Millisecond}

// rewrites is how many times a write is redone when the file changed between our read and our rename.
const rewrites = 3

var (
	mu      sync.Mutex
	byFile  = map[string]*sync.Mutex{}
	sleep   = time.Sleep
	preSwap func() // tests: runs between the last read and the rename
)

// ConfigFile is the global config claude reads under configDir: a legacy .config.json wins, as in claude itself.
func ConfigFile(configDir string) string {
	if legacy := filepath.Join(configDir, ".config.json"); fileExists(legacy) {
		return legacy
	}
	return filepath.Join(configDir, ".claude.json")
}

// Keys are the spellings claude looks folder's trust up by: its repository's main checkout (a worktree's trust kept under its own
// path counts only as inherited), else the folder; each absolute and link-resolved.
func Keys(folder string) []string {
	abs, err := filepath.Abs(folder)
	if err != nil {
		return nil
	}
	spellings := []string{abs}
	if real, err := filepath.EvalSymlinks(abs); err == nil && real != abs {
		spellings = append(spellings, real)
	}
	var keys []string
	for _, f := range spellings {
		root := repoRoot(f)
		keys = appendNew(keys, root)
		if real, err := filepath.EvalSymlinks(root); err == nil {
			keys = appendNew(keys, real)
		}
	}
	return keys
}

func appendNew(l []string, s string) []string {
	if slices.Contains(l, s) {
		return l
	}
	return append(l, s)
}

// repoRoot is the main checkout of the git repository holding folder, as claude finds it: the nearest folder with a .git, or the
// main checkout of a worktree's .git file. folder itself outside git, or when the repository is the home folder's (claude never
// records the home folder's trust).
func repoRoot(folder string) string {
	home, _ := os.UserHomeDir()
	for dir := folder; ; {
		dotgit := filepath.Join(dir, ".git")
		if st, err := os.Stat(dotgit); err == nil {
			root := dir
			if !st.IsDir() {
				root = worktreeMain(dir, dotgit)
			}
			if root == home {
				return folder
			}
			return root
		}
		up := filepath.Dir(dir)
		if up == dir {
			return folder
		}
		dir = up
	}
}

// worktreeMain is the main checkout a worktree's .git file leads to, checked as claude checks it (the gitdir lies in the common
// <git>/worktrees and names this .git back), or dir. A bare repository's worktree is kept under the bare repository, as claude does.
func worktreeMain(dir, dotgit string) string {
	b, err := os.ReadFile(dotgit)
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if err != nil || !ok {
		return dir
	}
	gitdir = abs(dir, strings.TrimSpace(gitdir))
	c, err1 := os.ReadFile(filepath.Join(gitdir, "commondir"))
	back, err2 := os.ReadFile(filepath.Join(gitdir, "gitdir"))
	if err1 != nil || err2 != nil {
		return dir
	}
	common := abs(gitdir, strings.TrimSpace(string(c)))
	if filepath.Dir(gitdir) != filepath.Join(common, "worktrees") || abs(gitdir, strings.TrimSpace(string(back))) != dotgit {
		return dir
	}
	if filepath.Base(common) != ".git" {
		return common
	}
	return filepath.Dir(common)
}

func abs(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}

// Grant sets projects[key].hasTrustDialogAccepted = true for every key in configFile, unless one of them is trusted already.
func Grant(configFile string, keys []string) (Outcome, error) {
	return edit(configFile, func(text []byte) ([]byte, bool, error) { return apply(text, keys) })
}

// Dismiss sets each of dismissKeys true in configFile; Unchanged when all are already.
func Dismiss(configFile string) (Outcome, error) { return edit(configFile, dismiss) }

// Prepare grants folder's trust and dismisses the questions in the config of each claude config dir in dirs. Only a write that
// happened or failed is logged.
func Prepare(folder string, dirs []string, log func(string, ...any)) {
	keys := Keys(folder)
	for _, dir := range dirs {
		file := ConfigFile(dir)
		switch out, err := Grant(file, keys); {
		case err != nil:
			log("could not mark %s trusted in %s: %v", folder, file, err)
		case out == Granted:
			log("marked %s trusted in %s", folder, file)
		case out == Locked || out == Unreadable:
			log("did not mark %s trusted in %s (%s config)", folder, file, out)
		}
		switch out, err := Dismiss(file); {
		case err != nil:
			log("could not turn off the resume, first-run and outside-read questions in %s: %v", file, err)
		case out == Granted:
			log("turned off the resume, first-run and outside-read questions in %s", file)
		}
	}
}

// edit writes change's text over configFile when it changes anything, under claude's lock and by a rename.
func edit(configFile string, change func([]byte) ([]byte, bool, error)) (Outcome, error) {
	m := fileMutex(configFile)
	m.Lock()
	defer m.Unlock()
	target, text, out := read(configFile)
	if out != "" {
		return out, nil
	}
	// Most launches find nothing to change: claude's lock is taken only when there is something to write.
	if _, changed, err := change(text); err != nil {
		return Unreadable, nil
	} else if !changed {
		return Unchanged, nil
	}
	release, ok := takeLock(configFile + ".lock")
	if !ok {
		return Locked, nil
	}
	defer release()
	for range rewrites {
		now, cur, out := read(configFile)
		if out != "" {
			return out, nil
		}
		if now != target {
			return Unreadable, nil // the link was pointed elsewhere since: claude asks
		}
		next, changed, err := change(cur)
		if err != nil {
			return Unreadable, nil
		}
		if !changed {
			return Unchanged, nil
		}
		swapped, err := replace(target, cur, next)
		if err != nil {
			return Unreadable, err
		}
		if swapped {
			return Granted, nil
		}
	}
	return Locked, nil
}

func fileMutex(path string) *sync.Mutex {
	mu.Lock()
	defer mu.Unlock()
	if byFile[path] == nil {
		byFile[path] = &sync.Mutex{}
	}
	return byFile[path]
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// read is the file behind configFile (a link resolved, so the rename keeps the link) and its text, or why it cannot be rewritten.
func read(configFile string) (string, []byte, Outcome) {
	target, err := filepath.EvalSymlinks(configFile)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, Missing
	}
	if err != nil || !fileExists(target) {
		return "", nil, Unreadable
	}
	text, err := os.ReadFile(target)
	if err != nil {
		return "", nil, Unreadable
	}
	return target, text, ""
}

// takeLock is claude's own: proper-lockfile's directory at <file>.lock. A lock held is never broken; claude clears a stale one itself.
func takeLock(path string) (func(), bool) {
	for i := 0; ; i++ {
		err := os.Mkdir(path, 0o755)
		if err == nil {
			return func() { os.Remove(path) }, true
		}
		if !errors.Is(err, os.ErrExist) || i == len(lockWaits) {
			return nil, false
		}
		sleep(lockWaits[i])
	}
}

// replace renames next over target, with target's mode, only if target still holds was: claude writes without its lock when it cannot
// take it, and such a write landing after our read must not be lost. swapped is false when it changed.
func replace(target string, was, next []byte) (swapped bool, err error) {
	st, err := os.Stat(target)
	if err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+".handline-trust-*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name()) // a no-op after the rename
	_, werr := tmp.Write(next)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), st.Mode().Perm())); err != nil {
		return false, err
	}
	if preSwap != nil {
		preSwap()
	}
	if cur, err := os.ReadFile(target); err != nil || !bytes.Equal(cur, was) {
		return false, err
	}
	return true, os.Rename(tmp.Name(), target)
}

// apply is text with every key trusted, changed false when one already was. Each edit is a splice into the text.
func apply(text []byte, keys []string) ([]byte, bool, error) {
	if !json.Valid(text) {
		return nil, false, errors.New("not JSON")
	}
	for _, k := range keys {
		trusted, err := isTrusted(text, k)
		if err != nil || trusted {
			return nil, false, err
		}
	}
	for _, k := range keys {
		var err error
		if text, err = trust(text, k); err != nil {
			return nil, false, err
		}
	}
	return text, true, nil
}

// dismiss is text with each of dismissKeys true at the top, changed false when all were.
func dismiss(text []byte) ([]byte, bool, error) {
	if !json.Valid(text) {
		return nil, false, errors.New("not JSON")
	}
	changed := false
	for _, k := range dismissKeys {
		top, err := parseObject(text, skipWS(text, 0))
		if err != nil {
			return nil, false, err
		}
		switch m := top.get(k); {
		case m == nil:
			text, changed = top.insert(text, k, "true"), true
		case string(text[m.valStart:m.valEnd]) != "true":
			text, changed = splice(text, m.valStart, m.valEnd, "true"), true
		}
	}
	if !changed {
		return nil, false, nil
	}
	return text, true, nil
}

func projects(text []byte) (top object, p *member, err error) {
	if top, err = parseObject(text, skipWS(text, 0)); err != nil {
		return
	}
	p = top.get("projects")
	if p != nil && text[p.valStart] != '{' {
		err = errors.New("projects is not an object")
	}
	return
}

func isTrusted(text []byte, key string) (bool, error) {
	_, p, err := projects(text)
	if err != nil || p == nil {
		return false, err
	}
	ps, err := parseObject(text, p.valStart)
	if err != nil {
		return false, err
	}
	e := ps.get(key)
	if e == nil || text[e.valStart] != '{' {
		return false, nil
	}
	entry, err := parseObject(text, e.valStart)
	if err != nil {
		return false, err
	}
	t := entry.get(trustKey)
	return t != nil && string(text[t.valStart:t.valEnd]) == "true", nil
}

func trust(text []byte, key string) ([]byte, error) {
	top, p, err := projects(text)
	if err != nil {
		return nil, err
	}
	fresh := `{"` + trustKey + `": true}`
	if p == nil {
		return top.insert(text, "projects", "{"+quote(key)+": "+fresh+"}"), nil
	}
	ps, err := parseObject(text, p.valStart)
	if err != nil {
		return nil, err
	}
	e := ps.get(key)
	if e == nil {
		return ps.insert(text, key, fresh), nil
	}
	if text[e.valStart] != '{' {
		return splice(text, e.valStart, e.valEnd, fresh), nil
	}
	entry, err := parseObject(text, e.valStart)
	if err != nil {
		return nil, err
	}
	if t := entry.get(trustKey); t != nil {
		return splice(text, t.valStart, t.valEnd, "true"), nil
	}
	return entry.insert(text, trustKey, "true"), nil
}

// object is a JSON object's place in the text: start at its '{', end at its '}'.
type object struct {
	start, end int
	members    []member
}

// member is one key and value; lead is where the whitespace before its key begins.
type member struct {
	key                              string
	lead, keyStart, valStart, valEnd int
}

// get is the member under key: the last one, as JSON.parse keeps it.
func (o object) get(key string) *member {
	for i := len(o.members) - 1; i >= 0; i-- {
		if o.members[i].key == key {
			return &o.members[i]
		}
	}
	return nil
}

// insert adds key: val as the last member, indented as the member before it is.
func (o object) insert(text []byte, key, val string) []byte {
	if len(o.members) == 0 {
		return splice(text, o.start+1, o.start+1, quote(key)+": "+val)
	}
	last := o.members[len(o.members)-1]
	return splice(text, last.valEnd, last.valEnd, ","+string(text[last.lead:last.keyStart])+quote(key)+": "+val)
}

func parseObject(text []byte, i int) (object, error) {
	if i >= len(text) || text[i] != '{' {
		return object{}, fmt.Errorf("no object at %d", i)
	}
	o := object{start: i}
	lead := i + 1
	i = skipWS(text, lead)
	if i < len(text) && text[i] == '}' {
		o.end = i
		return o, nil
	}
	for {
		var m member
		m.lead, m.keyStart = lead, i
		end, err := decodeAt(text, i, &m.key)
		if err != nil {
			return object{}, err
		}
		if i = skipWS(text, end); i >= len(text) || text[i] != ':' {
			return object{}, fmt.Errorf("no ':' at %d", i)
		}
		m.valStart = skipWS(text, i+1)
		var raw json.RawMessage
		if m.valEnd, err = decodeAt(text, m.valStart, &raw); err != nil {
			return object{}, err
		}
		o.members = append(o.members, m)
		switch i = skipWS(text, m.valEnd); {
		case i < len(text) && text[i] == ',':
			lead = i + 1
			i = skipWS(text, lead)
		case i < len(text) && text[i] == '}':
			o.end = i
			return o, nil
		default:
			return object{}, fmt.Errorf("no ',' or '}' at %d", i)
		}
	}
}

// decodeAt reads one JSON value starting exactly at i into v, and is where it ends.
func decodeAt(text []byte, i int, v any) (int, error) {
	d := json.NewDecoder(bytes.NewReader(text[i:]))
	if err := d.Decode(v); err != nil {
		return 0, err
	}
	return i + int(d.InputOffset()), nil
}

func skipWS(text []byte, i int) int {
	for i < len(text) && (text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
		i++
	}
	return i
}

func splice(text []byte, from, to int, s string) []byte {
	out := make([]byte, 0, len(text)+len(s))
	return append(append(append(out, text[:from]...), s...), text[to:]...)
}

func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return string(bytes.TrimRight(b.Bytes(), "\n"))
}
