package daemon

import (
	"time"

	"github.com/handline/handline/go/kit/store"
)

// storeCopyEvery is how often the copies of the person stores are matched to the stores attached: a store attached since the last look
// (a person or an account added) is copied from then on.
const storeCopyEvery = 30 * time.Second

// copyStores keeps one copy of each attached person store, until the daemon stops.
func (d *Daemon) copyStores() {
	defer d.wg.Done()
	for {
		d.stores.Sync(d.cfg.Home, store.AttachedPersons(d.db), func(person string) string { return store.PersonStorePath(d.cfg.Home, person) }, d.cfg.Log)
		select {
		case <-d.stop:
			return
		case <-time.After(storeCopyEvery):
		}
	}
}
