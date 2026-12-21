package runner

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/kit/paths"
)

const claudeSettings = "shared/.claude/settings.json"
const runnerHookBin = "HANDLINE_RUNNER_HL"
const sharedCodexCommand = `/bin/sh -c 'fallback=$1; shift; exec "${` + runnerHookBin + `:-${HANDLINE_BIN:-$fallback}}" "$@"' hl `

func installAgentHooks(cfg Config) error {
	hooks := codex.Hooks{Host: agenthost.Host(cfg.Home)}
	if err := hooks.Install(shellQuote(cfg.HL)); err != nil {
		return err
	}
	if cfg.AccountsHome != cfg.Home {
		hooks = codex.Hooks{Host: agenthost.Host(cfg.AccountsHome)}
		// An account can also be used by the Mac's own daemon. Its shared hook
		// selects the runner executable only inside a runner session.
		previous := strings.TrimPrefix(hooks.Executable(), sharedCodexCommand)
		fallback, _ := term.CommandWord(previous)
		if err := hooks.Install(sharedCodexCommand + shellQuote(cmp.Or(fallback, "hl"))); err != nil {
			return err
		}
	}
	// The board may be set aside on a runner. The physical folders are still
	// there, and Codex uses the same config directory it had before the join.
	for _, accounts := range []string{paths.AccountsDir(cfg.AccountsHome), filepath.Join(paths.AccountsDir(cfg.AccountsHome), paths.Unregistered)} {
		folders, _ := os.ReadDir(accounts)
		for _, folder := range folders {
			if !folder.IsDir() || strings.HasPrefix(folder.Name(), ".") {
				continue
			}
			account := filepath.Join(accounts, folder.Name())
			vendor, _ := os.ReadFile(filepath.Join(account, "vendor"))
			if strings.TrimSpace(string(vendor)) != codex.Vendor {
				continue
			}
			dir := filepath.Join(account, team.ConfigDirName(codex.Vendor))
			if err := linkCodexHooks(hooks.Target(), dir); err != nil && !errors.Is(err, os.ErrNotExist) {
				cfg.Log("runner: could not link Codex hooks: %v", err)
			}
		}
	}
	claude := claudecode.Hooks{Host: agenthost.Host(cfg.Home)}
	// This also fixes settings left by an older runner before it next links.
	settings, err := os.ReadFile(claude.Target())
	if errors.Is(err, os.ErrNotExist) {
		settings, err = []byte("{}"), nil
	}
	if err == nil {
		err = applyAgentFiles(cfg, []homefiles.File{{Path: claudeSettings, Data: settings, Mode: 0o600}}, nil)
	}
	if err != nil {
		cfg.Log("runner: Claude settings could not be localized: %v", err)
	}
	return nil
}

func linkCodexHooks(target, configDir string) error {
	err := os.Symlink(target, filepath.Join(configDir, "hooks.json"))
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}

func applyAgentFiles(cfg Config, files []homefiles.File, deleted []string) error {
	host := agenthost.Host(cfg.Home)
	host.Socket = cmp.Or(cfg.Socket, host.Socket)
	transform := func(settings []byte) ([]byte, error) {
		return (claudecode.Hooks{Host: host}).LocalSettings(settings, shellQuote(cfg.HL))
	}
	return homefiles.ApplyWith(cfg.Home, files, deleted, map[string]func([]byte) ([]byte, error){claudeSettings: transform})
}
