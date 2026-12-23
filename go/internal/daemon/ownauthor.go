package daemon

import (
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/joined"
)

// ownAuthorLoop keeps the commit author of the account this machine's app is signed in to as the author of the person whose machine
// this is, the way a runner's heartbeat tells it of its own, so their seats commit as them wherever they run.
func (d *Daemon) ownAuthorLoop() {
	defer d.wg.Done()
	t := time.NewTicker(accountsrv.AuthorEvery)
	defer t.Stop()
	for {
		d.keepOwnAuthor()
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
	}
}

func (d *Daemon) keepOwnAuthor() {
	author, ok := accountsrv.OwnAuthor(d.cfg.Home)
	if !ok {
		return
	}
	person, err := team.MachinePerson(d.db, joined.NodeIDOf(d.cfg.Home))
	if err != nil || person == "" {
		return
	}
	if _, err := db.SetPersonAuthor(d.db, person, author.Name, author.Email, time.Now().Unix()); err != nil {
		d.cfg.Log("author: the commit author of %s cannot be kept: %v", person, err)
	}
}
