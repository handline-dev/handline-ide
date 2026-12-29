package runner

import (
	"errors"
	"io/fs"
	"os"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/kit/paths"
)

// dropCopies removes what a shared machine keeps of the team's data, once the main computer says this one is shared no longer: the
// board's copy and each person's store. Under pulling. PullWork drops the commits of tasks.
func (r *Runner) dropCopies() error {
	r.copy.Forget()
	r.storeCopies = nil
	errs := []error{os.RemoveAll(boardcopy.Dir(r.cfg.Home))}
	people, err := os.ReadDir(paths.PeopleDir(r.cfg.Home))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	for _, e := range people {
		errs = append(errs, os.RemoveAll(boardcopy.StoreDir(r.cfg.Home, e.Name())))
	}
	return errors.Join(errs...)
}
