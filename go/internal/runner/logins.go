package runner

import (
	"database/sql"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// LoginHome is chosen once per runner start. An unknown identity retains sharing with older main computers.
func LoginHome(home, macHome string) string {
	if macHome == "" || macHome == home {
		return home
	}
	engineOwner, macOwner := accountsrv.LoginOwnerOf(home), accountsrv.LoginOwnerOf(macHome)
	if engineOwner != "" && macOwner != "" && engineOwner != macOwner {
		return home
	}
	return macHome
}

// lendLogins makes this process read home's board (which account folder is whose) through a read-only handle, kept for the life of
// the process: a runner using its Mac's own logins reads a board the Mac's daemon serves, which a plain open would migrate when this
// build is newer.
func lendLogins(home string) {
	d, err := sql.Open("sqlite", sqltext.FileDSN(paths.DBFile(home), "mode=ro&_pragma=busy_timeout(10000)"))
	if err != nil { // the driver is linked in, so only a bad name gets here: the folders' own names still say whose each is
		return
	}
	store.Lend(paths.DBFile(home), d)
}
