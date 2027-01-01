package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

func TestRunnerReauthenticationReportsOnlyTheActiveLogin(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			for _, outcome := range []string{"success", "failed", "cancelled", "timed out"} {
				t.Run(outcome, func(t *testing.T) { testRunnerReauthentication(t, vendor, outcome) })
			}
			if vendor == "claude" {
				t.Run("wrong identity", func(t *testing.T) { testRunnerReauthentication(t, vendor, "wrong") })
			}
		})
	}
}

func testRunnerReauthentication(t *testing.T, vendor, outcome string) {
	t.Helper()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	control, bin := t.TempDir(), t.TempDir()
	home := filepath.Join(control, "home") // under the stand-in CLI's HOME, the one place it acts
	writeRunnerLoginFile(t, filepath.Join(control, "reauth-stand-in"), "")
	t.Setenv("HOME", control)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	source, err := filepath.Abs("../../accounts/weblogin/testdata/reauth-cli")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, filepath.Join(bin, vendor)); err != nil {
		t.Fatal(err)
	}
	account := "member-account"
	folder := filepath.Join(home, "accounts", paths.Unregistered, account)
	old := filepath.Join(folder, team.ConfigDirName(vendor))
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	writeRunnerLoginFile(t, filepath.Join(folder, team.MasterLoginMark), "")
	writeRunnerLoginFile(t, filepath.Join(folder, "vendor"), vendor)
	writeRunnerLoginFile(t, filepath.Join(old, "login-marker"), "prior")
	if vendor == "claude" {
		writeRunnerLoginFile(t, filepath.Join(old, ".credentials.json"), "")
		writeRunnerLoginFile(t, filepath.Join(old, ".claude.json"), `{"oauthAccount":{"emailAddress":"owner@example.com"}}`)
	} else {
		writeRunnerLoginFile(t, filepath.Join(old, "auth.json"), "")
	}
	runner := &Runner{cfg: Config{AccountsHome: home, Log: t.Logf}}
	manager := runner.logins()
	maxRun := make(chan time.Time, 1)
	manager.Wait = func(duration time.Duration) <-chan time.Time {
		if duration == weblogin.MaxRun {
			return maxRun
		}
		return time.After(duration)
	}
	t.Cleanup(manager.Close)
	answer, err := runner.login("runner.login.start", map[string]any{"account": account, "vendor": vendor, "foreign": true})
	if err != nil {
		t.Fatal(err)
	}
	began := answer.(map[string]any)
	id := began["login_id"].(string)
	if began["state"] != weblogin.Waiting || began["url"] != "https://example.com/authorize" ||
		vendor == "codex" && began["device_code"] != "TEST-CODE" {
		t.Fatalf("start response: %v", began)
	}
	checkRunnerLoginPath(t, home, account, old)
	switch outcome {
	case "cancelled":
		if _, err := runner.login("runner.login.cancel", map[string]any{"login_id": id}); err != nil {
			t.Fatal(err)
		}
	case "timed out":
		maxRun <- time.Now()
	default:
		writeRunnerLoginFile(t, filepath.Join(control, "reauth-finish"), outcome)
	}
	if !manager.Settle(id) {
		t.Fatal("the login did not settle")
	}
	got, err := runner.login("runner.login.state", map[string]any{"login_id": id})
	if err != nil {
		t.Fatal(err)
	}
	finishRunnerReauth(t, home, folder, old, account, outcome, got.(map[string]any)["state"])
}

func finishRunnerReauth(t *testing.T, home, folder, old, account, outcome string, state any) {
	t.Helper()
	if data, err := os.ReadFile(filepath.Join(old, "login-marker")); err != nil || string(data) != "prior" {
		t.Fatalf("prior login marker: %q %v", data, err)
	}
	if outcome == "success" {
		active, err := team.AccountConfigDir(home, account)
		if err != nil || state != weblogin.Done || active == old {
			t.Fatalf("successful login: %s, state %v, %v", active, state, err)
		}
		checkRunnerLoginPath(t, home, account, active)
		vendor := team.AccountVendor(home, account)
		if got := team.CurrentLoginForLaunch(home, vendor, old); got != active {
			t.Fatalf("launch prepared from an old heartbeat uses %q, want %q", got, active)
		}
		return
	}
	want := weblogin.Failed
	if outcome == "cancelled" {
		want = weblogin.Cancelled
	}
	if state != want {
		t.Fatalf("state %v, want %q", state, want)
	}
	checkRunnerLoginPath(t, home, account, old)
	if entries, err := os.ReadDir(filepath.Join(folder, "logins")); err != nil || len(entries) != 0 {
		t.Fatalf("candidate remained after %s: %v, %v", outcome, entries, err)
	}
}

func checkRunnerLoginPath(t *testing.T, home, account, dir string) {
	t.Helper()
	inventory := LoggedInAccounts(home)
	if len(inventory) != 1 || inventory[0].Name != account || !inventory[0].MasterLogin ||
		filepath.Join(home, inventory[0].Dir) != dir {
		t.Fatalf("heartbeat login inventory: %+v, want %s", inventory, dir)
	}
}

func writeRunnerLoginFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
