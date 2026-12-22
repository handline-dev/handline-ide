package team

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/kit/paths"
)

// RateLimitTier is the tier the vendor's own config file holds for the logged-in account (oauthAccount in .claude.json), the user's
// over the organization's; "" when there is none.
func RateLimitTier(configDir string) string {
	o := readOAuthAccount(configDir)
	if o.User != nil && *o.User != "" {
		return *o.User
	}
	if o.Org != nil {
		return *o.Org
	}
	return ""
}

// oauthAccount is what Claude Code's .claude.json says of the logged-in account.
type oauthAccount struct {
	Email string  `json:"emailAddress"`
	User  *string `json:"userRateLimitTier"`
	Org   *string `json:"organizationRateLimitTier"`
}

func readOAuthAccount(configDir string) oauthAccount {
	var data struct {
		OAuth oauthAccount `json:"oauthAccount"`
	}
	if b, err := os.ReadFile(filepath.Join(configDir, ".claude.json")); err == nil {
		_ = json.Unmarshal(b, &data)
	}
	return data.OAuth
}

func (a Accounts) identityFile(acct string) string {
	return filepath.Join(paths.AccountDir(a.Home, acct), "identity.json")
}

// RecordedEmail is the email of the Anthropic account this account was set up with (identity.json); "" when none was recorded.
func (a Accounts) RecordedEmail(acct string) string {
	var data struct {
		Email string `json:"email"`
	}
	if b, err := os.ReadFile(a.identityFile(acct)); err == nil {
		_ = json.Unmarshal(b, &data)
	}
	return data.Email
}

// Email is the email of the Anthropic account this account was set up with: the one recorded at its login, else the one Claude Code
// says it is logged in to now. "" when neither is known. It records nothing: only a login does (WrongLogin).
func (a Accounts) Email(acct string) string {
	if want := a.RecordedEmail(acct); want != "" {
		return want
	}
	dir, err := AccountConfigDir(a.Home, acct)
	if err != nil || AccountVendor(a.Home, acct) != DefaultVendor {
		return ""
	}
	return readOAuthAccount(dir).Email
}

// recordEmail writes email into the account's identity.json, keeping the record's other fields as they are. A record that does not
// read is begun anew.
func (a Accounts) recordEmail(acct, email string) error {
	var rec map[string]json.RawMessage
	if b, err := os.ReadFile(a.identityFile(acct)); err == nil {
		_ = json.Unmarshal(b, &rec)
	}
	if rec == nil {
		rec = map[string]json.RawMessage{}
	}
	rec["email"], _ = json.Marshal(email)
	text, _ := json.Marshal(rec)
	// Written aside and renamed in, so a reader at the same time sees the old record or the new, never a truncated one.
	tmp := a.identityFile(acct) + ".tmp"
	if err := os.WriteFile(tmp, text, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, a.identityFile(acct))
}

// WrongLogin is, in one line, how a claude account is logged in to an Anthropic account other than the one recorded for it, naming
// the other accounts recorded with that one; "" when it is the recorded one or either is unknown. With none recorded, it records the
// logged-in one. The line names no email: it goes to the log and the accounts topic.
func (a Accounts) WrongLogin(acct string) string {
	dir, err := AccountConfigDir(a.Home, acct)
	if err != nil || AccountVendor(a.Home, acct) != DefaultVendor {
		return ""
	}
	got := readOAuthAccount(dir).Email
	want := a.RecordedEmail(acct)
	if got == "" {
		return ""
	}
	if want == "" {
		_ = a.recordEmail(acct, got) // recorded at the next look when not now
		return ""
	}
	return a.wrongLoginEmail(acct, want, got)
}

// WrongCandidateLogin compares a candidate without recording its identity.
// With no saved identity, the current login itself supplies the expected account.
func (a Accounts) WrongCandidateLogin(acct, vendor, previous, candidate string) string {
	if vendor != DefaultVendor {
		return ""
	}
	want := a.RecordedEmail(acct)
	if want == "" {
		want = readOAuthAccount(previous).Email
	}
	got := readOAuthAccount(candidate).Email
	if want != "" && got == "" {
		return "the new login did not confirm the account identity"
	}
	return a.wrongLoginEmail(acct, want, got)
}

func (a Accounts) wrongLoginEmail(acct, want, got string) string {
	if want == "" || got == "" || strings.EqualFold(got, want) {
		return ""
	}
	var same []string
	for _, other := range paths.ListAccounts(a.Home) {
		if other != acct && strings.EqualFold(a.RecordedEmail(other), got) {
			same = append(same, other)
		}
	}
	why := "logged in to a different Anthropic account than the one this account was set up with"
	if len(same) > 0 {
		why += ": the same Anthropic account as " + strings.Join(same, ", ")
	}
	return why
}
