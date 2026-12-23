// Package github keeps each person's GitHub connection on this machine and says what a seat's git and gh run as.
//
// A connection is a gh config folder of the person's own (GH_CONFIG_DIR) that gh's device login filled, the token in the folder's
// hosts.yml (--insecure-storage), beside the public id, login and name gh answered for it. Handline never reads the token: gh reads it
// for the seat's gh and git. The folder's own token wins over the Mac's keychain, which gh otherwise falls back to from any config
// folder (its unkeyed active slot, the Mac owner's login).
package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/handline/handline/go/kit/actor"
)

// Who is the GitHub account a connection is: the public fields gh api user answers, never the token.
type Who struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
}

// Email is the account's GitHub noreply address, which a commit is credited to the account by.
func (w Who) Email() string { return fmt.Sprintf("%d+%s@users.noreply.github.com", w.ID, w.Login) }

// Author is the name a commit carries: the account's name, else its login.
func (w Who) Author() string {
	if w.Name != "" {
		return w.Name
	}
	return w.Login
}

func (w Who) valid() bool { return w.ID > 0 && w.Login != "" }

// whoFile is the file in a connection's folder that keeps its Who.
const whoFile = "who.json"

// hostsFile is gh's own file in its config folder, which holds a connection's token.
const hostsFile = "hosts.yml"

// Root is the folder every person's GitHub folder is kept in.
func Root(home string) string { return filepath.Join(home, "github") }

// Dir is person's GitHub folder: gh's config folder for their seats. "" for a key that is no person's.
func Dir(home, person string) string {
	if k, _, ok := actor.Parse(person); !ok || k != actor.Person {
		return ""
	}
	return filepath.Join(Root(home), person)
}

// Connected is the GitHub account person connected on this machine, and whether they did.
func Connected(home, person string) (Who, bool) {
	dir := Dir(home, person)
	if dir == "" {
		return Who{}, false
	}
	return whoIn(dir)
}

func whoIn(dir string) (Who, bool) {
	if _, err := os.Stat(filepath.Join(dir, hostsFile)); err != nil {
		return Who{}, false
	}
	b, err := os.ReadFile(filepath.Join(dir, whoFile))
	if err != nil {
		return Who{}, false
	}
	var w Who
	if json.Unmarshal(b, &w) != nil || !w.valid() {
		return Who{}, false
	}
	return w, true
}

// Connections is every person connected on this machine, by person key.
func Connections(home string) map[string]Who {
	out := map[string]Who{}
	entries, _ := os.ReadDir(Root(home))
	for _, e := range entries {
		if k, _, ok := actor.Parse(e.Name()); !e.IsDir() || !ok || k != actor.Person {
			continue
		}
		if w, ok := Connected(home, e.Name()); ok {
			out[e.Name()] = w
		}
	}
	return out
}

// Others is what a seat of person may not read in the GitHub folders: those of each of people but person, connected or not yet,
// with their logins under way, and any other folder there but the not-connected one.
func Others(home, person string, people []string) []string {
	seen := map[string]bool{}
	for _, p := range people {
		if p != person && Dir(home, p) != "" {
			seen[Dir(home, p)], seen[pendingDir(home, p)] = true, true
		}
	}
	entries, _ := os.ReadDir(Root(home))
	for _, e := range entries {
		if e.Name() != person {
			seen[filepath.Join(Root(home), e.Name())] = true
		}
	}
	out := slices.Collect(maps.Keys(seen))
	sort.Strings(out)
	return out
}

// placeholder stands where a token would be in a dropped connection's hosts.yml: gh sends it and GitHub refuses it, so a session still
// running on the folder never falls back to the keychain. It is no secret.
const placeholder = "github-not-connected-in-handline"

const notConnectedHosts = `github.com:
    oauth_token: ` + placeholder + `
    git_protocol: https
    user: github-not-connected
    users:
        github-not-connected:
            oauth_token: ` + placeholder + `
`

// Keep makes dir, a folder a gh login just filled, person's connection as w, replacing the one they had. The token file is moved in
// over the old one, never deleted first: a seat running on the folder never finds it empty, which would send its gh to the keychain.
func Keep(home, person, dir string, w Who) error {
	to := Dir(home, person)
	if to == "" || !w.valid() {
		return errors.New("no person or no GitHub account to keep")
	}
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, whoFile), b, 0o600); err != nil {
		return fmt.Errorf("keep %s's GitHub account: %w", person, err)
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	for _, f := range []string{hostsFile, whoFile} {
		if err := os.Rename(filepath.Join(dir, f), filepath.Join(to, f)); err != nil {
			return fmt.Errorf("keep %s's GitHub connection: %w", person, err)
		}
	}
	return os.RemoveAll(dir)
}

// Drop ends person's connection on this machine: their folder's token file is replaced by the not-connected one, so a seat of theirs
// still running reaches GitHub as no one, never the keychain. gh auth logout is never run: for a folder's only account it also deletes
// the keychain's unkeyed active slot, the Mac owner's.
func Drop(home, person string) error {
	to := Dir(home, person)
	if to == "" {
		return nil
	}
	if _, err := os.Stat(to); os.IsNotExist(err) {
		return nil
	}
	f, err := os.CreateTemp(Root(home), ".drop-")
	if err != nil {
		return err
	}
	_, werr := f.WriteString(notConnectedHosts)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(f.Name(), filepath.Join(to, hostsFile))
	}
	if werr != nil {
		_ = os.Remove(f.Name())
		return werr
	}
	if err := os.Remove(filepath.Join(to, whoFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.RemoveAll(pendingDir(home, person))
}

// pendingDir is the folder a login of person fills before Keep.
func pendingDir(home, person string) string { return filepath.Join(Root(home), "."+person+"-login") }

// Pending is a new, empty folder for a login of person, beside their connection, which Keep makes theirs once it is done.
func Pending(home, person string) (string, error) {
	if Dir(home, person) == "" {
		return "", errors.New("no such person: " + person)
	}
	dir := pendingDir(home, person)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(Root(home), 0o700); err != nil {
		return "", err
	}
	return dir, os.Mkdir(dir, 0o700)
}
