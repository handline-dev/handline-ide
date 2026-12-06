package reads

import (
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/paths"
)

// asksFresh is how long a retire step's dry run is kept: requests.view and proposal.list read every open proposal, and each dry run asks
// git about every worktree.
const asksFresh = 10 * time.Second

type retireAsk struct {
	at      time.Time
	held    []string
	refused string
}

var (
	asksMu sync.Mutex
	asks   = map[string]retireAsk{}
)

// retireStep adds to an open proposal's retire step c what its apply would meet, by a dry run of the agent's worktrees: `preflight`,
// a sentence for each worktree that holds work or why the step would be refused, and `worktree` [save, force] when one holds work and so
// takes the founder's answer (save when they give none).
func (e *Env) retireStep(c map[string]any, agent string) {
	key, err := paths.AgentKeyIn(e.DB, agent)
	if err != nil || key == "" {
		return
	}
	id := e.Home + "\x00" + key
	asksMu.Lock()
	got, ok := asks[id]
	asksMu.Unlock()
	if !ok || time.Since(got.at) > asksFresh {
		held, refused, err := worktreeprune.Asks(e.DB, key)
		if err != nil {
			return
		}
		got = retireAsk{time.Now(), held, refused}
		asksMu.Lock()
		for k, old := range asks { // a retired agent's or a gone home's entry goes once stale
			if time.Since(old.at) > asksFresh {
				delete(asks, k)
			}
		}
		asks[id] = got
		asksMu.Unlock()
	}
	switch {
	case got.refused != "":
		c["preflight"] = got.refused
	case len(got.held) > 0:
		c["preflight"] = strings.Join(got.held, " ")
		c["worktree"] = []any{worktreeprune.Save, worktreeprune.Force}
	}
}
