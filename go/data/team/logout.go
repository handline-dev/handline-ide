package team

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
)

// RunLogout runs the vendor's logout command argv with the account's environment and answers its exit code, -1 when it could not run.
// The vendor removes its own credential.
func RunLogout(argv []string, env map[string]string) int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = paths.QuietDir()
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		return -1
	}
	return 0
}

// MasterLoginMark is the file a runner writes in an account folder it makes for a login its master starts (runner.login.start): the
// folder is that account's, and the master may log it out. A folder without it is the machine's own.
const MasterLoginMark = ".master-login"

// MadeByMasterLogin is whether account folder name was made for a login a master started.
func (a Accounts) MadeByMasterLogin(name string) bool {
	_, err := os.Stat(filepath.Join(paths.AccountDir(a.Home, name), MasterLoginMark))
	return err == nil
}

// ErrNotMasterLogin is a folder LogOutFolder leaves: one no login of a master made, the machine's own.
var ErrNotMasterLogin = errors.New("no login of a main computer made this account folder")

// LogOutFolder logs out the account folder name a login a master started made here (a runner's) with the vendor's own logout, run by
// run as Remove's is, whatever the login state reads (a stalled login still holds its credential), and deletes the folder. Any other
// folder, or one gone, is ErrNotMasterLogin, and left as it is.
func (a Accounts) LogOutFolder(name string, run func(argv []string, env map[string]string) int) error {
	if paths.AccountKey(a.Home, name) != "" || !a.MadeByMasterLogin(name) {
		return ErrNotMasterLogin
	}
	folder := paths.AccountDir(a.Home, name)
	hold := lock.TakeSingleton(a.Home, loginConfigName(a.Home, folder))
	if hold == nil {
		return errors.New("another account login is being updated")
	}
	defer hold.Release()
	vendor := AccountVendor(a.Home, name)
	active, err := AccountConfigDir(a.Home, name)
	if err != nil {
		return err
	}
	if err := logOutRetiredConfigs(a.Home, folder, vendor, active, run); err != nil {
		return err
	}
	if argv := facts(vendor).LogoutArgv(); len(argv) > 0 {
		run(argv, a.EnvFor(name, "")) // its exit says little: one with nothing to log out fails too; the login state after says
		if in, known := a.LoginState(name); in || !known {
			return fmt.Errorf("the logout of %s failed, so it is still logged in", name)
		}
	}
	if err := os.RemoveAll(folder); err != nil {
		return err
	}
	return deleteLoginConfig(a.Home, folder)
}

// LogOutLocalAccounts ends logins before a stopped cluster engine's home is deleted.
// Only physical account folders in that home belong to the engine.
func LogOutLocalAccounts(home string, run func(argv []string, env map[string]string) int) error {
	if protected.InAgentSession() {
		return protected.ErrNotTheFounder
	}
	root := paths.AccountsDir(home)
	var errs []error
	for _, dir := range []string{root, filepath.Join(root, paths.Unregistered)} {
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir() {
			if dir == root {
				return nil
			}
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		folders, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, folder := range folders {
			if folder.IsDir() && !strings.HasPrefix(folder.Name(), ".") {
				errs = append(errs, logOutLocalAccount(home, filepath.Join(dir, folder.Name()), run))
			}
		}
	}
	return errors.Join(errs...)
}

func logOutLocalAccount(home, folder string, run func(argv []string, env map[string]string) int) error {
	vendor := vendorOfFolder(folder)
	if err := CheckVendor(vendor); err != nil {
		return err
	}
	config := filepath.Join(folder, ConfigDirName(vendor))
	if dir := loginConfig(home, folder); ownsLoginConfig(folder, vendor, dir) {
		config = dir
	}
	if err := logOutRetiredConfigs(home, folder, vendor, config, run); err != nil {
		return err
	}
	return logOutPhysicalConfig(folder, vendor, config, run)
}

func logOutPhysicalConfig(folder, vendor, config string, run func([]string, map[string]string) int) error {
	info, err := os.Lstat(config)
	if err == nil && !info.IsDir() {
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if in, known := CredentialPresent(vendor, config); known && !in {
		return nil
	}
	argv := facts(vendor).LogoutArgv()
	if len(argv) > 0 {
		run(argv, map[string]string{ConfigDirEnv(vendor): config})
	}
	if in, known := CredentialPresent(vendor, config); !known || in {
		return fmt.Errorf("the logout of %s failed, so its folder was kept", filepath.Base(folder))
	}
	return nil
}

// MachinesInCluster is every machine (node id) of the cluster but self, leaving out those of removed people, who left with them: where
// an account may be logged in.
func MachinesInCluster(q db.Q, self string) ([]string, error) {
	return db.Collect[string](q.Query("SELECT n.id FROM nodes n LEFT JOIN people p ON p.id = n.person WHERE n.id != ? AND p.removed_at IS NULL ORDER BY n.id",
		self))(func(rows *sql.Rows) (string, error) {
		var id string
		return id, rows.Scan(&id)
	})
}

// ErrNotLoggedInHere is an account LogOutHere finds with no login on this machine.
var ErrNotLoggedInHere = errors.New("not logged in here")

// CanLogOutHere is why LogOutHere would run no logout, nil when it would: not logged in here, or a tool with no logout command.
func (a Accounts) CanLogOutHere(acct string) error {
	dir, err := AccountConfigDir(a.Home, acct)
	if err != nil {
		return err
	}
	vendor := AccountVendor(a.Home, acct)
	if in, known := CredentialPresent(vendor, dir); known && !in {
		return ErrNotLoggedInHere
	}
	if len(facts(vendor).LogoutArgv()) == 0 {
		return fmt.Errorf("%s has no logout command, so %s stays logged in", vendor, acct)
	}
	return nil
}

// LogOutHere logs account acct out of this machine with the vendor's own logout, run by run as Remove's is, whatever its login state reads
// (a stalled login still holds its credential). The account, its folder and its logins on other machines stay.
func (a Accounts) LogOutHere(acct string, run func(argv []string, env map[string]string) int) error {
	hold := HoldAccountLogin(a.Home, acct)
	if hold == nil {
		return errors.New("another account login is being updated")
	}
	defer hold.Release()
	if err := a.CanLogOutHere(acct); err != nil {
		return err
	}
	dir, err := AccountConfigDir(a.Home, acct)
	if err != nil {
		return err
	}
	vendor := AccountVendor(a.Home, acct)
	argv := facts(vendor).LogoutArgv()
	run(argv, a.EnvFor(acct, "")) // its exit says little; the credential after says
	if in, known := CredentialPresent(vendor, dir); in || !known {
		return fmt.Errorf("the logout of %s failed, so it is still logged in", acct)
	}
	return nil
}

// UsersOn are the agents of UsersOf whose session is on machine node, "" for this one (an agent with no session on a runner).
func (a Accounts) UsersOn(q *sql.DB, acct, node string) ([]string, error) {
	users, err := a.UsersOf(q, acct)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, agent := range users {
		on, err := SessionMachine(q, agent)
		if err != nil {
			return nil, err
		}
		if on == node {
			out = append(out, agent)
		}
	}
	return out, nil
}

// SessionMachine is the machine agent's session is on, "" for this one (no session on a runner).
func SessionMachine(q *sql.DB, agent string) (node string, err error) {
	err = q.QueryRowContext(context.Background(), "SELECT node FROM node_sessions WHERE agent = ?", agent).Scan(&node)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return node, err
}
