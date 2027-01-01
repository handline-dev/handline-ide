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
	"strings"

	"github.com/handline/handline/go/kit/actor"
)

// Who is the GitHub account a connection is: the public fields gh api user answers, never the token.
type Who struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Conn  string `json:"conn,omitempty"`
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
	w, status := inspectDir(dir)
	return w, status == present
}

type folderStatus int

const (
	absent folderStatus = iota
	present
	unreadable
)

// inspectDir reads only the public account file and stats the credential file, never opening it.
func inspectDir(dir string) (Who, folderStatus) {
	b, err := os.ReadFile(filepath.Join(dir, whoFile))
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(filepath.Join(dir, hostsFile)); errors.Is(statErr, os.ErrNotExist) {
			return Who{}, absent
		}
		return Who{}, unreadable
	}
	if err != nil {
		return Who{}, unreadable
	}
	var record struct {
		Who
		NotConnected bool `json:"not_connected"`
	}
	if json.Unmarshal(b, &record) != nil {
		return Who{}, unreadable
	}
	w := record.Who
	if record.NotConnected {
		if w == (Who{}) {
			return Who{}, absent
		}
		return Who{}, unreadable
	}
	if !w.valid() {
		return Who{}, unreadable
	}
	if _, ok := ConnNumber(w.Conn); !ok {
		return Who{}, unreadable
	}
	if _, err := os.Stat(filepath.Join(dir, hostsFile)); err != nil {
		return Who{}, unreadable
	}
	return w, present
}

// Connections is every person connected on this machine, by person key.
func Connections(home string) map[string]Who {
	out, _ := Inventory(home)
	return out
}

// Inventory reports readable connections and the people whose folder could not be read; "*" means the root could not be listed.
func Inventory(home string) (map[string]Who, []string) {
	out := map[string]Who{}
	entries, err := os.ReadDir(Root(home))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, []string{"*"}
	}
	var unread []string
	for _, e := range entries {
		if k, _, ok := actor.Parse(e.Name()); !ok || k != actor.Person {
			continue
		}
		w, status := inspectDir(filepath.Join(Root(home), e.Name()))
		if status == present {
			out[e.Name()] = w
		}
		if status == unreadable {
			unread = append(unread, e.Name())
		}
	}
	return out, unread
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

// Keep makes dir, a folder a gh login just filled, person's connection as w, replacing the pair in one folder operation.
func Keep(home, person, dir string, w Who) error {
	to := Dir(home, person)
	if to == "" || !w.valid() {
		return errors.New("no person or no GitHub account to keep")
	}
	release, err := lockPerson(home, person)
	if err != nil {
		return err
	}
	defer release()
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, whoFile), b, 0o600); err != nil {
		return fmt.Errorf("keep %s's GitHub account: %w", person, err)
	}
	if err := replaceDir(dir, to); err != nil {
		return fmt.Errorf("keep %s's GitHub connection: %w", person, err)
	}
	number, _ := ConnNumber(w.Conn)
	swappedNumbers.Store(to, number)
	return os.RemoveAll(dir)
}

// Drop ends person's connection on this machine: their folder's token file is replaced by the not-connected one, so a seat of theirs
// still running reaches GitHub as no one, never the keychain. gh auth logout is never run: for a folder's only account it also deletes
// the keychain's unkeyed active slot, the Mac owner's.
func Drop(home, person string) error {
	_, err := drop(home, person)
	return err
}

// DropThrough drops only a connection whose identity is at or below the supplied fence.
func DropThrough(home, person string, through int64) (bool, error) {
	to := Dir(home, person)
	if to == "" {
		return false, nil
	}
	release, err := lockPerson(home, person)
	if err != nil {
		return false, err
	}
	defer release()
	who, status := inspectDir(to)
	if status == absent {
		return false, nil
	}
	if status == unreadable {
		number, _ := swappedNumbers.Load(to)
		if value, ok := number.(int64); ok && value > through {
			return false, nil
		}
		return dropLocked(home, person, to)
	}
	number, valid := ConnNumber(who.Conn)
	if !valid {
		return false, errors.New("the GitHub connection identity is invalid")
	}
	if number > through {
		return false, nil
	}
	return dropLocked(home, person, to)
}

func drop(home, person string) (bool, error) {
	to := Dir(home, person)
	if to == "" {
		return false, nil
	}
	release, err := lockPerson(home, person)
	if err != nil {
		return false, err
	}
	defer release()
	if _, err := os.Stat(to); os.IsNotExist(err) {
		return false, nil
	}
	return dropLocked(home, person, to)
}

func dropLocked(home, person, to string) (bool, error) {
	dir, err := Pending(home, person)
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte(notConnectedHosts), 0o600); err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(dir, whoFile), []byte(`{"not_connected":true}`), 0o600); err != nil {
		return false, err
	}
	if err := replaceDir(dir, to); err != nil {
		return false, err
	}
	swappedNumbers.Delete(to)
	return true, os.RemoveAll(dir)
}

// replaceDir never leaves the live folder absent while replacing an existing connection.
func replaceDir(from, to string) error {
	if _, err := os.Stat(to); errors.Is(err, os.ErrNotExist) {
		return os.Rename(from, to)
	} else if err != nil {
		return err
	}
	return exchangeDirs(from, to)
}

// pendingDir is the folder a login of person fills before Keep.
func pendingDir(home, person string) string { return filepath.Join(Root(home), "."+person+"-login") }

// PendingPeople lists leftover login folders by the person whose login used them.
func PendingPeople(home string) ([]string, error) {
	entries, err := os.ReadDir(Root(home))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var people []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, ".") || !strings.HasSuffix(name, "-login") {
			continue
		}
		person := strings.TrimSuffix(strings.TrimPrefix(name, "."), "-login")
		if kind, _, ok := actor.Parse(person); ok && kind == actor.Person {
			people = append(people, person)
		}
	}
	return people, nil
}

// CleanPending removes a login folder only after its owner has proved no login is running.
func CleanPending(home, person string) error {
	if Dir(home, person) == "" {
		return errors.New("no such person")
	}
	release, err := lockPerson(home, person)
	if err != nil {
		return err
	}
	defer release()
	return os.RemoveAll(pendingDir(home, person))
}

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
