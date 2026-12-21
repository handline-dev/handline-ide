package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/paths"
)

func TestLoginHomeKeepsAccountsSeparateByHandlineSignIn(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	for _, test := range []struct {
		name, macEmail, engineEmail string
		shared                      bool
	}{
		{"different", "one@example.com", "two@example.com", false},
		{"same", "one@example.com", "One@example.com", true},
		{"unknown engine", "one@example.com", "", true},
		{"unknown Mac", "", "one@example.com", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			mac, engine := t.TempDir(), t.TempDir()
			if test.macEmail != "" {
				err := accountsrv.Save(mac, accountsrv.Kept{Server: "https://accounts.example.test", Key: "test", Email: test.macEmail, Own: true})
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := accountsrv.KeepLoginOwner(engine, accountsrv.LoginOwnerKey(test.engineEmail)); err != nil {
				t.Fatal(err)
			}
			seed := func(home, email string) {
				t.Helper()
				dir := paths.AccountDir(home, "account1")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "identity.json"), []byte(`{"email":"`+email+`"}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			teamtest.DB(t, mac)
			if _, err := (team.Accounts{Home: mac}).Add("account1", "claude"); err != nil {
				t.Fatal(err)
			}
			seed(mac, "mac@example.com")
			seed(engine, "engine@example.com")
			selected := LoginHome(engine, mac)
			owner := "engine@example.com"
			if test.shared {
				owner = "mac@example.com"
			}
			if got := LoggedInAccounts(selected); len(got) != 1 || got[0].Name != "account1" || got[0].Email != owner {
				t.Fatalf("account1 did not come from the selected home: %+v", got)
			}
			seed(selected, "updated@example.com")
			if !test.shared && (team.Accounts{Home: mac}).Email("account1") != "mac@example.com" {
				t.Fatal("changing the engine's login changed the Mac's login")
			}
		})
	}
}

func TestPromotionKeepsTheSelectedPhysicalLoginFolder(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	for _, shared := range []bool{false, true} {
		engine, mac := t.TempDir(), t.TempDir()
		accountDir := teamtest.AccountDir(t, engine, "account1")
		macDir := filepath.Join(teamtest.AccountDir(t, mac, "account1"), ".claude")
		engineDir := filepath.Join(paths.AccountsDir(engine), paths.Unregistered, "account1", ".claude")
		for _, dir := range []string{macDir, engineDir} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		selected, want := engine, engineDir
		if shared {
			selected, want = mac, macDir
		}
		t.Setenv("HANDLINE_PROMOTED_ACCOUNTS_HOME", selected)
		rel, err := filepath.Rel(selected, want)
		if err != nil {
			t.Fatal(err)
		}
		cfg := Config{Home: engine, AccountsHome: selected, DBFile: paths.DBFile(engine), Log: t.Logf}
		(&Runner{cfg: cfg}).keepPromotionLogins(map[string]any{filepath.Base(accountDir): rel})
		if err := (&Runner{cfg: cfg}).bindPromotionLogins(); err != nil {
			t.Fatal(err)
		}
		if got, err := team.AccountConfigDir(engine, "account1"); err != nil || got != want {
			t.Fatalf("promoted login path = %q, %v; want %q", got, err, want)
		}
		if shared {
			t.Setenv("HANDLINE_PROMOTED_ACCOUNTS_HOME", engine)
			if got, _ := team.AccountConfigDir(engine, "account1"); got != filepath.Join(accountDir, ".claude") {
				t.Fatalf("unauthorized shared login was still found at %q", got)
			}
		}
	}
}
