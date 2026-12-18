package team

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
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
	if argv := facts(AccountVendor(a.Home, name)).LogoutArgv(); len(argv) > 0 {
		run(argv, a.EnvFor(name, "")) // its exit says little: one with nothing to log out fails too; the login state after says
		if in, known := a.LoginState(name); in || !known {
			return fmt.Errorf("the logout of %s failed, so it is still logged in", name)
		}
	}
	return os.RemoveAll(paths.AccountDir(a.Home, name))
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
