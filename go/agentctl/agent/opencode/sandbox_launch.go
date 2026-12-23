package opencode

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/connectproxy"
)

// SandboxedCommand is the opencode ACP command wrapped in a Seatbelt profile written for this launch. Nothing leaves the machine except
// through a loopback proxy that tunnels only the allowed domains and the configured provider's host. Close removes the profile and stops the proxy.
type SandboxedCommand struct {
	*exec.Cmd
	proxy   *connectproxy.Proxy
	scratch string
}

// Close stops the proxy and deletes the profile.
func (command *SandboxedCommand) Close() {
	_ = command.proxy.Close()
	_ = os.RemoveAll(command.scratch)
}

// NewSandboxedCommand discovers the provider before the sandbox exists, snapshots the daemon's own listeners to deny, and builds the command.
// instructions is a file the session reads; environ is the session's environment and config its inline opencode configuration, kept out of discovery.
func NewSandboxedCommand(executable string, launch SandboxLaunch, instructions string, environ []string, config string) (*SandboxedCommand, error) {
	values := map[string]string{}
	for _, entry := range environ {
		if key, value, ok := strings.Cut(entry, "="); ok {
			values[key] = value
		}
	}
	home := values["HOME"]
	if !filepath.IsAbs(home) {
		return nil, errors.New("sandbox requires an absolute home")
	}
	xdg := func(key string, fallback ...string) string {
		if value := values[key]; filepath.IsAbs(value) {
			return value
		}
		return filepath.Join(append([]string{home}, fallback...)...)
	}
	opencodeDirs := map[string]string{
		"data": filepath.Join(xdg("XDG_DATA_HOME", ".local", "share"), "opencode"), "state": filepath.Join(xdg("XDG_STATE_HOME", ".local", "state"), "opencode"),
		"cache": filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), "opencode"), "config": filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "opencode"),
	}
	if err := os.MkdirAll(launch.Cache, 0o700); err != nil {
		return nil, err
	}
	// the model is provider/model; without one the config's own default model decides
	modelProvider, _, _ := strings.Cut(launch.Model, "/")
	if !strings.Contains(launch.Model, "/") {
		modelProvider = ""
	}
	provider, err := DiscoverProvider(executable, modelProvider, launch.Worktree, launch.GitDir, environ)
	if err != nil {
		return nil, err
	}
	domains := append([]string(nil), launch.AllowDomains...)
	ports, err := listenerSnapshot()
	if err != nil {
		return nil, err
	}
	if provider != "" {
		host, port, err := net.SplitHostPort(provider)
		if err != nil {
			return nil, err
		}
		if isLoopbackHost(host) {
			// a model server on this machine is reached directly, so its port is not one to deny
			number, _ := strconv.Atoi(port)
			ports = slices.DeleteFunc(ports, func(candidate int) bool { return candidate == number })
		} else {
			domains = append(domains, host)
		}
	}
	paths := SandboxPaths{Worktree: launch.Worktree, GitDir: launch.GitDir, CommonDir: commonGitDir(launch.GitDir), Cache: launch.Cache, Socket: launch.Socket, DenyPorts: ports,
		ReadDirs:  append([]string{opencodeDirs["config"], opencodeDirs["data"], opencodeDirs["state"], opencodeDirs["cache"], filepath.Join(home, ".config", "git")}, launch.ReadAllow...),
		WriteDirs: append([]string{opencodeDirs["data"], opencodeDirs["state"], opencodeDirs["cache"]}, launch.AllowWrite...),
		ReadFiles: []string{filepath.Join(home, ".gitconfig")}, Config: instructions}
	for _, dir := range launch.AddDirs {
		paths.ReadDirs, paths.WriteDirs = append(paths.ReadDirs, dir), append(paths.WriteDirs, dir)
	}
	if err := resolveAll(&paths); err != nil {
		return nil, err
	}
	profile, err := SandboxProfile(paths)
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "opencode-sandbox-")
	if err != nil {
		return nil, err
	}
	file := filepath.Join(scratch, "profile.sb")
	if err := os.WriteFile(file, []byte(profile), 0o600); err != nil {
		os.RemoveAll(scratch)
		return nil, err
	}
	proxy, err := connectproxy.Listen(domains)
	if err != nil {
		os.RemoveAll(scratch)
		return nil, err
	}
	address := "http://" + proxy.Addr().String()
	cmd := exec.CommandContext(context.Background(), "/usr/bin/sandbox-exec", "-f", file, executable, "acp")
	cmd.Dir = paths.Worktree
	cmd.Env = append(sandboxEnviron(environ, config), "HTTPS_PROXY="+address, "HTTP_PROXY="+address, "https_proxy="+address, "http_proxy="+address,
		"NO_PROXY=127.0.0.1,localhost", "no_proxy=127.0.0.1,localhost", "OPENCODE_CONFIG_CONTENT="+config, "TMPDIR="+paths.Cache, "npm_config_cache="+filepath.Join(paths.Cache, "npm"))
	return &SandboxedCommand{Cmd: cmd, proxy: proxy, scratch: scratch}, nil
}

// resolveAll turns every path into the real one the profile must name; a path that does not exist yet stays as it is under its real parent.
func resolveAll(paths *SandboxPaths) error {
	for _, list := range []*[]string{&paths.ReadDirs, &paths.WriteDirs, &paths.ReadFiles} {
		for index, path := range *list {
			resolved, err := resolveMissingPath(path)
			if err != nil {
				return err
			}
			(*list)[index] = resolved
		}
	}
	for _, path := range []*string{&paths.Worktree, &paths.GitDir, &paths.CommonDir, &paths.Cache, &paths.Config, &paths.Socket} {
		if *path == "" {
			continue
		}
		resolved, err := resolveMissingPath(*path)
		if err != nil {
			return err
		}
		*path = resolved
	}
	return nil
}

func listenerSnapshot() ([]int, error) {
	out, err := exec.CommandContext(context.Background(), "/usr/sbin/lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fn").Output()
	if err != nil && len(out) == 0 {
		return nil, errors.New("cannot list listening ports")
	}
	return ListenerPorts(bytes.NewReader(out))
}

// commonGitDir is the repository's own git directory when the session's is a linked worktree's: its objects and refs are there, so the
// session needs it to commit, and its config and hooks are denied. A linked worktree's directory names it in its commondir file, as git
// reads it; "" for a plain repository, whose git directory is its own.
func commonGitDir(gitDir string) string {
	raw, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return ""
	}
	common := strings.TrimSpace(string(raw))
	if common == "" {
		return ""
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitDir, common)
	}
	if resolved, err := filepath.EvalSymlinks(gitDir); err == nil {
		gitDir = resolved
	}
	if resolved, err := filepath.EvalSymlinks(common); err == nil {
		common = resolved
	}
	if common == gitDir {
		return ""
	}
	return common
}
