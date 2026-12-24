package team

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
)

// LoginCandidate is a fresh vendor config in the account's folder. Its path is
// fixed from the first vendor call because credentials can be keyed to it.
type LoginCandidate struct {
	Dir string

	home, account, accountDir, vendor, previous string
}

// NewLoginCandidate prepares the same shared files as an account Add. The
// caller holds the account login lock until the candidate settles.
func NewLoginCandidate(home, account, vendor, previous string) (*LoginCandidate, error) {
	accountDir := paths.AccountDir(home, account)
	if loginConfigName(home, accountDir) == "" {
		return nil, errors.New("the account has no config location")
	}
	generations := filepath.Join(accountDir, "logins")
	if err := os.Mkdir(generations, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	if info, err := os.Lstat(generations); err != nil || !info.IsDir() {
		return nil, errors.New("the account's login generations are not a directory")
	}
	generation, err := os.MkdirTemp(generations, "login-")
	if err != nil {
		return nil, err
	}
	if err := prepareAccountConfig(home, generation, vendor, nil); err != nil {
		_ = os.RemoveAll(generation)
		return nil, err
	}
	candidate := &LoginCandidate{Dir: filepath.Join(generation, ConfigDirName(vendor)),
		home: home, account: account, accountDir: accountDir, vendor: vendor, previous: previous}
	// Record cleanup before the child can write a credential, including when
	// the daemon exits before it can reap the child.
	if err := rememberRetiredLogin(home, accountDir, vendor, retiredLogin{Dir: candidate.Dir, Discard: true}); err != nil {
		_ = os.RemoveAll(generation)
		return nil, err
	}
	return candidate, nil
}

// Promote attaches the account to the candidate after linking its session state.
// The caller holds the account login lock and has verified the candidate's identity.
func (c *LoginCandidate) Promote() error {
	active, err := AccountConfigDir(c.home, c.account)
	if err != nil || active != c.previous || paths.AccountDir(c.home, c.account) != c.accountDir {
		return errors.New("the account's active login changed")
	}
	if _, err := os.Stat(filepath.Join(c.accountDir, ".removing")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("the account is being removed")
	}
	if !physicalLoginConfig(c.accountDir, c.Dir) {
		return errors.New("the candidate config directory changed")
	}
	made, err := c.linkSessionState()
	defer func() {
		for _, dir := range made {
			_ = os.Remove(dir) // roll back only directories that are still empty
		}
	}()
	if err != nil {
		return err
	}
	if c.vendor == "codex" {
		if err := linkPreviousCodexConfig(c.previous, c.Dir); err != nil {
			return err
		}
	}
	if err := rememberRetiredLogin(c.home, c.accountDir, c.vendor, retiredLogin{Dir: c.previous}); err != nil {
		return err
	}
	if err := keepLoginConfig(c.home, c.accountDir, c.Dir); err != nil {
		return err
	}
	made = nil
	return nil
}

func linkPreviousCodexConfig(previous, candidate string) error {
	target, err := filepath.EvalSymlinks(filepath.Join(previous, "config.toml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	config := filepath.Join(candidate, "config.toml")
	if err := os.Remove(config); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Symlink(target, config)
}

// Discard logs out only the candidate, then removes it. The caller holds the
// account login lock and has reaped the login child.
func (c *LoginCandidate) Discard(run func([]string, map[string]string) int) error {
	if !physicalLoginConfig(c.accountDir, c.Dir) {
		return errors.New("the candidate config directory changed")
	}
	if err := retireLogin(retiredLogin{Dir: c.Dir, Discard: true}, c.vendor, run); err != nil {
		return err
	}
	return forgetRetiredLogin(c.home, c.accountDir, c.Dir)
}

// HoldAccountLogin serializes local vendor login changes across daemon and runner.
func HoldAccountLogin(home, account string) *lock.Hold {
	return lock.TakeSingleton(home, loginConfigName(home, paths.AccountDir(home, account)))
}

func sessionStateDirs(vendor string) []string {
	switch vendor {
	case DefaultVendor:
		return []string{"projects", "sessions", "file-history", "session-env", "todos", "plans", "shell-snapshots"}
	case "codex":
		return []string{"sessions", "rollouts", "archived_sessions"}
	default:
		return nil
	}
}

func (c *LoginCandidate) linkSessionState() (made []string, err error) {
	for _, item := range sessionStateDirs(c.vendor) {
		previous := filepath.Join(c.previous, item)
		if _, err := os.Lstat(previous); errors.Is(err, os.ErrNotExist) {
			if !ownsLoginConfig(c.accountDir, c.vendor, c.previous) {
				continue
			}
			if err := os.Mkdir(previous, 0o700); err == nil {
				made = append(made, previous)
			} else if !errors.Is(err, os.ErrExist) {
				return made, err
			}
		} else if err != nil {
			return made, err
		}
		target, err := filepath.EvalSymlinks(previous)
		if err != nil {
			return made, err
		}
		if info, err := os.Stat(target); err != nil || !info.IsDir() {
			return made, fmt.Errorf("%s is not a session directory", item)
		}
		link := filepath.Join(c.Dir, item)
		if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
			return made, err
		}
		if err := os.Symlink(target, link); err != nil {
			return made, err
		}
	}
	return made, nil
}

// CurrentLoginForLaunch resolves a path reported in a runner heartbeat against
// the current account pointer on that runner. A heartbeat sent before a
// successful login may still name the previous generation.
func CurrentLoginForLaunch(home, vendor, config string) string {
	root := paths.AccountsDir(home)
	rel, err := filepath.Rel(root, config)
	if err != nil || !filepath.IsLocal(rel) {
		return config
	}
	parts := strings.Split(rel, string(filepath.Separator))
	folderDepth := 1
	if parts[0] == paths.Unregistered {
		folderDepth++
	}
	if len(parts) <= folderDepth {
		return config
	}
	accountDir := filepath.Join(root, filepath.Join(parts[:folderDepth]...))
	if !ownsLoginConfig(accountDir, vendor, config) {
		return config
	}
	if active := loginConfig(home, accountDir); active != "" {
		return active
	}
	return config
}

// SupersededLogin is whether transcript was written by a session of account that was started on a config directory a later login
// replaced. A running session keeps the directory it was started with, so no login made since reaches it: only a restart does. A path
// outside the account's own directories says nothing.
func SupersededLogin(home, account, transcript string) bool {
	active, err := AccountConfigDir(home, account)
	if err != nil || transcript == "" {
		return false
	}
	accountDir := paths.AccountDir(home, account)
	under := func(dir string) bool { return strings.HasPrefix(transcript, dir+string(filepath.Separator)) }
	own := under(filepath.Join(accountDir, ConfigDirName(AccountVendor(home, account)))) || under(filepath.Join(accountDir, "logins"))
	return own && !under(active)
}
