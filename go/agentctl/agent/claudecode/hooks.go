package claudecode

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/term"
)

// Wanted are the hook events a launch keeps installed: the captured ones, the answers to a permission prompt, and the guard.
var Wanted = []string{"SessionStart", "SessionEnd", "Stop", "StopFailure", "SubagentStop", "PostCompact", "UserPromptSubmit",
	"PermissionRequest", "TeammateIdle", "PostToolUse", "PostToolUseFailure", "PreToolUse", "Notification", "PermissionDenied"}

// longHooks are the events whose hook of ours runs longer than the 10 seconds every other one gets, and how long: a permission question
// waits up to an hour for the founder (permission.ask), and a push waits for the workspace's land_check (cmd/hl landCheckLimit, 25
// minutes). An entry of ours with another timeout is put right.
var longHooks = map[string]int{"PermissionRequest": 3600 + 60, "PreToolUse": 25*60 + 60}

func hookTimeoutS(event string) int {
	if t, ok := longHooks[event]; ok {
		return t
	}
	return 10
}

// matchers limit a hook of ours to the tools it looks at, for the events that fire on every call.
var matchers = map[string]string{"PreToolUse": "Write|Edit|MultiEdit|NotebookEdit|Bash|Agent", "Notification": "permission_prompt"}

var (
	oldStatusLines = []string{"statusline.sh", "statusline-collect.sh"}
	// defaults are written into the shared settings when the file has no such key (transcripts: 7 days, not Claude Code's 30).
	defaults = []struct {
		key string
		val any
	}{
		{"autoContinueAtUsageLimit", false},
		{"inputNeededNotifEnabled", false},
		{"agentPushNotifEnabled", false},
		{"cleanupPeriodDays", 7},
	}
)

// Hooks is the shared settings file every account's settings.json links to, under the program's home.
type Hooks struct{ agent.Host }

var _ agent.Hooks = Hooks{}

func (h Hooks) shared() string { return filepath.Join(h.Home, "shared", ".claude") }

// SkillsDir is the skills folder every account sees.
func (h Hooks) SkillsDir() string { return filepath.Join(h.shared(), "skills") }

// Target is the shared settings file.
func (h Hooks) Target() string { return agent.ClaudeSettings(h.Home) }

// readObject is the settings file as an object, a new one when there is none; an error, changing nothing, when it is
// there but not readable JSON or not an object, since it holds the founder's settings too.
func (h Hooks) readObject() (*Object, error) {
	b, err := os.ReadFile(h.Target())
	if errors.Is(err, os.ErrNotExist) {
		return NewObject(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s could not be read (%v); Handline changed nothing", h.Target(), err)
	}
	return h.decodeSettings(b)
}

func (h Hooks) decodeSettings(b []byte) (*Object, error) {
	v, err := Decode(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s could not be read (%v); Handline changed nothing", h.Target(), err)
	}
	o, ok := v.(*Object)
	if !ok {
		return nil, fmt.Errorf("%s is not a JSON object; Handline changed nothing", h.Target())
	}
	return o, nil
}

// write replaces the settings file in one step: data indented two spaces per level, non-ASCII characters kept as they are.
func (h Hooks) write(data *Object) error {
	if err := os.MkdirAll(h.shared(), 0o755); err != nil {
		return err
	}
	return writeAtomic(h.Target(), Dumps(data, 2, false)+"\n")
}

// EnsureShared makes shared/.claude and its settings: Handline's old status line taken out, and each of defaults set
// unless the file says otherwise.
func (h Hooks) EnsureShared() error {
	_, statErr := os.Stat(h.Target())
	current, err := h.readObject()
	if err != nil {
		return fmt.Errorf("%w. Fix or move it, then run this again", err)
	}
	for _, sub := range []string{"", "skills", "agents", "commands"} {
		if err := os.MkdirAll(filepath.Join(h.shared(), sub), 0o755); err != nil {
			return err
		}
	}
	var ours []string
	for _, n := range oldStatusLines {
		ours = append(ours, filepath.Join(h.shared(), n))
	}
	changed := false
	if line, ok := current.vals["statusLine"].(*Object); ok {
		if cmd, ok := line.vals["command"].(string); ok && slices.Contains(ours, cmd) {
			current.Delete("statusLine")
			changed = true
		}
	}
	for _, d := range defaults {
		if _, has := current.Get(d.key); !has {
			current.Set(d.key, d.val)
			changed = true
		}
	}
	if statErr != nil || changed {
		if err := h.write(current); err != nil {
			return err
		}
	}
	for _, p := range ours { // only once nothing points at them
		_ = os.Remove(p)
	}
	return nil
}

// isOurs is whether a hook command is ours, whatever path it was written with: `<hl|handline> hook <event>`.
func (h Hooks) isOurs(command any, event string) bool {
	s, ok := command.(string)
	if !ok {
		return false
	}
	if executable, ok := strings.CutSuffix(s, " hook "+event); ok {
		if exe, ok := term.CommandWord(executable); ok {
			return slices.Contains(h.Commands, filepath.Base(exe))
		}
	}
	parts := strings.Fields(s)
	if len(parts) != 3 || parts[1] != "hook" || parts[2] != event {
		return false
	}
	exe, ok := term.CommandWord(parts[0])
	return ok && slices.Contains(h.Commands, filepath.Base(exe))
}

func objects(v any) []*Object {
	list, _ := v.([]any)
	out := make([]*Object, 0, len(list))
	for _, e := range list {
		if o, ok := e.(*Object); ok {
			out = append(out, o)
		}
	}
	return out
}

// Missing is whether a wanted event has no entry of ours in the shared settings, or a long hook's has another timeout.
func (h Hooks) Missing() bool {
	data, err := h.readObject()
	if err != nil {
		return true
	}
	hooks, _ := data.vals["hooks"].(*Object)
	for _, event := range Wanted {
		found := false
		if hooks != nil {
			for _, g := range objects(hooks.vals[event]) {
				for _, e := range objects(g.vals["hooks"]) {
					if t, long := longHooks[event]; h.isOurs(e.vals["command"], event) && (!long || fmt.Sprint(e.vals["timeout"]) == fmt.Sprint(t)) {
						found = true
					}
				}
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// Install adds `exe hook <event>` for each wanted event to the shared settings and collapses ours in any spelling to one
// entry.
func (h Hooks) Install(exe string) error {
	data, err := h.readObject()
	if err != nil {
		return err
	}
	const keepExistingCommands = false
	if err := h.install(data, exe, keepExistingCommands); err != nil {
		return err
	}
	return h.write(data)
}

func (h Hooks) install(data *Object, exe string, localize bool) error {
	block, ok := data.setDefault("hooks", NewObject()).(*Object)
	if !ok {
		return fmt.Errorf("%s: hooks is not an object", h.Target())
	}
	events := slices.Clone(Wanted)
	for _, k := range block.keys {
		if !slices.Contains(events, k) {
			events = append(events, k)
		}
	}
	slices.Sort(events)
	for _, event := range events {
		wanted := slices.Contains(Wanted, event)
		raw, present := block.Get(event)
		if !present {
			if !wanted {
				continue
			}
			raw = []any{}
			block.Set(event, raw)
		}
		groups, ok := raw.([]any)
		if !ok {
			return fmt.Errorf("%s: hooks.%s is not a list", h.Target(), event)
		}
		var keep []any
		seen := false
		for _, g := range groups {
			o, ok := g.(*Object)
			if !ok {
				keep = append(keep, g)
				continue
			}
			entries, _ := o.vals["hooks"].([]any)
			var mine, others []any
			for _, e := range entries {
				if eo, ok := e.(*Object); ok && h.isOurs(eo.vals["command"], event) {
					mine = append(mine, e)
				} else {
					others = append(others, e)
				}
			}
			if len(mine) == 0 {
				keep = append(keep, g)
				continue
			}
			if seen || len(entries) > len(mine) {
				if others == nil {
					others = []any{}
				}
				o.Set("hooks", others)
				if len(others) > 0 {
					keep = append(keep, o)
				}
				continue
			}
			seen = true
			if m, ok := matchers[event]; ok {
				o.Set("matcher", m)
			}
			for _, e := range mine {
				entry := e.(*Object)
				if localize {
					entry.Set("command", exe+" hook "+event)
				}
				if t, long := longHooks[event]; long {
					entry.Set("timeout", t)
				}
			}
			keep = append(keep, o)
		}
		if !seen && wanted {
			g := NewObject()
			if m, ok := matchers[event]; ok {
				g.Set("matcher", m)
			}
			entry := NewObject()
			entry.Set("type", "command")
			entry.Set("command", exe+" hook "+event)
			entry.Set("timeout", hookTimeoutS(event))
			g.Set("hooks", []any{entry})
			keep = append(keep, g)
		}
		if keep == nil {
			keep = []any{}
		}
		block.Set(event, keep)
	}
	return nil
}

// LocalSettings makes received settings usable on this machine before they are published.
func (h Hooks) LocalSettings(settings []byte, exe string) ([]byte, error) {
	data, err := h.decodeSettings(settings)
	if err != nil {
		return nil, err
	}
	const localizeCommands = true
	if err := h.install(data, exe, localizeCommands); err != nil {
		return nil, err
	}
	h.allowHomeWrites(data)
	h.allowHomeSocket(data)
	const ensureASCII = false
	return []byte(Dumps(data, 2, ensureASCII) + "\n"), nil
}

// SafeCommands are the commands that run without asking: read-only tools in full, and hl per subcommand, never all of it. A tool is
// listed only if no flag makes it run or write anything, so no git prefix.
func SafeCommands(commands []string) []string {
	out := []string{}
	for _, c := range []string{"tail", "head", "grep", "wc", "cat", "ls"} {
		out = append(out, "Bash("+c+":*)")
	}
	out = append(out, "Bash(git status)", "Bash(git log)", "Bash(git diff)")
	for _, n := range commands {
		for _, c := range []string{"inbox", "read", "status", "task list"} {
			out = append(out, "Bash("+n+" "+c+":*)")
		}
	}
	for _, n := range commands {
		out = append(out, "Bash("+n+" team)")
	}
	for _, n := range commands {
		for _, c := range []string{"say", "progress", "task new"} {
			out = append(out, "Bash("+n+" "+c+":*)")
		}
	}
	return out
}

// AllowSafeCommands adds SafeCommands to permissions.allow, keeping what is there: true if it changed.
func (h Hooks) AllowSafeCommands() (bool, error) {
	data, err := h.readObject()
	if err != nil {
		return false, err
	}
	perms := data.block("permissions")
	allow, ok := perms.vals["allow"].([]any)
	if !ok {
		allow = []any{}
	}
	var missing []any
	for _, c := range SafeCommands(h.Commands) {
		if !slices.Contains(allow, any(c)) {
			missing = append(missing, c)
		}
	}
	if missing == nil {
		return false, nil
	}
	perms.Set("allow", append(allow, missing...))
	return true, h.write(data)
}

// writeAtomic replaces path with text in one step, so a reader sees the old content or the new.
func writeAtomic(path, text string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
