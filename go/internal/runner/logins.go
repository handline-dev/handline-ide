package runner

import (
	"database/sql"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
)

// lendLogins makes this process read home's board (which account folder is whose) through a read-only handle, kept for the life of
// the process: a runner using its Mac's own logins reads a board the Mac's daemon serves, which a plain open would migrate when this
// build is newer.
func lendLogins(home string) {
	d, err := sql.Open("sqlite", "file:"+paths.DBFile(home)+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil { // the driver is linked in, so only a bad name gets here: the folders' own names still say whose each is
		return
	}
	store.Lend(paths.DBFile(home), d)
}
