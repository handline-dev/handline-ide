package team

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

// A live run's scratch home takes its accounts' config dirs from HANDLINE_LIVE_ACCOUNTS, where the keychain keeps their logins.
func TestAccountConfigDirIsTheLiveAccountsOne(t *testing.T) {
	scratch, real := t.TempDir(), t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_"+LiveAccounts, "")
	got, err := AccountConfigDir(scratch, "theta")
	if err != nil || got != filepath.Join(paths.AccountDir(scratch, "theta"), ".claude") {
		t.Fatalf("unset: %q %v", got, err)
	}
	t.Setenv("HANDLINE_"+LiveAccounts, real)
	want := filepath.Join(accountDir(t, real, "theta"), ".claude")
	got, err = AccountConfigDir(scratch, "theta")
	if err != nil || got != want {
		t.Fatalf("set: %q %v", got, err)
	}
	if _, err := AccountConfigDir(scratch, "iota"); err == nil {
		t.Fatal("an account the real home has not")
	}
	// A codex account the real home has not is the scratch home's own: its login is a file the run links in, not keyed by the path.
	if err := os.MkdirAll(paths.AccountDir(scratch, "kappa"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.AccountDir(scratch, "kappa"), "vendor"), []byte("codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := AccountConfigDir(scratch, "kappa"); err != nil || got != filepath.Join(paths.AccountDir(scratch, "kappa"), ".codex") {
		t.Fatalf("a codex account of the scratch home: %q %v", got, err)
	}
}
