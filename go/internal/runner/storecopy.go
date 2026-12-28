package runner

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/paths"
)

// pullStores keeps this machine's copy of each person's store the master says it may (node.copy.stores): every person's on a shared
// machine, only its own person's on a personal one. A copy lives in its person's folder (boardcopy.StoreDir), which the folder wall keeps
// from another person's agents, and is dropped when the master no longer lists it. Under pulling.
func (r *Runner) pullStores() error {
	l, relayed := r.linkedHow()
	if l == nil || relayed || r.metered.Load() || r.leading {
		return nil
	}
	got, err := l.Call("node.copy.stores", map[string]any{}, hlclient.Quick)
	if err != nil {
		return err
	}
	var told struct {
		Stores []string `json:"stores"`
	}
	b, err := json.Marshal(got)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &told); err != nil {
		return err
	}
	// A person the master does not list is asked about anyway when a copy is held: an owner refusal drops it (pullCopy), while a master
	// that only holds none just now (it began a moment ago) leaves the copy as it is.
	want := map[string]bool{}
	for _, person := range told.Stores {
		want[person] = true
	}
	people, err := os.ReadDir(paths.PeopleDir(r.cfg.Home))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, e := range people {
		if _, err := os.Stat(boardcopy.StoreDir(r.cfg.Home, e.Name())); err == nil {
			if _, ok := want[e.Name()]; !ok {
				want[e.Name()] = false
			}
		}
	}
	var failed error
	for person, listed := range want {
		if !safePerson(person) {
			continue
		}
		if r.storeCopies == nil {
			r.storeCopies = map[string]*boardcopy.Mirror{}
		}
		m := r.storeCopies[person]
		if m == nil {
			m = &boardcopy.Mirror{Dir: boardcopy.StoreDir(r.cfg.Home, person)}
			r.storeCopies[person] = m
		}
		if err := r.pullCopy(m, person); err != nil && listed && failed == nil {
			failed = err
		}
	}
	return failed
}

// safePerson is whether person is a plain folder name, so a key the master sends cannot name a path out of people/.
func safePerson(person string) bool {
	return person != "" && person == filepath.Base(person) && person != "." && person != ".."
}
