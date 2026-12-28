package lifecycle

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// othersPrivate is everything of another person's on this machine that agent's session may not read or write, so two people's agents on a
// shared machine share the machine and nothing else: the folders of the agents of every other person (their memory, session records,
// handoffs and inbox), the folders of the accounts others added, and the person folder of everyone else (where their private store is).
// Another person's GitHub folders are othersGitHub's. A person's own sessions are never walled from their own agents.
func (l *Launcher) othersPrivate(agent string) ([]string, error) {
	person, err := l.ownerOf(agent)
	if err != nil || person == "" {
		return nil, err
	}
	_ = os.MkdirAll(paths.PersonDir(l.Home, person), 0o700) // the person's own folder, made when their first session starts here; the wall holds without it
	var out []string
	agents, err := team.AgentKeysNotOf(l.Q, person)
	if err != nil {
		return nil, err
	}
	for _, key := range agents {
		out = append(out, filepath.Join(paths.AgentsDir(l.Home), key))
	}
	key, err := paths.AgentKeyIn(l.Q, agent)
	if err != nil {
		return nil, err
	}
	accounts, err := team.OthersAccounts(l.Q, key)
	if err != nil {
		return nil, err
	}
	for name := range accounts {
		out = append(out, paths.AccountDir(l.Home, name))
	}
	people, err := team.PersonKeys(l.Q)
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		if p != person {
			out = append(out, paths.PersonDir(l.Home, p))
		}
	}
	entries, err := os.ReadDir(paths.PeopleDir(l.Home)) // a folder of someone no longer in the list is still someone else's
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if e.Name() != person {
			out = append(out, filepath.Join(paths.PeopleDir(l.Home), e.Name()))
		}
	}
	sort.Strings(out)
	return slices.Compact(out), nil
}
