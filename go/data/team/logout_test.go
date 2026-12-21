package team_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

type logoutAccount struct {
	agent.Account
	active map[string]bool
}

func (logoutAccount) Name() string { return "test-logout" }

func (logoutAccount) ConfigDirName() string { return ".test-logout" }

func (logoutAccount) ConfigDirEnv() string { return "TEST_LOGOUT_CONFIG_DIR" }

func (logoutAccount) LogoutArgv() []string { return []string{"logout"} }

func (account logoutAccount) CredentialPresent(dir string) (bool, bool) {
	return account.active[dir], true
}

func TestLogOutLocalAccountsLeavesBorrowedConfigsAlone(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	home, other := t.TempDir(), t.TempDir()
	vendor := logoutAccount{active: map[string]bool{}}
	agent.Register(vendor)
	seed := func(folder string) string {
		t.Helper()
		config := filepath.Join(folder, vendor.ConfigDirName())
		if err := os.MkdirAll(config, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "vendor"), []byte(vendor.Name()), 0o600); err != nil {
			t.Fatal(err)
		}
		vendor.active[config] = true
		return config
	}
	root := paths.AccountsDir(home)
	registered := seed(filepath.Join(root, "registered"))
	unregistered := seed(filepath.Join(root, paths.Unregistered, "account1"))
	borrowed := seed(filepath.Join(paths.AccountsDir(other), "account1"))
	if err := os.Symlink(filepath.Dir(borrowed), filepath.Join(root, "borrowed")); err != nil {
		t.Fatal(err)
	}
	var calls []string
	err := team.LogOutLocalAccounts(home, func(argv []string, env map[string]string) int {
		config := env[vendor.ConfigDirEnv()]
		calls = append(calls, config)
		delete(vendor.active, config)
		return 0
	})
	if err != nil || !reflect.DeepEqual(calls, []string{registered, unregistered}) || !vendor.active[borrowed] {
		t.Fatalf("logout calls = %v, error = %v, borrowed login active = %v", calls, err, vendor.active[borrowed])
	}
}
