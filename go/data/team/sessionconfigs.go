package team

import "github.com/handline/handline/go/kit/paths"

// SessionConfigDirs is each config directory a running session of acct may keep its record in: the active one first, then those a later
// login replaced and not yet retired. A session keeps the directory it was started with, so a sign-in does not move it. With an error
// the active one is still returned when it is known.
func SessionConfigDirs(home, acct string) ([]string, error) {
	active, err := AccountConfigDir(home, acct)
	if err != nil {
		return nil, err
	}
	accountDir := paths.AccountDir(home, acct)
	retired, err := retiredLogins(home, accountDir)
	if err != nil {
		return []string{active}, err
	}
	vendor := AccountVendor(home, acct)
	dirs := []string{active}
	for _, login := range retired {
		// A discarded candidate was never launched on; a directory borrowed from another folder is that account's to list.
		if !login.Discard && login.Dir != active && ownsLoginConfig(accountDir, vendor, login.Dir) {
			dirs = append(dirs, login.Dir)
		}
	}
	return dirs, nil
}
