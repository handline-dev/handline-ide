package opencode

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// deniedPrograms are what a session could use to reach the user's secrets or applications; deniedProgramDirs are the app's own programs
// (its hl stays runnable).
var deniedPrograms = []string{"/usr/bin/open", "/usr/bin/osascript", "/usr/bin/security", "/usr/bin/defaults", "/Applications/Handline.app/Contents/Resources/bin/handlined"}
var deniedProgramDirs = []string{"/Applications/Handline.app/Contents/MacOS", "/Applications/Handline.app/Contents/Resources/bin/Handline Agent.app"}

// SandboxPaths names the directories a sandboxed session needs to read or write.
type SandboxPaths struct {
	Worktree, GitDir, CommonDir, Cache, Socket, Config string
	ReadDirs, WriteDirs, ReadFiles                     []string
	DenyPorts                                          []int
}

// SandboxLaunch carries the non-secret paths and domains needed by the bridge.
type SandboxLaunch struct {
	Worktree, GitDir, Cache, Socket, Model       string
	ReadAllow, AddDirs, AllowWrite, AllowDomains []string
}

// SandboxProfile limits file access and external networking. It shares the host kernel and loopback services,
// permits registry uploads, and must let opencode read its own data; temporary directories are shared.
func SandboxProfile(paths SandboxPaths) (string, error) {
	if paths.Worktree == "" || paths.GitDir == "" || paths.Cache == "" || paths.Socket == "" {
		return "", fmt.Errorf("sandbox requires a worktree, git directory, cache and socket")
	}
	allPaths := []string{paths.Worktree, paths.GitDir, paths.Cache, paths.Socket}
	allPaths = append(allPaths, paths.ReadDirs...)
	allPaths = append(allPaths, paths.WriteDirs...)
	allPaths = append(allPaths, paths.ReadFiles...)
	if paths.Config != "" {
		allPaths = append(allPaths, paths.Config)
	}
	if paths.CommonDir != "" {
		allPaths = append(allPaths, paths.CommonDir)
	}
	for _, path := range allPaths {
		if !filepath.IsAbs(path) || filepath.Clean(path) == "/" {
			return "", fmt.Errorf("sandbox path must be absolute and narrower than root")
		}
	}
	var profile strings.Builder
	profile.WriteString("(version 1)\n(allow default)\n(deny file-read-data)\n(allow file-read-data\n")
	for _, dir := range []string{"/System", "/usr", "/bin", "/sbin", "/Library/Apple", "/Library/Preferences", "/Library/Frameworks", "/opt/homebrew", "/private/etc", "/private/var/db/timezone", "/private/var/db/dyld", "/dev", "/private/tmp", "/private/var/folders", "/Applications/Handline.app", "/Applications/Xcode.app", "/Library/Developer/CommandLineTools", paths.Worktree, paths.GitDir, paths.Cache} {
		fmt.Fprintf(&profile, " (subpath %s)\n", strconv.Quote(dir))
	}
	profile.WriteString(" (literal \"/\")\n")
	if paths.CommonDir != "" {
		fmt.Fprintf(&profile, " (subpath %s)\n", strconv.Quote(paths.CommonDir))
	}
	for _, dir := range paths.ReadDirs {
		fmt.Fprintf(&profile, " (subpath %s)\n", strconv.Quote(dir))
	}
	for _, file := range append(paths.ReadFiles, paths.Config) {
		if file != "" {
			fmt.Fprintf(&profile, " (literal %s)\n", strconv.Quote(file))
		}
	}
	profile.WriteString(")\n(deny file-write*)\n(allow file-write*\n")
	writable := []string{paths.Worktree, paths.GitDir, paths.Cache, "/private/tmp", "/private/var/folders"}
	if paths.CommonDir != "" {
		writable = append(writable, paths.CommonDir)
	}
	for _, dir := range append(writable, paths.WriteDirs...) {
		fmt.Fprintf(&profile, " (subpath %s)\n", strconv.Quote(dir))
	}
	profile.WriteString(" (literal \"/dev/null\") (literal \"/dev/tty\") (regex #\"^/dev/fd/\") (regex #\"^/dev/ttys\"))\n")
	// What git runs on its own later, outside this sandbox, stays out of the session's hands: the settings and hooks that make it run a
	// program, and the files that say where a worktree's repository is.
	profile.WriteString(gitMetadataDenials(paths))
	// The Keychain, the scripting bridge and the app's own programs are reached through mach services and a few programs: neither is
	// needed by a coding session, which only looks up users and groups (git's identity, whoami).
	profile.WriteString("(deny mach-lookup)\n(allow mach-lookup (global-name \"com.apple.system.opendirectoryd.libinfo\"))\n")
	profile.WriteString("(deny process-exec")
	for _, program := range deniedPrograms {
		fmt.Fprintf(&profile, " (literal %s)", strconv.Quote(program))
	}
	for _, dir := range deniedProgramDirs {
		fmt.Fprintf(&profile, " (subpath %s)", strconv.Quote(dir))
	}
	profile.WriteString(")\n")
	profile.WriteString("(deny network*)\n(allow network-bind (local ip \"localhost:*\"))\n(allow network-inbound (local ip \"localhost:*\"))\n(allow network-outbound (remote ip \"localhost:*\"))\n")
	// opencode acp starts its own server child on a loopback port the kernel picks (serve --port 0, no flag or variable fixes it), so loopback
	// stays open and the listeners already up at launch, the daemon's own among them, are denied by port.
	for _, port := range paths.DenyPorts {
		if port < 1 || port > 65535 {
			return "", fmt.Errorf("invalid sandbox port")
		}
		fmt.Fprintf(&profile, "(deny network-outbound (remote ip %s))\n", strconv.Quote(fmt.Sprintf("localhost:%d", port)))
	}
	fmt.Fprintf(&profile, "(allow network-outbound (remote unix-socket (path-literal %s)))\n", strconv.Quote(paths.Socket))
	return profile.String(), nil
}

// gitMetadataDenials are the writes a session may not make to the repository's own settings: its config, hooks and info, the per-worktree
// config, and the links between a worktree and its repository (.git, gitdir, commondir). Its commits, refs and index stay writable.
func gitMetadataDenials(paths SandboxPaths) string {
	var literals, subpaths []string
	literals = append(literals, filepath.Join(paths.Worktree, ".git"))
	for _, dir := range []string{paths.GitDir, paths.CommonDir} {
		if dir == "" {
			continue
		}
		literals = append(literals, filepath.Join(dir, "config"), filepath.Join(dir, "config.worktree"), filepath.Join(dir, "commondir"), filepath.Join(dir, "gitdir"))
		subpaths = append(subpaths, filepath.Join(dir, "hooks"), filepath.Join(dir, "info"))
	}
	var out strings.Builder
	out.WriteString("(deny file-write*")
	for _, path := range literals {
		fmt.Fprintf(&out, " (literal %s)", strconv.Quote(path))
	}
	for _, path := range subpaths {
		fmt.Fprintf(&out, " (subpath %s)", strconv.Quote(path))
	}
	repository := paths.CommonDir
	if repository == "" {
		repository = paths.GitDir
	}
	// the other worktrees' links and settings, and a submodule's config and hooks, live under the repository too
	for _, tail := range []string{"/worktrees/[^/]+/(gitdir$|commondir$|config[.]worktree$|hooks(/.*)?$|info(/.*)?$)", "/modules/.*/(config$|hooks(/.*)?$)"} {
		fmt.Fprintf(&out, " (regex #\"^%s%s\")", regexLiteral(repository), tail)
	}
	out.WriteString(")\n")
	return out.String()
}

// regexLiteral is path as the text of a Seatbelt regex literal, which takes no backslash escapes: each character that means something to
// a regex is put in brackets, and one that cannot be written ends the literal early, so it becomes any character (a wider denial).
func regexLiteral(path string) string {
	var out strings.Builder
	for _, character := range path {
		switch {
		case strings.ContainsRune(`.+*?(){}|$`, character):
			out.WriteString("[" + string(character) + "]")
		case strings.ContainsRune("\\\"[]^", character):
			out.WriteString(".")
		default:
			out.WriteRune(character)
		}
	}
	return out.String()
}
