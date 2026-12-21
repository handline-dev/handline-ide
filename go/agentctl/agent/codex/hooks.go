package codex

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
)

// DeniedToolsEnv carries the launch's tool rules to the shared PreToolUse hook.
const DeniedToolsEnv = "HANDLINE_CODEX_DENIED_TOOLS"

// DeniedTool checks whole-tool names. Codex exposes both edits and writes through apply_patch.
func DeniedTool(tool, rules string) bool {
	var names []string
	if json.Unmarshal([]byte(rules), &names) != nil {
		return false
	}
	for index := range names {
		names[index] = strings.TrimSpace(names[index])
	}
	return slices.Contains(names, tool) || tool == "apply_patch" && (slices.Contains(names, "Edit") || slices.Contains(names, "Write"))
}

// Wanted are the hook events Handline installs for codex: session and turn edges, tools, permission requests, and subagents.
// Interrupt is codex's Esc, which `hl hook` records as a Stop.
var Wanted = []string{"SessionStart", "SessionEnd", "UserPromptSubmit", "PreToolUse", "PostToolUse", "PermissionRequest", "SubagentStart", "SubagentStop", "Stop", "Interrupt"}

// PermissionRequest waits up to an hour for the owner, and PreToolUse waits for a workspace's land_check.
func hookTimeoutS(event string) int {
	switch event {
	case "PermissionRequest":
		return 3600 + 60
	case "PreToolUse":
		return 25*60 + 60
	default:
		return 10
	}
}

// These approval inputs carry a command the owner can read on the card. MCP approvals use their native dialog.
const permissionMatcher = "^(Bash|apply_patch)$"

// Hooks is the hooks.json every codex account's CODEX_HOME links to (team.sharedItems), under the program's home. Handline owns the
// whole file: a codex account's home is Handline's, never the person's ~/.codex.
type Hooks struct{ agent.Host }

var _ agent.Hooks = Hooks{}

func (h Hooks) shared() string { return filepath.Join(h.Home, "shared", ".codex") }

// Target is the shared hooks file.
func (h Hooks) Target() string { return filepath.Join(h.shared(), "hooks.json") }

func (h Hooks) EnsureShared() error { return os.MkdirAll(h.shared(), 0o755) }

type command struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type group struct {
	Matcher string    `json:"matcher,omitempty"`
	Hooks   []command `json:"hooks"`
}

type file struct {
	Hooks map[string][]group `json:"hooks"`
}

// Missing is whether a wanted event has no `<hl> hook <event>` entry in the shared file, or its entry has another timeout.
func (h Hooks) Missing() bool {
	b, err := os.ReadFile(h.Target())
	if err != nil {
		return true
	}
	var f file
	if json.Unmarshal(b, &f) != nil {
		return true
	}
	for _, ev := range Wanted {
		gs := f.Hooks[ev]
		if len(gs) != 1 || len(gs[0].Hooks) != 1 || !strings.HasSuffix(gs[0].Hooks[0].Command, " hook "+ev) || gs[0].Hooks[0].Timeout != hookTimeoutS(ev) {
			return true
		}
		if ev == "PermissionRequest" && gs[0].Matcher != permissionMatcher {
			return true
		}
	}
	return false
}

// Executable reads the existing generated command prefix so a shared account
// can keep using its local CLI when no session supplies another one.
func (h Hooks) Executable() string {
	data, err := os.ReadFile(h.Target())
	if err != nil {
		return ""
	}
	var current file
	if json.Unmarshal(data, &current) != nil {
		return ""
	}
	groups := current.Hooks["SessionStart"]
	if len(groups) != 1 || len(groups[0].Hooks) != 1 {
		return ""
	}
	executable, ok := strings.CutSuffix(groups[0].Hooks[0].Command, " hook SessionStart")
	if !ok {
		return ""
	}
	return executable
}

// Install writes the shared file whole: `exe hook <event>` for each wanted event. The launch line bypasses codex's hook review, so the
// file is trusted as written.
func (h Hooks) Install(exe string) error {
	f := file{Hooks: map[string][]group{}}
	for _, ev := range Wanted {
		entry := group{Hooks: []command{{Type: "command", Command: exe + " hook " + ev, Timeout: hookTimeoutS(ev)}}}
		if ev == "PermissionRequest" {
			entry.Matcher = permissionMatcher
		}
		f.Hooks[ev] = []group{entry}
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := h.EnsureShared(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(h.shared(), ".hooks-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(b, '\n'))
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), h.Target())
}

// AllowHomeSocket: the socket is reached through the launch line's network access, so there is nothing to write.
func (Hooks) AllowHomeSocket() error { return nil }
