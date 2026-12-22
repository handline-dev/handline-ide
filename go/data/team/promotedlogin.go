package team

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

const promotedLoginPrefix = "promoted-login-"

// KeepPromotedLogin attaches a restored board account to the config directory
// it used as a runner. The board keeps its own account metadata.
func KeepPromotedLogin(home, folder, config string) error {
	dir := filepath.Join(paths.AccountsDir(home), folder)
	if filepath.Dir(config) == dir {
		return nil
	}
	vendor := vendorOfFolder(filepath.Dir(config))
	if CheckVendor(vendor) != nil || filepath.Base(config) != ConfigDirName(vendor) {
		return nil
	}
	if ownsLoginConfig(dir, vendor, loginConfig(home, dir)) {
		return nil // a reauthentication on the restored board already replaced the runner login
	}
	// A retry after an interrupted promotion can reuse the metadata folder.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if vendor != DefaultVendor {
		if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte(vendor+"\n"), 0o600); err != nil {
			return err
		}
	}
	return keepLoginConfig(home, dir, config)
}

// loginConfigName keeps the original protected entry for registered accounts.
// Runner-created accounts live in a separate, unregistered directory.
func loginConfigName(home, accountDir string) string {
	root := paths.AccountsDir(home)
	switch filepath.Dir(accountDir) {
	case root:
		return promotedLoginPrefix + filepath.Base(accountDir)
	case filepath.Join(root, paths.Unregistered):
		return promotedLoginPrefix + "." + filepath.Base(accountDir)
	default:
		return ""
	}
}

func keepLoginConfig(home, accountDir, config string) error {
	return protected.New(home).Put(sessiontoken.RelayNS, loginConfigName(home, accountDir), config)
}

func loginConfig(home, accountDir string) string {
	name := loginConfigName(home, accountDir)
	if name == "" {
		return ""
	}
	config, _ := protected.New(home).Get(sessiontoken.RelayNS, name)
	if strings.HasPrefix(config, paths.AccountsDir(home)+string(filepath.Separator)) {
		return config
	}
	if lender, ok := paths.Getenv("PROMOTED_ACCOUNTS_HOME"); ok && lender != "" &&
		strings.HasPrefix(config, paths.AccountsDir(lender)+string(filepath.Separator)) {
		return config
	}
	return ""
}
