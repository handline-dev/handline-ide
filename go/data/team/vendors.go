package team

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
	_ "github.com/handline/handline/go/data/agenthost" // sets the user home and run dir agent.Run and the credential checks use
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// The vendors a driver exists for. Only what the account and agent files need is here: the
// name, the folder an account keeps its config in, how a login is told, how it is started.
const DefaultVendor = "claude"

// KnownVendors is the vendors with a driver, sorted: the agent CLIs that registered with package agent.
func KnownVendors() []string { return agent.Names() }

// UnknownVendor is the refusal for a vendor with no driver.
type UnknownVendor struct{ Vendor string }

func (e *UnknownVendor) Error() string {
	return fmt.Sprintf("no driver for vendor %q; known: %s", e.Vendor, strings.Join(KnownVendors(), ", "))
}

// CheckVendor is nil for a vendor with a driver.
func CheckVendor(vendor string) error {
	for _, v := range KnownVendors() {
		if v == vendor {
			return nil
		}
	}
	return &UnknownVendor{vendor}
}

// facts is the account facts of the vendor's agent CLI; a vendor with none is asked as the default is, as it always was.
func facts(vendor string) agent.Account {
	a, ok := agent.Lookup(vendor)
	if !ok {
		a, _ = agent.Lookup(DefaultVendor)
	}
	return a
}

// ConfigDirName is the folder under an account that the vendor's config-dir variable names.
func ConfigDirName(vendor string) string { return facts(vendor).ConfigDirName() }

// SessionRecordsDir is the folder of the vendor's config dir that holds a record per running session (agent.SessionRecords), "sessions"
// for one that names none, as Claude Code keeps them.
func SessionRecordsDir(vendor string) string {
	if r, ok := facts(vendor).(agent.SessionRecords); ok {
		return r.SessionRecordsDir()
	}
	return "sessions"
}

// ConfigDirEnv is the variable that moves the credential.
func ConfigDirEnv(vendor string) string { return facts(vendor).ConfigDirEnv() }

// LoginArgv is the command a human runs to log in.
func LoginArgv(vendor string) []string { return facts(vendor).LoginArgv() }

// WebLoginArgv is the command the daemon runs for a login the web page drives, with no terminal. ok is false for a vendor with no such login.
func WebLoginArgv(vendor string) (argv []string, ok bool) { return facts(vendor).WebLoginArgv() }

// WebLoginGivesCode is whether the vendor's web login prints a one-time code for the person to type at its URL (agent.DeviceCodeLogin).
func WebLoginGivesCode(vendor string) bool {
	d, ok := facts(vendor).(agent.DeviceCodeLogin)
	return ok && d.DeviceCodeLogin()
}

// WebLoginOpensBrowser is whether the vendor's web login opens its own sign-in page, which comes back by itself (agent.BrowserLogin).
func WebLoginOpensBrowser(vendor string) bool {
	b, ok := facts(vendor).(agent.BrowserLogin)
	return ok && b.WebLoginOpensBrowser()
}

// LocalLimits is whether the vendor's CLI keeps its account's limits in its own files (agent.LocalMeter).
func LocalLimits(vendor string) bool {
	_, ok := facts(vendor).(agent.LocalMeter)
	return ok
}

// AccountLimits is the account's limits as its CLI's own files last recorded them; ok is false when they name none yet, or its vendor's
// CLI keeps none there.
func AccountLimits(home, acct string) (agent.Limits, bool) {
	m, ok := facts(AccountVendor(home, acct)).(agent.LocalMeter)
	if !ok {
		return agent.Limits{}, false
	}
	dir, err := AccountConfigDir(home, acct)
	if err != nil {
		return agent.Limits{}, false
	}
	return m.Limits(dir)
}

// HooklessAccounts reads, for the accounts of home, the turns a CLI ends on an error without a hook (agent.HooklessTurns).
type HooklessAccounts struct{ Home string }

func (h HooklessAccounts) reader(acct string) (agent.HooklessTurns, bool) {
	r, ok := facts(AccountVendor(h.Home, acct)).(agent.HooklessTurns)
	return r, ok
}

func (h HooklessAccounts) Hookless(acct string) bool {
	_, ok := h.reader(acct)
	return ok
}

func (h HooklessAccounts) Transcript(acct, session string) string {
	r, ok := h.reader(acct)
	dir, err := AccountConfigDir(h.Home, acct)
	if !ok || err != nil {
		return ""
	}
	return r.Transcript(dir, session)
}

func (h HooklessAccounts) FailedTurn(acct, transcript string) (agent.FailedTurn, bool) {
	r, ok := h.reader(acct)
	if !ok || transcript == "" {
		return agent.FailedTurn{}, false
	}
	return r.FailedTurn(transcript)
}

// OneAccountPerSeat is whether the vendor's terms keep a session on its account at a limit (agent.OneAccountPerSeat).
func OneAccountPerSeat(vendor string) bool {
	o, ok := facts(vendor).(agent.OneAccountPerSeat)
	return ok && o.OneAccountPerSeat()
}

// AccountVendor is the vendor an account is an account of. An account that records none predates vendors and is the default's;
// a file that is there but empty is not a vendor, so it names none and every driver lookup refuses it.
func AccountVendor(home, acct string) string {
	return vendorOfFolder(paths.AccountDir(home, acct))
}

func vendorOfFolder(folder string) string {
	b, err := os.ReadFile(filepath.Join(folder, "vendor"))
	if err != nil {
		return DefaultVendor
	}
	return strings.TrimSpace(string(b))
}

// PinFor is the account a new agent of vendor is pinned to: the vendor's only account, for a vendor other than the default. "" for the
// default vendor, or with no or several accounts of the vendor.
func PinFor(home, vendor string) string {
	if vendor == "" || vendor == DefaultVendor {
		return ""
	}
	pin := ""
	for _, a := range paths.ListAccounts(home) {
		if AccountVendor(home, a) != vendor {
			continue
		}
		if pin != "" {
			return ""
		}
		pin = a
	}
	return pin
}

// AccountConfigDir is the directory the account's config-dir variable names; an error when its vendor has no driver.
func AccountConfigDir(home, acct string) (string, error) {
	v := AccountVendor(home, acct)
	if err := CheckVendor(v); err != nil {
		return "", err
	}
	if real, ok := paths.Getenv(LiveAccounts); ok && real != "" && inTestRoot() {
		folder, err := paths.AccountFolderReadOnly(real, acct) // the real home is read, never opened for writing
		_, sharable := facts(v).(agent.Sharable)
		switch {
		case err == nil && folder != "":
			return filepath.Join(paths.AccountsDir(real), folder, ConfigDirName(v)), nil
		case !sharable:
			return "", fmt.Errorf("live account %s: not in %s (%v)", acct, real, err)
		}
		// a login kept in one file (codex's auth.json) is not keyed by its folder's path: the run links it into the scratch home's own
	}
	accountDir := paths.AccountDir(home, acct)
	if config := loginConfig(home, accountDir); config != "" {
		return config, nil
	}
	return filepath.Join(accountDir, ConfigDirName(v)), nil
}

// LiveAccounts (HANDLINE_LIVE_ACCOUNTS) is the real home a live run takes its accounts' config dirs from: the keychain keeps a login
// under its config dir's exact path, so a scratch home's own path has none. Read only under a test root.
const LiveAccounts = "LIVE_ACCOUNTS"

func inTestRoot() bool { r, _ := paths.Getenv("TEST_ROOT"); return r != "" }

// CredentialPresent is whether the account's agent CLI finds a credential in configDir; known is false when this process cannot tell.
func CredentialPresent(vendor, configDir string) (present, known bool) {
	return facts(vendor).CredentialPresent(configDir)
}

// yamlFloat is a float in shortest round-trip digits, 1.0 for a whole number (yamlcompat.FloatRepr).
func yamlFloat(f float64) string { return yamlcompat.FloatRepr(f) }
