package lifecycle

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/team/teamtest"
)

// TestLiveTwoPeoplePushAsTheirGitHub: two members connect their GitHub by gh's device login (the page and code are logged; each is
// authorized by hand, as its own GitHub account), and an agent of each commits and pushes a branch to a scratch repository with the
// environment its session gets: GitHub credits each commit to its person's account. Each pushed branch is deleted after.
// HANDLINE_LIVE=1 HANDLINE_LIVE_GITHUB_REPO=<owner/name> go test -run TestLiveTwoPeoplePushAsTheirGitHub -v -timeout 40m ./lifecycle
func TestLiveTwoPeoplePushAsTheirGitHub(t *testing.T) {
	repo := liveRepo(t)
	r := newLaunchRig(t)
	teamtest.Seed(t, r.l.Home, "kim", "lee")
	gh := &ghlogin.Manager{Home: r.l.Home}
	t.Cleanup(gh.Close)
	stamp := time.Now().Format("20060102-150405")
	for _, p := range []struct{ person, agent string }{{"p2", "kim"}, {"p3", "lee"}} {
		owns(t, r, p.person, p.agent)
		l, err := gh.Start(p.person)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s (%s): open %s and type %s, signed in as that person's GitHub account", p.person, p.agent, l.URL, l.Code)
		for got, _ := gh.ByID(l.ID); got.State == ghlogin.Waiting; got, _ = gh.ByID(l.ID) {
			time.Sleep(time.Second)
		}
		w, ok := github.Connected(r.l.Home, p.person)
		if !ok {
			l, _ := gh.ByID(l.ID)
			t.Fatalf("%s did not connect: %+v", p.person, l)
		}
		branch := "live-" + w.Login + "-" + stamp
		push(t, r, p.agent, repo, branch, "")
		out := ghAs(t, github.Dir(r.l.Home, p.person), "api", "repos/"+repo+"/commits/"+branch, "--jq", `.author.login + " " + .commit.author.email + " " + .committer.login`)
		t.Logf("%s's commit on GitHub: %s", p.agent, out)
		if want := w.Login + " " + w.Email() + " " + w.Login; out != want {
			t.Fatalf("%s's commit is credited %q, want %q", p.agent, out, want)
		}
		ghAs(t, github.Dir(r.l.Home, p.person), "api", "-X", "DELETE", "repos/"+repo+"/git/refs/heads/"+branch)
	}
}

// TestLiveANotConnectedSeatIsRefusedThePush: an agent of a member who has not connected GitHub, on the owner's machine, clones the
// repository's clone the machine made, commits, and its push is refused with the line that says why: nothing reaches GitHub.
// HANDLINE_LIVE=1 HANDLINE_LIVE_GITHUB_REPO=<owner/name> go test -run TestLiveANotConnectedSeatIsRefusedThePush -v ./lifecycle
func TestLiveANotConnectedSeatIsRefusedThePush(t *testing.T) {
	repo := liveRepo(t)
	r := newLaunchRig(t)
	teamtest.Seed(t, r.l.Home, "joe")
	owns(t, r, "p2", "joe")
	push(t, r, "joe", repo, "live-not-connected-"+time.Now().Format("20060102-150405"), github.NotConnectedLine)
}

func liveRepo(t *testing.T) string {
	t.Helper()
	if os.Getenv("HANDLINE_LIVE") != "1" {
		t.Skip("live: HANDLINE_LIVE=1")
	}
	repo := os.Getenv("HANDLINE_LIVE_GITHUB_REPO")
	if repo == "" {
		t.Fatal("HANDLINE_LIVE_GITHUB_REPO names a scratch repository the accounts may push to (owner/name)")
	}
	return repo
}

// push clones repo as this machine, then commits and pushes branch with agent's session environment; refused, it is told why in a line with want.
func push(t *testing.T, r *launchRig, agent, repo, branch, want string) {
	t.Helper()
	const force = true
	_, env, err := r.build(agent, nil, force, "main")
	if err != nil {
		t.Fatal(err)
	}
	vars := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_TERMINAL_PROMPT=0"}
	for k, v := range env {
		if strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "GH_") {
			vars = append(vars, k+"="+v)
		}
	}
	dir := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", "--depth", "1", "https://github.com/"+repo+".git", dir).CombinedOutput(); err != nil {
		t.Fatalf("the machine clones %s: %v\n%s", repo, err, out) // as a workspace's clone is made, before any seat
	}
	steps := [][]string{{"-C", dir, "switch", "-c", branch}, {"-C", dir, "commit", "--allow-empty", "-m", "live check by " + agent},
		{"-C", dir, "push", "origin", branch}}
	for i, args := range steps {
		cmd := exec.Command("git", args...)
		cmd.Env = vars
		out, err := cmd.CombinedOutput()
		if i == len(steps)-1 && want != "" {
			t.Logf("%s's push: %s", agent, out)
			if err == nil || !strings.Contains(string(out), want) {
				t.Fatalf("%s pushed, or was refused without the line: %v\n%s", agent, err, out)
			}
			return
		}
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// ghAs runs gh in config folder dir and answers its output.
func ghAs(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("gh", args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GH_CONFIG_DIR=" + dir}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(fmt.Errorf("gh %v: %w\n%s", args, err, out))
	}
	return strings.TrimSpace(string(out))
}
