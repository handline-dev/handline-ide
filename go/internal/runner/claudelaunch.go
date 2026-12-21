package runner

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/handline/handline/go/internal/claudetrust"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/protocol/rpc"
)

// setupBorrowedClaude keeps the borrowed account's login and uses the engine's synced user settings.
func (r *Runner) setupBorrowedClaude(out map[string]any, env []string, agentDir, cwd string) error {
	argv, accountDir := homefiles.Strings(out["argv"]), launchEnvValue(env, "CLAUDE_CONFIG_DIR")
	settings, err := r.borrowedClaudeSettings(cwd, accountDir)
	if err != nil {
		return rpc.Refused(err.Error(), "launch", "")
	}
	shared := filepath.Join(r.cfg.Home, "shared")
	argv, addedDirs, launch, err := borrowedClaudeArgs(argv)
	if err != nil {
		return rpc.Refused(err.Error(), "launch", "")
	}
	// The retention value applies to every transcript in the borrowed account.
	delete(launch, "cleanupPeriodDays")
	mergeClaudeSettings(settings, launch)
	env = slices.DeleteFunc(env, func(entry string) bool {
		return strings.HasPrefix(entry, "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=") ||
			strings.HasPrefix(entry, "CLAUDE_CODE_PLUGIN_CACHE_DIR=")
	})
	if _, err := os.Stat(filepath.Join(shared, ".claude", "CLAUDE.md")); err == nil {
		excludes := make([]any, 0, 2*len(addedDirs))
		for _, dir := range addedDirs {
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(cwd, dir)
			}
			if filepath.Clean(dir) != shared {
				excludes = append(excludes, filepath.Join(dir, "CLAUDE.md"), filepath.Join(dir, ".claude", "**"))
			}
		}
		mergeClaudeSettings(settings, map[string]any{"claudeMdExcludes": excludes})
		env = append(env, "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=1")
	}
	env = append(env, "CLAUDE_CODE_PLUGIN_CACHE_DIR="+filepath.Join(r.cfg.Home, "plugins"))
	path, err := writeBorrowedClaudeSettings(r.cfg.Home, agentDir, settings)
	if err != nil {
		return rpc.Refused("could not write the engine’s Claude settings: "+err.Error(), "launch", "")
	}
	if err := trustBorrowedClaudeShared(r.cfg.Home, accountDir); err != nil {
		return rpc.Refused("could not mark the engine’s shared folder trusted in Claude: "+err.Error(), "launch", "")
	}
	out["argv"] = append(append(argv[:1:1], "--setting-sources", "project,local", "--add-dir", shared, "--settings", path), argv[1:]...)
	out["env"] = env
	return nil
}

// The synced folder belongs to the engine. Trust that path only, even if the engine is inside a repository.
func trustBorrowedClaudeShared(home, accountDir string) error {
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return err
	}
	shared, realShared := filepath.Join(home, "shared"), filepath.Join(realHome, "shared")
	info, err := os.Lstat(realShared)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("the shared path must be a directory inside the engine home")
	}
	keys := []string{shared}
	if realShared != shared {
		keys = append(keys, realShared)
	}
	outcome, err := claudetrust.Grant(claudetrust.ConfigFile(accountDir), keys)
	if err != nil {
		return err
	}
	if outcome != claudetrust.Granted && outcome != claudetrust.Unchanged {
		return fmt.Errorf("the account’s Claude config is %s", outcome)
	}
	return nil
}

func writeBorrowedClaudeSettings(home, agentDir string, settings map[string]any) (string, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := root.MkdirAll(agentDir, 0o700); err != nil {
		return "", err
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return "", err
	}
	path := filepath.Join(agentDir, "claude-launch-settings.json")
	temporary := path + "." + rand.Text() + ".tmp"
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Remove(temporary) }()
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", err
	}
	if err := root.Rename(temporary, path); err != nil {
		return "", err
	}
	return filepath.Join(home, path), nil
}

func launchEnvValue(env []string, key string) string {
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, key+"="); ok {
			return value
		}
	}
	return ""
}

func (r *Runner) borrowedClaudeSettings(cwd, accountDir string) (map[string]any, error) {
	data, err := os.ReadFile(filepath.Join(r.cfg.Home, claudeSettings))
	if err != nil {
		return nil, fmt.Errorf("could not read the synced Claude settings: %w", err)
	}
	settings, err := decodeClaudeSettings(data)
	if err != nil {
		return nil, fmt.Errorf("could not read the synced Claude settings: %w", err)
	}
	for _, name := range []string{"settings.json", "settings.local.json"} {
		project, err := readClaudeSettings(filepath.Join(cwd, ".claude", name))
		if err == nil {
			leaveClaudeProjectSettings(settings, project)
		}
	}
	delete(settings, "cleanupPeriodDays")
	if accountDir == "" {
		return nil, errors.New("the borrowed Claude account has no settings folder")
	}
	account, err := readClaudeSettings(filepath.Join(accountDir, "settings.json"))
	if err != nil {
		return nil, fmt.Errorf("could not read the borrowed Claude account’s transcript retention setting: %w", err)
	}
	if retention, ok := account["cleanupPeriodDays"]; ok {
		settings["cleanupPeriodDays"] = retention
	}
	return settings, nil
}

func readClaudeSettings(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeClaudeSettings(data)
}

func decodeClaudeSettings(data []byte) (map[string]any, error) {
	var settings map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if !json.Valid(data) || decoder.Decode(&settings) != nil || settings == nil {
		return nil, errors.New("expected a JSON object")
	}
	return settings, nil
}

// A scalar in a project file already wins over user settings. Putting it in --settings would reverse that order.
func leaveClaudeProjectSettings(shared, project map[string]any) {
	for key, value := range project {
		switch value := value.(type) {
		case map[string]any:
			if nested, ok := shared[key].(map[string]any); ok {
				leaveClaudeProjectSettings(nested, value)
			}
		case []any:
		default:
			delete(shared, key)
		}
	}
}

func mergeClaudeSettings(base, launch map[string]any) {
	for key, value := range launch {
		switch value := value.(type) {
		case map[string]any:
			if previous, ok := base[key].(map[string]any); ok {
				mergeClaudeSettings(previous, value)
				continue
			}
		case []any:
			if previous, ok := base[key].([]any); ok {
				merged := make([]any, 0, len(previous)+len(value))
				for _, item := range slices.Concat(previous, value) {
					if !slices.ContainsFunc(merged, func(existing any) bool { return reflect.DeepEqual(existing, item) }) {
						merged = append(merged, item)
					}
				}
				base[key] = merged
				continue
			}
		}
		base[key] = value
	}
}

// borrowedClaudeArgs replaces the generated settings and preserves the rest of the launch, including its prompt separator.
func borrowedClaudeArgs(argv []string) ([]string, []string, map[string]any, error) {
	if len(argv) == 0 {
		return nil, nil, nil, errors.New("the main computer sent no Claude launch command")
	}
	args, addedDirs, settings := []string{argv[0]}, []string{}, map[string]any{}
	for at := 1; at < len(argv); at++ {
		flag, inline, assigned := strings.Cut(argv[at], "=")
		switch flag {
		case "--":
			return append(args, argv[at:]...), addedDirs, settings, nil
		case "--settings", "--setting-sources":
			if !assigned && at+1 < len(argv) {
				at++
				inline = argv[at]
			}
			if flag == "--settings" {
				layer, err := decodeClaudeSettings([]byte(inline))
				if err != nil {
					return nil, nil, nil, fmt.Errorf("could not read the Claude launch settings sent by the main computer: %w", err)
				}
				settings = layer
			}
		case "--add-dir":
			args = append(args, argv[at])
			if assigned {
				addedDirs = append(addedDirs, inline)
				continue
			}
			for at+1 < len(argv) && !strings.HasPrefix(argv[at+1], "-") {
				at++
				args = append(args, argv[at])
				addedDirs = append(addedDirs, argv[at])
			}
		case "--model", "--append-system-prompt", "--disallowedTools", "--effort", "--mcp-config", "--permission-mode", "--resume":
			args = append(args, argv[at])
			if !assigned && at+1 < len(argv) {
				at++
				args = append(args, argv[at])
			}
		default:
			args = append(args, argv[at])
		}
	}
	return args, addedDirs, settings, nil
}
