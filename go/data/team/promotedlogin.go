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
	// A retry after an interrupted promotion can reuse the metadata folder.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if vendor != DefaultVendor {
		if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte(vendor+"\n"), 0o600); err != nil {
			return err
		}
	}
	store := protected.New(home)
	if err := store.Ensure(sessiontoken.RelayNS); err != nil {
		return err
	}
	return store.Put(sessiontoken.RelayNS, promotedLoginPrefix+folder, config)
}

func promotedLogin(home, accountDir string) string {
	if filepath.Dir(accountDir) != paths.AccountsDir(home) {
		return ""
	}
	folder := filepath.Base(accountDir)
	config, _ := protected.New(home).Get(sessiontoken.RelayNS, promotedLoginPrefix+folder)
	if strings.HasPrefix(config, paths.AccountsDir(home)+string(filepath.Separator)) {
		return config
	}
	if lender, ok := paths.Getenv("PROMOTED_ACCOUNTS_HOME"); ok && lender != "" &&
		strings.HasPrefix(config, paths.AccountsDir(lender)+string(filepath.Separator)) {
		return config
	}
	return ""
}
