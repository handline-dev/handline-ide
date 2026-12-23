package opencode

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// SandboxPaths names the directories a sandboxed session needs to read or write.
type SandboxPaths struct {
	Worktree, GitDir, Cache, Socket, Config string
	ReadDirs, WriteDirs, ReadFiles          []string
	DenyPorts                               []int
}

// SandboxLaunch carries the non-secret paths and domains needed by the bridge.
type SandboxLaunch struct {
	Worktree, GitDir, Cache, Socket              string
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
	for _, dir := range paths.ReadDirs {
		fmt.Fprintf(&profile, " (subpath %s)\n", strconv.Quote(dir))
	}
	for _, file := range append(paths.ReadFiles, paths.Config) {
		if file != "" {
			fmt.Fprintf(&profile, " (literal %s)\n", strconv.Quote(file))
		}
	}
	profile.WriteString(")\n(deny file-write*)\n(allow file-write*\n")
	for _, dir := range append([]string{paths.Worktree, paths.GitDir, paths.Cache, "/private/tmp", "/private/var/folders"}, paths.WriteDirs...) {
		fmt.Fprintf(&profile, " (subpath %s)\n", strconv.Quote(dir))
	}
	profile.WriteString(" (literal \"/dev/null\") (literal \"/dev/tty\") (regex #\"^/dev/fd/\") (regex #\"^/dev/ttys\"))\n")
	// what git runs on its own later, outside this sandbox, stays out of the session's hands
	fmt.Fprintf(&profile, "(deny file-write* (subpath %s) (literal %s))\n", strconv.Quote(filepath.Join(paths.GitDir, "hooks")), strconv.Quote(filepath.Join(paths.GitDir, "config")))
	profile.WriteString("(deny network*)\n(allow network-bind (local ip \"localhost:*\"))\n(allow network-inbound (local ip \"localhost:*\"))\n(allow network-outbound (remote ip \"localhost:*\"))\n")
	for _, port := range paths.DenyPorts {
		if port < 1 || port > 65535 {
			return "", fmt.Errorf("invalid sandbox port")
		}
		fmt.Fprintf(&profile, "(deny network-outbound (remote ip %s))\n", strconv.Quote(fmt.Sprintf("localhost:%d", port)))
	}
	fmt.Fprintf(&profile, "(allow network-outbound (remote unix-socket (path-literal %s)))\n", strconv.Quote(paths.Socket))
	return profile.String(), nil
}
