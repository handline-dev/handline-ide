package lifecycle

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// githubSeat is what agent's session on node ("" for this machine) runs git and gh as (github.SeatAs): its owner's GitHub account
// connected there, when it is, and the author its owner's own device last told the main computer; with neither, the machine's own git
// and gh. A runner's connections are those its heartbeat names, and its folders are named here as the launch names every path, under
// this home.
func (l *Launcher) githubSeat(agent, node string) (github.Seat, error) {
	person, err := l.ownerOf(agent)
	if err != nil || person == "" {
		return github.Seat{}, err
	}
	var author github.Commit
	name, email, ok, err := db.PersonAuthor(l.Q, person)
	if err != nil {
		return github.Seat{}, err
	}
	if ok {
		author = github.Commit{Name: name, Email: email}
	}
	if node == "" {
		node = joined.NodeIDOf(l.Home)
	} else if l.Ports.Devices == nil {
		return github.Seat{}, errors.New("no runner is known to launch on")
	}
	row, err := githubconn.Get(l.Q, person, node)
	if err != nil {
		return github.Seat{}, err
	}
	who := github.Who{ID: row.ID, Login: row.Login, Name: row.Name, Conn: row.Conn}
	connected := row.State == githubconn.Connected || row.State == githubconn.Refused
	return github.SeatAs(l.Home, person, who, connected, author), nil
}

// ownerOf is the person agent works for: a person's seat's is that person, a temp's its agent's owner; "" for no agent. A task another
// person took over names them (team.RunAs), and the session runs as them: their accounts, folders and GitHub seat.
func (l *Launcher) ownerOf(agent string) (string, error) {
	key, err := paths.AgentKeyIn(l.Q, agent)
	if err != nil || key == "" {
		return "", err
	}
	if person, err := team.RunAs(l.Q, key); err != nil || person != "" {
		return person, err
	}
	return addr.OwnerOf(l.Q, key)
}

// othersGitHub is the GitHub folders on this machine that agent's session may not read: every person's but its owner's.
func (l *Launcher) othersGitHub(agent string) ([]string, error) {
	person, err := l.ownerOf(agent)
	if err != nil {
		return nil, err
	}
	people, err := team.PersonKeys(l.Q)
	if err != nil {
		return nil, err
	}
	return github.Others(l.Home, person, people), nil
}

// withGitHubSeat sets seat's variables in env over any there and drops those it unsets, and adds its git settings after those env
// carries: each of them, so a carried helper is cleared even when the same settings were carried before. A seat that sets nothing still
// drops another seat's GitHub folder and author, carried by a session launched from inside one.
func withGitHubSeat(home string, env map[string]string, seat github.Seat) {
	if dir, ok := env["GH_CONFIG_DIR"]; ok && seat.Env == nil && strings.HasPrefix(filepath.Clean(dir), github.Root(home)+string(filepath.Separator)) {
		delete(env, "GH_CONFIG_DIR")
		for _, k := range github.Authors {
			delete(env, k)
		}
	}
	for _, k := range seat.Unset {
		delete(env, k)
	}
	for k, v := range seat.Env {
		env[k] = v
	}
	for _, c := range seat.Git {
		appendGitConfig(env, c.Key, c.Value)
	}
}

// gitConfigs is how many git settings env carries (GIT_CONFIG_COUNT); false for a count git itself would refuse.
func gitConfigs(env map[string]string) (int, bool) {
	v, ok := env["GIT_CONFIG_COUNT"]
	if !ok || v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= 0
}

// appendGitConfig adds one git setting to env after those it carries; nothing when its count is one git would refuse.
func appendGitConfig(env map[string]string, key, value string) {
	n, ok := gitConfigs(env)
	if !ok {
		return
	}
	env[fmt.Sprintf("GIT_CONFIG_KEY_%d", n)], env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", n)] = key, value
	env["GIT_CONFIG_COUNT"] = strconv.Itoa(n + 1)
}
