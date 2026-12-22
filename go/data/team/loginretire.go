package team

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

type retiredLogin struct {
	Dir     string
	Since   time.Time
	Discard bool `json:",omitempty"`
}

// A launch can have its environment prepared before promotion and start its
// process shortly afterward. Give those launches time to become visible.
const RetiredLoginSettle = time.Minute

func retiredLoginName(home, accountDir string) string {
	if name := loginConfigName(home, accountDir); name != "" {
		return "retired-" + name
	}
	return ""
}

func retiredLogins(home, accountDir string) ([]retiredLogin, error) {
	text, ok := protected.New(home).Get(sessiontoken.RelayNS, retiredLoginName(home, accountDir))
	if !ok {
		return nil, nil
	}
	var entries []retiredLogin
	err := json.Unmarshal([]byte(text), &entries)
	return entries, err
}

// ownsLoginConfig distinguishes a generation this folder owns from a login
// promotion borrowed from another account folder. The latter may still serve
// the account that owns it.
func ownsLoginConfig(accountDir, vendor, dir string) bool {
	rel, err := filepath.Rel(accountDir, dir)
	if err != nil || !filepath.IsLocal(rel) || filepath.Base(rel) != ConfigDirName(vendor) {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	return len(parts) == 1 || len(parts) == 3 && parts[0] == "logins" && strings.HasPrefix(parts[1], "login-")
}

func rememberRetiredLogin(home, accountDir, vendor string, retired retiredLogin) error {
	if !ownsLoginConfig(accountDir, vendor, retired.Dir) {
		return nil
	}
	entries, err := retiredLogins(home, accountDir)
	if err != nil {
		return err
	}
	entries = slices.DeleteFunc(entries, func(entry retiredLogin) bool { return entry.Dir == retired.Dir })
	retired.Since = time.Now()
	return keepRetiredLogins(home, accountDir, append(entries, retired))
}

func keepRetiredLogins(home, accountDir string, entries []retiredLogin) error {
	store := protected.New(home)
	name := retiredLoginName(home, accountDir)
	if len(entries) == 0 {
		return store.Delete(sessiontoken.RelayNS, name)
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return store.Put(sessiontoken.RelayNS, name, string(data))
}

func forgetRetiredLogin(home, accountDir, dir string) error {
	entries, err := retiredLogins(home, accountDir)
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(entries, func(entry retiredLogin) bool { return entry.Dir == dir })
	return keepRetiredLogins(home, accountDir, kept)
}

// RetireAccountLogins logs out superseded credentials once their paths have no
// sessions. It keeps their directories for transcript and other state links.
func RetireAccountLogins(home, account string, now time.Time, inUse func(env, dir string) bool, run func([]string, map[string]string) int) error {
	accountDir := paths.AccountDir(home, account)
	entries, err := retiredLogins(home, accountDir)
	if err != nil || len(entries) == 0 {
		return err
	}
	hold := lock.TakeSingleton(home, loginConfigName(home, accountDir))
	if hold == nil {
		return nil
	}
	defer hold.Release()
	entries, err = retiredLogins(home, accountDir)
	if err != nil || len(entries) == 0 {
		return err
	}
	active, err := AccountConfigDir(home, account)
	if err != nil {
		return err
	}
	vendor := AccountVendor(home, account)
	var kept []retiredLogin
	var failed error
	for _, entry := range entries {
		// A failed or interrupted pointer write leaves the active login in this list.
		if entry.Dir == active || !ownsLoginConfig(accountDir, vendor, entry.Dir) {
			continue
		}
		if entry.Discard {
			if _, err := os.Lstat(entry.Dir); errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		if !physicalLoginConfig(accountDir, entry.Dir) || now.Sub(entry.Since) < RetiredLoginSettle ||
			inUse(ConfigDirEnv(vendor), entry.Dir) {
			kept = append(kept, entry)
			continue
		}
		if err := retireLogin(entry, vendor, run); err != nil {
			failed = errors.Join(failed, err)
			kept = append(kept, entry)
		}
	}
	if len(kept) != len(entries) {
		failed = errors.Join(failed, keepRetiredLogins(home, accountDir, kept))
	}
	return failed
}

func retireLogin(entry retiredLogin, vendor string, run func([]string, map[string]string) int) error {
	if entry.Discard {
		// A crash during promotion may leave links into the prior config.
		items := sessionStateDirs(vendor)
		if vendor == "codex" {
			items = append(items, "config.toml")
		}
		for _, item := range items {
			link := filepath.Join(entry.Dir, item)
			info, err := os.Lstat(link)
			switch {
			case errors.Is(err, os.ErrNotExist):
				continue
			case err != nil:
				return err
			case info.Mode()&os.ModeSymlink != 0:
				if err := os.Remove(link); err != nil {
					return err
				}
			}
		}
	}
	if err := logoutConfig(vendor, entry.Dir, run); err != nil {
		return err
	}
	if entry.Discard {
		return os.RemoveAll(filepath.Dir(entry.Dir))
	}
	return nil
}

// physicalLoginConfig refuses a replaced generation or a credential link
// that could make a vendor logout act on a different login.
func physicalLoginConfig(accountDir, dir string) bool {
	rel, err := filepath.Rel(accountDir, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	root, err := filepath.EvalSymlinks(accountDir)
	if err != nil {
		return false
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || real != filepath.Join(root, rel) {
		return false
	}
	for _, filename := range []string{".credentials.json", "auth.json"} {
		if info, err := os.Lstat(filepath.Join(dir, filename)); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

// logOutRetiredConfigs logs out the generations that would otherwise lose their paths.
// The caller holds the account login lock.
func logOutRetiredConfigs(home, accountDir, vendor, active string, run func([]string, map[string]string) int) error {
	entries, err := retiredLogins(home, accountDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Dir != active && ownsLoginConfig(accountDir, vendor, entry.Dir) && physicalLoginConfig(accountDir, entry.Dir) {
			if err := retireLogin(entry, vendor, run); err != nil {
				return err
			}
		}
	}
	if len(entries) > 0 {
		return keepRetiredLogins(home, accountDir, nil)
	}
	return nil
}

func deleteLoginConfig(home, accountDir string) error {
	store := protected.New(home)
	name := loginConfigName(home, accountDir)
	if _, ok := store.Get(sessiontoken.RelayNS, name); ok {
		return store.Delete(sessiontoken.RelayNS, name)
	}
	return nil
}

// logoutConfig delegates credential removal to the vendor, scoped to dir.
func logoutConfig(vendor, dir string, run func([]string, map[string]string) int) error {
	argv := facts(vendor).LogoutArgv()
	if len(argv) == 0 {
		return fmt.Errorf("%s has no logout command", vendor)
	}
	if run(argv, map[string]string{ConfigDirEnv(vendor): dir}) != 0 {
		if in, known := CredentialPresent(vendor, dir); !known || in {
			return fmt.Errorf("%s could not log out that config directory", vendor)
		}
	}
	return nil
}
