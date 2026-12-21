package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/term"
)

// Driver is codex as a launch starts it: the TUI, one process per agent, its home the
// account's CODEX_HOME.
type Driver struct {
	Account
	agent.Host
}

var _ agent.Agent = Driver{}

func init() { agent.RegisterAgent(Vendor, func(h agent.Host) agent.Agent { return Driver{Host: h} }) }

// IsResume: a codex resume is its `resume` subcommand.
func (Driver) IsResume(extra []string) bool { return len(extra) > 0 && extra[0] == "resume" }

// ResumeArgv: codex takes the subcommand after the launch's options and before the prompt; it refuses a --resume flag.
func (Driver) ResumeArgv(session string) []string { return []string{"resume", session} }

// ResumeFile is the session's rollout, sessions/YYYY/MM/DD/rollout-<time>-<id>.jsonl; codex finds one copied in from another
// CODEX_HOME, with none of that home's state databases.
func (Driver) ResumeFile(configDir, session string) string {
	m, _ := filepath.Glob(filepath.Join(configDir, "sessions", "*", "*", "*", "rollout-*-"+session+".jsonl"))
	if len(m) == 0 {
		return ""
	}
	return m[len(m)-1]
}

// Binary is the codex on PATH, "" when there is none.
func (Driver) Binary() string {
	p, err := exec.LookPath("codex")
	if err != nil {
		return ""
	}
	return p
}

func (Driver) Screen() term.Driver { return Screen{} }

func (d Driver) Hooks() agent.Hooks { return Hooks{d.Host} }

// The approval policy is on the launch line itself; codex has no mode of Claude Code's.
func (Driver) AutoModeArgv() []string             { return nil }
func (Driver) PermissionModeArgv(string) []string { return nil }

func (Driver) LaunchEnv(o agent.LaunchEnvArgs) map[string]string {
	rules, _ := json.Marshal(o.Disallowed)
	return map[string]string{DeniedToolsEnv: string(rules)}
}

// PromptArgv ends the options first, so a prompt that starts with a dash is the prompt.
func (Driver) PromptArgv(prompt string) []string { return []string{"--", prompt} }

// TranscriptDir: codex files sessions by date, not by worktree (SessionFile finds one by its cwd), so no folder is one worktree's.
func (Driver) TranscriptDir(string, string) (string, bool) { return "", false }

// efforts are Handline's efforts codex is handed as they are: codex 0.174 sends model_reasoning_effort to the model unchanged, and the
// models its picker lists take low to max (models_cache.json); a model that takes fewer is launched on one it takes (the launch's
// effort is fitted to the model's list).
var efforts = map[string]bool{"low": true, "medium": true, "high": true, "xhigh": true, "max": true}

// LaunchArgv is the launch line. --no-daemon keeps each agent off codex's shared app-server; the inline projects table trusts the
// worktree without saving it; the rules and the agent's memory go in as developer_instructions, so nothing is written into the repo, and a
// sandboxed session may write its memory folder; the hooks are Handline's
// own file, so their review is bypassed. Permission profiles carry the filesystem rules and can limit the network to the daemon
// socket and AllowDomains. Older versions use workspace-write; WeakerNetwork keeps direct network access.
func (d Driver) LaunchArgv(exe string, o agent.LaunchArgs) []string {
	argv := []string{exe, "--no-daemon", "-c", `project_doc_fallback_filenames=["CLAUDE.md"]`}
	if o.Cwd != "" {
		argv = append(argv, "-C", o.Cwd)
	}
	if o.Model != "" {
		argv = append(argv, "-m", o.Model)
	}
	if efforts[o.Effort] {
		argv = append(argv, "-c", "model_reasoning_effort="+tomlString(o.Effort))
	}
	profile := !o.SandboxOff && launchHasProfiles(exe, o.BinaryVersion)
	switch {
	case o.SandboxOff:
		argv = append(argv, "-s", "danger-full-access")
	case !profile:
		argv = append(argv, "-s", "workspace-write")
	}
	argv = append(argv, "-a", "on-request", "-c", "check_for_update_on_startup=false", "--dangerously-bypass-hook-trust")
	switch {
	case profile:
		argv = append(argv, d.profileArgv(o)...)
	case !o.SandboxOff:
		// Without network this sandbox cannot connect to the daemon's socket either, and every hl in the session fails.
		argv = append(argv, "-c", "sandbox_workspace_write.network_access=true")
	}
	dirs := append(append([]string{}, o.AllowWrite...), o.AddDirs...)
	if o.CacheDir != "" && !o.SandboxOff {
		dirs = append(dirs, o.CacheDir)
	}
	if o.MemoryDir != "" && !o.SandboxOff {
		dirs = append(dirs, o.MemoryDir)
	}
	// The sandbox keeps the worktree's own git dir read-only, a linked worktree's under <repo>/.git/worktrees too even with <repo>/.git
	// added, so a commit is refused on its index.lock; naming that dir lets the session commit.
	if o.GitDir != "" && !o.SandboxOff {
		dirs = append(dirs, o.GitDir)
	}
	for _, dir := range dirs {
		if !profile || !readOnlyRoot(dir, o) {
			argv = append(argv, "--add-dir", dir)
		}
	}
	if o.Cwd != "" {
		argv = append(argv, "-c", fmt.Sprintf("projects={%s={trust_level=\"trusted\"}}", tomlString(o.Cwd)))
	}
	var instructions []string
	for _, part := range []string{o.Preamble, memoryInstructions(o.MemoryDir)} {
		if part != "" {
			instructions = append(instructions, part)
		}
	}
	if len(instructions) > 0 {
		argv = append(argv, "-c", "developer_instructions="+tomlString(strings.Join(instructions, "\n\n")))
	}
	return argv
}

// An added workspace root grants a write at that path, which would win over a read rule
// for the same path or an ancestor.
func readOnlyRoot(dir string, o agent.LaunchArgs) bool {
	for _, paths := range [][]string{o.NoWrite, o.DenyWrite} {
		for _, path := range paths {
			relative, err := filepath.Rel(path, dir)
			if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}

// profileArgv is the sandbox as a permission profile: workspace-write's files, the daemon's socket, and the network only through codex's
// proxy to the allowed domains. -s must stay off the line, or codex takes it over the profile.
func (d Driver) profileArgv(o agent.LaunchArgs) []string {
	allow := func(keys []string) string {
		var kv []string
		for _, k := range keys {
			kv = append(kv, tomlString(k)+`="allow"`)
		}
		return "{" + strings.Join(kv, ",") + "}"
	}
	argv := []string{"-c", `default_permissions="handline"`, "-c", `permissions.handline.extends=":workspace"`,
		"-c", "permissions.handline.network.enabled=true"}
	if !o.WeakerNetwork && d.Socket != "" {
		argv = append(argv, "-c", "features.network_proxy=true", "-c", "permissions.handline.network.domains="+allow(o.AllowDomains),
			"-c", "permissions.handline.network.unix_sockets="+allow([]string{d.Socket}))
	}
	files := make(map[string]string)
	for _, path := range append(slices.Clone(o.NoWrite), o.DenyWrite...) {
		files[path] = "read"
	}
	for _, path := range o.Hide {
		files[path] = "deny"
	}
	if len(files) != 0 {
		keys := make([]string, 0, len(files))
		for path := range files {
			keys = append(keys, path)
		}
		slices.Sort(keys)
		var rules []string
		for _, path := range keys {
			rules = append(rules, tomlString(path)+"="+tomlString(files[path]))
		}
		argv = append(argv, "-c", "permissions.handline.filesystem={"+strings.Join(rules, ",")+"}")
	}
	return argv
}

// profilesSince is the first codex whose sessions were seen to hold a permission profile's socket and domains (0.157 did not).
var profilesSince = [3]int{0, 167, 0}

// versions are the versions read, by binary path and the file's size and time, so an upgrade in place is read again.
var versions sync.Map

type binaryKey struct {
	path string
	size int64
	mod  time.Time
}

var versionRE = regexp.MustCompile(`\b(\d+)\.(\d+)\.(\d+)\b`)

// versionOf is the version a binary's --version prints, ok false when it cannot be read.
var versionOf = func(exe string) ([3]int, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "--version").Output()
	if err != nil {
		return [3]int{}, false
	}
	return parseVersion(string(out))
}

// parseVersion is the first X.Y.Z in out.
func parseVersion(out string) (v [3]int, ok bool) {
	m := versionRE.FindStringSubmatch(out)
	if m == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// hasProfiles is whether exe is a codex at or past profilesSince. A version that cannot be read is not kept, and is no.
func hasProfiles(exe string) bool {
	return versionAtLeast(exe, profilesSince)
}

func launchHasProfiles(exe string, reported *string) bool {
	if reported == nil {
		return hasProfiles(exe)
	}
	version, ok := parseVersion(*reported)
	return ok && slices.Compare(version[:], profilesSince[:]) >= 0
}

// HasLaunchProfiles reports whether exe supports separate named profile files.
func HasLaunchProfiles(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	for _, arg := range argv[1:] {
		if arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-p") || arg == "--profile" || strings.HasPrefix(arg, "--profile=") {
			return false
		}
	}
	return versionAtLeast(argv[0], [3]int{0, 179, 0})
}

func versionAtLeast(exe string, minimum [3]int) bool {
	version, ok := cachedVersion(exe)
	return ok && slices.Compare(version[:], minimum[:]) >= 0
}

// BinaryVersion is the installed binary's version, or empty if it cannot be read.
func BinaryVersion(exe string) string {
	version, ok := cachedVersion(exe)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", version[0], version[1], version[2])
}

func cachedVersion(exe string) ([3]int, bool) {
	fi, err := os.Stat(exe)
	if err != nil {
		return [3]int{}, false
	}
	k := binaryKey{exe, fi.Size(), fi.ModTime()}
	got, ok := versions.Load(k)
	if !ok {
		v, read := versionOf(exe)
		if !read {
			return [3]int{}, false
		}
		versions.Store(k, v)
		got = v
	}
	return got.([3]int), true
}

// tomlString is s as a TOML basic string: codex parses each -c value as TOML.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
