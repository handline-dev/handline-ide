package lifecycle

import (
	"os/exec"
	"slices"
	"testing"

	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
)

func TestRemoteHostsAreTheHostsOfTheRemotes(t *testing.T) {
	remotes := "origin\thttps://github.com/acme/app.git (fetch)\norigin\thttps://github.com/acme/app.git (push)\n" +
		"gl\tdeploy@GitLab.example.com:acme/app.git (fetch)\nssh\tssh://git@git.example.org:2222/acme/app (fetch)\n" + // local-ref-ok
		"local\t/srv/repos/app (fetch)\nip\thttps://10.0.0.5/app.git (fetch)\n"
	want := []string{"github.com", "api.github.com", "gitlab.example.com", "git.example.org"}
	if got := RemoteHosts(remotes); !slices.Equal(got, want) {
		t.Fatalf("hosts %v, want %v", got, want)
	}
	if got := RemoteHosts(""); got != nil {
		t.Fatalf("no remotes gave %v", got)
	}
}

// gitRepo makes a repository in a new folder, with an origin remote when remote is not "".
func gitRepo(t *testing.T, remote string) string {
	t.Helper()
	repo := t.TempDir()
	steps := [][]string{{"init", "-q"}}
	if remote != "" {
		steps = append(steps, []string{"remote", "add", "origin", remote})
	}
	for _, args := range steps {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return repo
}

// A fresh home whose protected default is on launches a session confined, with the package registries and the repository's own git
// host reachable and nothing else: the starting settings a new install gets. Each driver turns these arguments into its own
// settings, which its own tests pin.
func TestAFreshHomeLaunchesConfinedWithTheRepositorysHostOnly(t *testing.T) {
	const force = false
	for _, c := range []struct {
		remote string
		want   []string
	}{
		{"git@github.com:acme/app.git", append(slices.Clone(team.SandboxRegistries), "github.com", "api.github.com")},
		{"", team.SandboxRegistries},
	} {
		r := newLaunchRig(t)
		if err := r.l.Roster.Store.Put("switches", "sandbox_default", "on"); err != nil {
			t.Fatal(err)
		}
		var got cli.LaunchArgs
		r.l.Ports.Vendors = argsVendors{fakeVendors{"claude"}, argsDriver{fakeDriver{vendor: "claude"}, &got}}
		site := r.site()
		site.Cwd = gitRepo(t, c.remote)
		if _, _, err := r.l.Build(site, "ann", nil, force, "main"); err != nil {
			t.Fatal(err)
		}
		if got.SandboxOff || got.WeakerNetwork != (c.remote != "") || got.Excluded != nil || !slices.Equal(got.AllowDomains, c.want) {
			t.Errorf("remote %q: sandbox off %v, weaker network %v, excluded %v, domains %v", c.remote, got.SandboxOff, got.WeakerNetwork, got.Excluded, got.AllowDomains)
		}
		if got.CacheDir == "" || len(got.Hide) == 0 {
			t.Errorf("remote %q: cache %q hide %v", c.remote, got.CacheDir, got.Hide)
		}
	}
}
