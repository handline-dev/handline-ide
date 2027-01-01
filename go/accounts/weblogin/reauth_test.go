package weblogin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/handline/handline/go/agentctl/agent/vendors"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/testkill"
)

func TestReauthenticationKeepsTheActiveLoginUntilSuccess(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			for _, outcome := range []string{"success", "failed", "cancelled", "timed out"} {
				t.Run(outcome, func(t *testing.T) {
					fixture := stageReauth(t, vendor)
					switch outcome {
					case "cancelled":
						if err := fixture.manager.Cancel(fixture.login.ID); err != nil {
							t.Fatal(err)
						}
					case "timed out":
						fixture.timer.fire(MaxRun)
					default:
						writeFixture(t, filepath.Join(fixture.control, "reauth-finish"), outcome)
					}
					fixture.settle(t, outcome)
				})
			}
		})
	}
}

func TestCancelledReauthenticationCannotPromoteAnAlreadyWrittenCredential(t *testing.T) {
	fixture := stageReauth(t, "codex")
	writeFixture(t, filepath.Join(fixture.control, "reauth-finish"), "racing")
	waitFile(t, filepath.Join(fixture.control, "checking-candidate"))
	if err := fixture.manager.Cancel(fixture.login.ID); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(fixture.control, "check-finished"), "")
	fixture.settle(t, "cancelled")
}

func TestLocalLogoutSettlesReauthentication(t *testing.T) {
	fixture := stageReauth(t, "claude")
	accts := team.Accounts{Home: fixture.manager.Home}
	if err := accts.LogOutHere("main", func([]string, map[string]string) int {
		t.Fatal("a different manager logged out the active config during reauthentication")
		return -1
	}); err == nil {
		t.Fatal("a different manager was allowed to log out during reauthentication")
	}
	if err := fixture.manager.LogOutLocal("main", func() error {
		fixture.settle(t, "cancelled")
		if _, err := fixture.manager.Start("main"); err == nil {
			t.Fatal("a new login started during logout")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCandidateLogoutFailureIsRetried(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	folder := teamtest.AccountDir(t, home, "main")
	old := filepath.Join(folder, ".claude")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	hold := team.HoldAccountLogin(home, "main")
	if hold == nil {
		t.Fatal("could not lock the account")
	}
	candidate, err := team.NewLoginCandidate(home, "main", "claude", old)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(candidate.Dir, ".credentials.json"), "")
	if err := candidate.Discard(func([]string, map[string]string) int { return -1 }); err == nil {
		t.Fatal("a failed vendor logout was reported as successful")
	}
	hold.Release()
	if _, err := os.Stat(candidate.Dir); err != nil {
		t.Fatalf("candidate removed before its vendor logout: %v", err)
	}
	sessions := filepath.Join(old, "sessions")
	if err := os.MkdirAll(sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	sessionLink := filepath.Join(candidate.Dir, "sessions")
	if err := os.Symlink(sessions, sessionLink); err != nil {
		t.Fatal(err)
	}
	logout := func(_ []string, env map[string]string) int {
		if got := env["CLAUDE_CONFIG_DIR"]; got != candidate.Dir {
			t.Fatalf("logout received %q, want %q", got, candidate.Dir)
		}
		if _, err := os.Lstat(sessionLink); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("candidate logout could still reach the prior sessions: %v", err)
		}
		return 0
	}
	future := time.Now().Add(2 * team.RetiredLoginSettle)
	if err := team.RetireAccountLogins(home, "main", future, func(_, _ string) bool { return false }, logout); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(candidate.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("candidate still exists: %v", err)
	}
}

type reauthFixture struct {
	manager      *Manager
	timer        *timers
	login        Login
	control      string
	old          string
	candidate    string
	ownedSession string
}

func stageReauth(t *testing.T, vendor string) reauthFixture {
	t.Helper()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	control, bin := t.TempDir(), t.TempDir()
	home := filepath.Join(control, "home") // under the stand-in CLI's HOME, the one place it acts
	writeFixture(t, filepath.Join(control, "reauth-stand-in"), "")
	t.Setenv("HOME", control)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	source, err := filepath.Abs("testdata/reauth-cli")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, filepath.Join(bin, vendor)); err != nil {
		t.Fatal(err)
	}
	folder := teamtest.AccountDir(t, home, "main")
	old := filepath.Join(folder, team.ConfigDirName(vendor))
	ownedSession := filepath.Join(old, "sessions")
	if err := os.MkdirAll(ownedSession, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(ownedSession, "session-marker"), "prior transcript")
	writeFixture(t, filepath.Join(old, "login-marker"), "prior")
	if vendor == "claude" {
		writeFixture(t, filepath.Join(old, ".credentials.json"), "")
		writeFixture(t, filepath.Join(old, ".claude.json"), `{"oauthAccount":{"emailAddress":"owner@example.com"}}`)
	} else {
		writeFixture(t, filepath.Join(folder, "vendor"), vendor)
		writeFixture(t, filepath.Join(old, "auth.json"), "")
		writeFixture(t, filepath.Join(old, "config.toml"), "model = 'fixture'")
	}
	timer := &timers{}
	manager := &Manager{Home: home, Wait: timer.wait}
	testkill.OnEnd(t, manager.Close)
	login, err := manager.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	if login.URL != "https://example.com/authorize" || vendor == "codex" && login.DeviceCode != "TEST-CODE" {
		t.Fatalf("unexpected login response: %+v", login)
	}
	manager.mu.Lock()
	candidate := manager.byID[login.ID].candidate
	manager.mu.Unlock()
	if candidate == nil {
		t.Fatal("reauthentication used the active directory")
	}
	assertMarker(t, old, "prior")
	assertMarker(t, candidate.Dir, "new")
	return reauthFixture{manager: manager, timer: timer, login: login, control: control, old: old,
		candidate: candidate.Dir, ownedSession: ownedSession}
}

func (f reauthFixture) settle(t *testing.T, outcome string) {
	t.Helper()
	if !f.manager.Settle(f.login.ID) {
		t.Fatal("the login did not settle")
	}
	home := f.manager.Home
	active, err := team.AccountConfigDir(home, "main")
	if err != nil {
		t.Fatal(err)
	}
	state := f.manager.Of("main").State
	assertMarker(t, f.old, "prior")
	credential := ".credentials.json"
	if filepath.Base(f.old) == ".codex" {
		credential = "auth.json"
	}
	if _, err := os.Stat(filepath.Join(f.old, credential)); err != nil {
		t.Fatalf("prior credential was removed: %v", err)
	}
	if outcome != "success" {
		want := Failed
		if outcome == "cancelled" {
			want = Cancelled
		}
		if state != want || active != f.old {
			t.Fatalf("%s: state %s, active %s", outcome, state, active)
		}
		if _, err := os.Stat(filepath.Dir(f.candidate)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("candidate still exists: %v", err)
		}
		return
	}
	if state != Done || active != f.candidate {
		t.Fatalf("state %s, active %s", state, active)
	}
	assertMarker(t, active, "new")
	if filepath.Base(f.old) == ".codex" {
		target, err := filepath.EvalSymlinks(filepath.Join(active, "config.toml"))
		if err != nil || !sameConfigDir(target, filepath.Join(f.old, "config.toml")) {
			t.Fatalf("Codex config at %s: %v", target, err)
		}
	}
	if got, err := filepath.EvalSymlinks(filepath.Join(active, "sessions")); err != nil || !sameConfigDir(got, f.ownedSession) {
		t.Fatalf("sessions at %s: %v", got, err)
	}
	farFuture := time.Now().Add(2 * team.RetiredLoginSettle)
	if err := team.RetireAccountLogins(home, "main", farFuture, func(_, dir string) bool { return dir == f.old }, team.RunLogout); err != nil {
		t.Fatal(err)
	}
	assertMarker(t, f.old, "prior")
	if err := team.RetireAccountLogins(home, "main", farFuture, func(_, _ string) bool { return false }, team.RunLogout); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.old, "login-marker")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old vendor logout did not run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(active, "sessions", "session-marker")); err != nil {
		t.Fatalf("old session data was lost: %v", err)
	}
	assertMarker(t, active, "new")
}

func sameConfigDir(got, want string) bool {
	dir, err := filepath.EvalSymlinks(want)
	return err == nil && got == dir
}

func writeFixture(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertMarker(t *testing.T, dir, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "login-marker"))
	if err != nil || string(data) != want {
		t.Fatalf("marker at %s: %q, %v", dir, data, err)
	}
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	t.Fatalf("fixture never wrote %s", path)
}
