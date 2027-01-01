package lifecycle

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// gitConfigOf is the git settings env carries, in order.
func gitConfigOf(env map[string]string) []github.GitConfig {
	n, _ := gitConfigs(env)
	var out []github.GitConfig
	for i := range n {
		out = append(out, github.GitConfig{Key: env["GIT_CONFIG_KEY_"+strconv.Itoa(i)], Value: env["GIT_CONFIG_VALUE_"+strconv.Itoa(i)]})
	}
	return out
}

// helpers is the credential helpers env's git settings name, in order.
func helpers(env map[string]string) []string {
	var out []string
	for _, c := range gitConfigOf(env) {
		if strings.HasPrefix(c.Key, "credential.") && strings.HasSuffix(c.Key, ".helper") {
			out = append(out, c.Value)
		}
	}
	return out
}

// owns makes person (a new member when not there) the owner of agent.
func owns(t *testing.T, r *launchRig, person, agent string) {
	t.Helper()
	_, id, _ := actor.Parse(person)
	if _, err := r.l.Q.Exec("INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(?, 'Kim', 'member', 0)", id); err != nil {
		t.Fatal(err)
	}
	key, err := paths.AgentKeyIn(r.l.Q, agent)
	if err != nil || key == "" {
		t.Fatalf("%s: %q %v", agent, key, err)
	}
	_, aid, _ := actor.Parse(key)
	if _, err := r.l.Q.Exec("UPDATE agents SET owner = ? WHERE id = ?", person, aid); err != nil {
		t.Fatal(err)
	}
}

// connects keeps login as person's GitHub on this machine.
func connects(t *testing.T, r *launchRig, person, login string) {
	t.Helper()
	dir, err := github.Pending(r.l.Home, person)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hosts.yml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := github.Keep(r.l.Home, person, dir, github.Who{ID: 42, Login: login}); err != nil {
		t.Fatal(err)
	}
	if _, err := githubconn.ApplyTo(r.l.Q, person, joined.NodeIDOf(r.l.Home), githubconn.Event{Kind: githubconn.Report, Present: true, Who: github.Who{ID: 42, Login: login}}); err != nil {
		t.Fatal(err)
	}
}

// A member's agent on the owner's machine uses the machine's own git until the member connects GitHub, then pushes as their account;
// it may not read another person's GitHub folder. The owner's agent runs as the machine's own login, as before.
func TestASeatRunsGitAsItsPersonsGitHub(t *testing.T) {
	const force = true
	r := newLaunchRig(t)
	_, env, err := r.build("ann", nil, force, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["GH_CONFIG_DIR"] != "" || len(helpers(env)) != 0 {
		t.Fatalf("the owner's agent on the owner's machine: GH_CONFIG_DIR=%q git %v", env["GH_CONFIG_DIR"], gitConfigOf(env))
	}

	owns(t, r, "p2", "ann")
	_, env, err = r.build("ann", nil, force, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["GIT_AUTHOR_EMAIL"] != "" || env["GH_CONFIG_DIR"] != "" || len(helpers(env)) != 0 {
		t.Fatalf("a member not connected, no author known: %v", env)
	}
	if _, err := db.SetPersonAuthor(r.l.Q, "p2", "Kim L", "kim@example.com", 1); err != nil {
		t.Fatal(err)
	}
	_, env, err = r.build("ann", nil, force, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["GIT_AUTHOR_EMAIL"] != "kim@example.com" || env["GIT_COMMITTER_NAME"] != "Kim L" || env["GH_CONFIG_DIR"] != "" || len(helpers(env)) != 0 {
		t.Fatalf("a member not connected, with their author: %v", env)
	}

	for p, login := range map[string]string{"p2": "kim-gh", "p3": "lee-gh"} {
		connects(t, r, p, login)
	}
	_, env, err = r.build("ann", nil, force, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["GH_CONFIG_DIR"] != github.Dir(r.l.Home, "p2") || env["GIT_COMMITTER_EMAIL"] != "kim@example.com" ||
		!slices.Equal(helpers(env), []string{"", "!gh auth git-credential"}) {
		t.Fatalf("a member connected: %v", env)
	}
	c, err := r.l.Confinement("ann", "", fakeDriver{vendor: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(c.Hide, github.Dir(r.l.Home, "p3")) || slices.Contains(c.Hide, github.Dir(r.l.Home, "p2")) {
		t.Fatalf("hidden: %v", c.Hide)
	}
}

// A person's seat of another person's agent runs git as that person's GitHub and may not read the agent's owner's; a temp of the agent
// runs as the agent's owner's.
func TestAPersonsSeatRunsGitAsThatPersonAndATempAsItsAgentsOwner(t *testing.T) {
	const force = true
	r := newLaunchRig(t)
	owns(t, r, "p2", "ann")
	if _, err := r.l.Q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	connects(t, r, "p2", "kim-gh")
	connects(t, r, "p3", "lee-gh")
	ann := teamtest.Key(t, r.l.Home, "ann")
	temp, err := team.NewSeat(r.l.Q, ann, 0)
	if err != nil {
		t.Fatal(err)
	}
	lees, err := team.SeatFor(r.l.Q, ann, "p3", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ seat, person, login, other string }{{temp, "p2", "kim-gh", "p3"}, {lees, "p3", "lee-gh", "p2"}} {
		if _, err := r.l.Q.Exec("UPDATE accounts SET owner = ?", c.person); err != nil {
			t.Fatal(err)
		}
		_, env, err := r.build(c.seat, nil, force, "main")
		if err != nil {
			t.Fatal(err)
		}
		if env["GH_CONFIG_DIR"] != github.Dir(r.l.Home, c.person) || env["GIT_AUTHOR_EMAIL"] != "42+"+c.login+"@users.noreply.github.com" {
			t.Fatalf("%s's seat %s: GH_CONFIG_DIR=%q GIT_AUTHOR_EMAIL=%q", c.person, c.seat, env["GH_CONFIG_DIR"], env["GIT_AUTHOR_EMAIL"])
		}
		conf, err := r.l.Confinement(c.seat, "", fakeDriver{vendor: "claude"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(conf.Hide, github.Dir(r.l.Home, c.other)) || slices.Contains(conf.Hide, github.Dir(r.l.Home, c.person)) {
			t.Fatalf("hidden from %s's seat %s: %v", c.person, c.seat, conf.Hide)
		}
	}
}

// The seat's git settings come after those the environment carries, every one of them: a carried helper is cleared even when the same
// settings were carried before. A carried token goes, and a seat that sets nothing drops another seat's folder and author it carries.
func TestTheSeatsGitSettingsComeAfterThoseCarried(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "credential.helper", "GIT_CONFIG_VALUE_0": "osxkeychain", "GH_TOKEN": "t"}
	seat := github.Seat{Env: map[string]string{"GIT_AUTHOR_NAME": "Kim"}, Unset: []string{"GH_TOKEN"},
		Git: []github.GitConfig{{Key: "credential.helper"}, {Key: "credential.helper", Value: "x"}}}
	withGitHubSeat(home, env, seat)
	withGitHubSeat(home, env, seat)
	if got := gitConfigOf(env); len(got) != 5 || got[3] != (github.GitConfig{Key: "credential.helper"}) || got[4].Value != "x" ||
		env["GIT_AUTHOR_NAME"] != "Kim" || env["GH_TOKEN"] != "" {
		t.Fatalf("git settings %v, env %v", got, env)
	}
	inner := map[string]string{"GH_CONFIG_DIR": github.Dir(home, "p2"), "GIT_AUTHOR_EMAIL": "42+kim-gh@users.noreply.github.com"}
	withGitHubSeat(home, inner, github.Seat{})
	if len(inner) != 0 {
		t.Fatalf("an owner's session launched from Kim's keeps %v", inner)
	}
	own := map[string]string{"GH_CONFIG_DIR": "/elsewhere/gh", "GIT_AUTHOR_EMAIL": "me@example.com"}
	if withGitHubSeat(home, own, github.Seat{}); len(own) != 2 {
		t.Fatalf("the caller's own gh folder went: %v", own)
	}
}

// githubDevices is the runners with the GitHub connections each heartbeat names, by node and person.
type githubDevices struct {
	fakeDevices
	gh map[string]map[string]github.Who
}

func (d githubDevices) Models(string) map[string][]string        { return nil }
func (d githubDevices) GitHub(node string) map[string]github.Who { return d.gh[node] }

// A member's agent on a runner of another person's runs as the member's GitHub connected there, as its heartbeat names it, in the
// folder named under this home (which the launch swaps for the runner's); not connected there, it uses the runner's own git and gh; on the
// member's own runner nothing is set. Its commands may not write another person's GitHub folder.
func TestASeatOnARunnerRunsGitAsItsPersonsGitHubThere(t *testing.T) {
	const force = true
	r := newLaunchRig(t)
	owns(t, r, "p2", "ann")
	if _, err := r.l.Q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.l.Q.Exec("INSERT INTO nodes(id, joined_at, person) VALUES('box', 1, 1), ('kims', 1, 2)"); err != nil {
		t.Fatal(err)
	}
	devices := githubDevices{fakeDevices{"box": {"main": "/r/main"}, "kims": {"main": "/r/main"}}, map[string]map[string]github.Who{}}
	r.l.Ports.Devices = devices
	build := func(node string) map[string]string {
		t.Helper()
		site := r.site()
		site.Node = node
		_, env, err := r.l.Build(site, "ann", nil, force, "main")
		if err != nil {
			t.Fatal(err)
		}
		return env
	}
	if env := build("box"); env["GH_CONFIG_DIR"] != "" || env["GIT_AUTHOR_EMAIL"] != "" || len(helpers(env)) != 0 {
		t.Fatalf("not connected on the owner's runner: %v", env)
	}
	if _, err := db.SetPersonAuthor(r.l.Q, "p2", "Kim L", "kim@example.com", 1); err != nil {
		t.Fatal(err)
	}
	if env := build("box"); env["GIT_AUTHOR_EMAIL"] != "kim@example.com" || env["GH_CONFIG_DIR"] != "" {
		t.Fatalf("not connected, with their author: %v", env)
	}
	devices.gh["box"] = map[string]github.Who{"p2": {ID: 42, Login: "kim-gh", Name: "Kim"}}
	if _, err := githubconn.ApplyTo(r.l.Q, "p2", "box", githubconn.Event{Kind: githubconn.Report, Present: true, Who: devices.gh["box"]["p2"]}); err != nil {
		t.Fatal(err)
	}
	if env := build("box"); env["GH_CONFIG_DIR"] != github.Dir(r.l.Home, "p2") || env["GIT_AUTHOR_EMAIL"] != "kim@example.com" ||
		env["GIT_AUTHOR_NAME"] != "Kim L" || !slices.Equal(helpers(env), []string{"", "!gh auth git-credential"}) {
		t.Fatalf("connected on the owner's runner: %v", env)
	}
	if env := build("kims"); env["GH_CONFIG_DIR"] != "" || len(helpers(env)) != 0 {
		t.Fatalf("on the member's own runner: %v", env)
	}
	c, err := r.l.Confinement("ann", "", fakeDriver{vendor: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(c.DenyWrite, github.Dir(r.l.Home, "p3")) ||
		slices.Contains(c.DenyWrite, github.Dir(r.l.Home, "p2")) {
		t.Fatalf("may not write: %v", c.DenyWrite)
	}
}
