package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"
)

// discoveryEnv excludes account and team secrets from pre-sandbox config discovery.
func discoveryEnv(environ []string, scratch string) ([]string, string, error) {
	values := map[string]string{}
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	for _, key := range []string{"OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG_CONTENT"} {
		if _, exists := values[key]; exists {
			return nil, "", errors.New("external opencode config overrides are not supported")
		}
	}
	home := values["HOME"]
	config := values["XDG_CONFIG_HOME"]
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	if !filepath.IsAbs(home) || !filepath.IsAbs(config) || !filepath.IsAbs(scratch) {
		return nil, "", errors.New("opencode discovery requires absolute home and config paths")
	}
	env := []string{
		"PATH=" + values["PATH"], "HOME=" + home, "TMPDIR=" + scratch, "XDG_CONFIG_HOME=" + config,
		"XDG_DATA_HOME=" + filepath.Join(scratch, "data"), "XDG_STATE_HOME=" + filepath.Join(scratch, "state"),
		"XDG_CACHE_HOME=" + filepath.Join(scratch, "cache"), "OPENCODE_DISABLE_PROJECT_CONFIG=1",
		"OPENCODE_DISABLE_CLAUDE_CODE=1", "OPENCODE_DISABLE_AUTOUPDATE=1",
	}
	return env, config, nil
}

// discoverySources checks every source before reading provider values.
func discoverySources(data []byte, configHome string) error {
	var sources []struct {
		Path *string `json:"path"`
	}
	if err := json.Unmarshal(data, &sources); err != nil || sources == nil {
		return errors.New("invalid opencode config sources")
	}
	allowed := []string{filepath.Join(configHome, "opencode"), "/Library/Application Support/opencode"}
	plists := []string{"/Library/Managed Preferences/ai.opencode.managed.plist"}
	if account, err := user.Current(); err == nil && account.Username != "" && account.Username != "." && account.Username != ".." && !strings.ContainsAny(account.Username, "/\x00") {
		plists = append(plists, filepath.Join("/Library/Managed Preferences", account.Username, "ai.opencode.managed.plist"))
	}
	for _, source := range sources {
		if source.Path == nil || *source.Path == "" {
			return errors.New("untrusted opencode config source")
		}
		if !filepath.IsAbs(*source.Path) {
			return errors.New("untrusted opencode config source")
		}
		resolved, err := filepath.EvalSymlinks(*source.Path)
		if err != nil {
			return errors.New("cannot resolve opencode config source")
		}
		ok := false
		for _, plist := range plists {
			canonical, err := filepath.EvalSymlinks(plist)
			if err == nil && canonical == resolved && *source.Path == plist {
				ok = true
			}
		}
		for _, root := range allowed {
			canonical, err := filepath.EvalSymlinks(root)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(canonical, resolved)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				ok = true
				break
			}
		}
		if !ok {
			return errors.New("untrusted opencode config source")
		}
	}
	return nil
}

// DiscoverProvider returns only the configured provider's network target, never config values or command output.
func DiscoverProvider(executable, provider, worktree, gitDir string, environ []string) (string, error) {
	scratch, err := os.MkdirTemp("", "opencode-discovery-")
	if err != nil {
		return "", errors.New("cannot create opencode discovery directory")
	}
	defer os.RemoveAll(scratch)
	env, config, err := discoveryEnv(environ, scratch)
	if err != nil {
		return "", err
	}
	if err := discoveryConfigLocation(config, worktree, gitDir); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "debug", "config", "--standalone")
	cmd.Dir, cmd.Env = scratch, env
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", errors.New("cannot start opencode config discovery")
	}
	if err := cmd.Start(); err != nil {
		return "", errors.New("cannot start opencode config discovery")
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, 4*1024*1024+1))
	if len(data) > 4*1024*1024 {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if readErr != nil || waitErr != nil || len(data) > 4*1024*1024 {
		return "", errors.New("opencode config discovery failed")
	}
	if err := discoverySources(data, config); err != nil {
		return "", err
	}
	base, err := DebugConfigBaseURL(bytes.NewReader(data), provider, worktree, gitDir)
	if err != nil || base == "" {
		return "", err
	}
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil {
		return "", errors.New("invalid opencode provider address")
	}
	host := parsed.Hostname()
	if parsed.Scheme == "http" && !isLoopbackHost(host) {
		// a CONNECT-only proxy cannot carry plain http, and the sandbox can name only localhost or any host
		return "", errors.New("opencode provider must be https or on a loopback address: " + parsed.Scheme + "://" + parsed.Host)
	}
	port := parsed.Port()
	if port == "" {
		if parsed.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return net.JoinHostPort(host, port), nil
}

func isLoopbackHost(host string) bool {
	address := net.ParseIP(host)
	return host == "localhost" || (address != nil && address.IsLoopback())
}

func discoveryConfigLocation(config, worktree, gitDir string) error {
	root := filepath.Join(config, "opencode")
	resolved, err := resolveMissingPath(root)
	if err != nil {
		return errors.New("cannot resolve opencode config directory")
	}
	for _, unsafe := range []string{worktree, gitDir} {
		if unsafe == "" {
			continue
		}
		canonical, err := filepath.EvalSymlinks(unsafe)
		if err != nil {
			return errors.New("cannot resolve sandbox root")
		}
		rel, err := filepath.Rel(canonical, resolved)
		if err != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return errors.New("opencode config directory is writable by the session")
		}
	}
	return nil
}

func resolveMissingPath(path string) (string, error) {
	current := path
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}
