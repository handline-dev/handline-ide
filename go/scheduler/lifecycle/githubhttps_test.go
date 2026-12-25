package lifecycle

import (
	"fmt"
	"testing"
)

// gitSettingCount is how many of env's git settings (GIT_CONFIG_COUNT) hold key with value.
func gitSettingCount(env map[string]string, key, value string) int {
	n, _ := gitConfigs(env)
	found := 0
	for i := range n {
		if env[fmt.Sprintf("GIT_CONFIG_KEY_%d", i)] == key && env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", i)] == value {
			found++
		}
	}
	return found
}

// Both ssh forms of a github.com address are read as https, once each, however often the environment already carries them.
func TestGithubOverHTTPSAddsEachRewriteOnce(t *testing.T) {
	const key = "url.https://github.com/.insteadOf"
	env := map[string]string{}
	appendGitConfig(env, "credential.https://github.com.helper", "")
	githubOverHTTPS(env)
	githubOverHTTPS(env)
	for _, prefix := range []string{"git@github.com:", "ssh://git@github.com/"} {
		if got := gitSettingCount(env, key, prefix); got != 1 {
			t.Errorf("%q rewritten %d times, want 1", prefix, got)
		}
	}
	if env["GIT_CONFIG_COUNT"] != "3" {
		t.Errorf("count %q, want 3 (the helper kept, the two rewrites added)", env["GIT_CONFIG_COUNT"])
	}
}

// A launch whose repository has a github.com ssh remote carries the rewrite; one with no remote carries none.
func TestLaunchCarriesTheRewriteOnlyForAGithubRemote(t *testing.T) {
	for remote, want := range map[string]bool{"git@github.com:acme/app.git": true, "": false, "git@gitlab.example.com:acme/app.git": false} {
		r := newLaunchRig(t)
		if err := r.l.Roster.Store.Put("switches", "sandbox_default", "on"); err != nil {
			t.Fatal(err)
		}
		site := r.site()
		site.Cwd = gitRepo(t, remote)
		_, env, err := r.l.Build(site, "ann", nil, noForce, "main")
		if err != nil {
			t.Fatal(err)
		}
		if got := gitSettingCount(env, "url.https://github.com/.insteadOf", "git@github.com:") == 1; got != want {
			t.Errorf("remote %q: rewrite carried %v, want %v", remote, got, want)
		}
	}
}
