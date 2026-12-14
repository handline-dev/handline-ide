package github

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// connect makes person connected on home as w, as a finished gh login leaves it.
func connect(t *testing.T, home, person string, w Who) {
	t.Helper()
	dir, err := Pending(home, person)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("github.com:\n    oauth_token: fake\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Keep(home, person, dir, w); err != nil {
		t.Fatal(err)
	}
}

// gitEnv is the environment a git run in a seat gets: the seat's variables and git settings, and nothing of the machine's own config.
func gitEnv(t *testing.T, s Seat) []string {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0"}
	for k, v := range s.Env {
		env = append(env, k+"="+v)
	}
	// a helper the machine has, which the seat's settings must clear
	cfg := []GitConfig{{"credential.helper", "!f() { echo username=machine; echo password=machine-token; }; f"}}
	for i, c := range append(cfg, s.Git...) {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, c.Key), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, c.Value))
	}
	return append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(cfg)+len(s.Git)))
}

// A seat of a person who connected GitHub commits as their account and asks gh, in their own folder, for git's credentials.
func TestAConnectedSeatRunsAsItsPerson(t *testing.T) {
	home := t.TempDir()
	connect(t, home, "p2", Who{ID: 42, Login: "kim-gh", Name: "Kim"})
	for _, machine := range []string{"p1", "p2", ""} { // on any machine, their own included
		s, err := SeatOf(home, "p2", machine)
		if err != nil {
			t.Fatal(err)
		}
		if s.Env["GH_CONFIG_DIR"] != Dir(home, "p2") || s.Env["GIT_AUTHOR_NAME"] != "Kim" || s.Env["GIT_COMMITTER_EMAIL"] != "42+kim-gh@users.noreply.github.com" ||
			s.Env["GIT_AUTHOR_EMAIL"] != "42+kim-gh@users.noreply.github.com" || s.Env["GIT_COMMITTER_NAME"] != "Kim" {
			t.Fatalf("on %q: %v", machine, s.Env)
		}
		if s.Git[0] != (GitConfig{"credential.https://github.com.helper", ""}) || s.Git[1] != (GitConfig{"credential.https://github.com.helper", "!gh auth git-credential"}) ||
			!slices.Contains(s.Git, GitConfig{"url.https://github.com/.insteadOf", "git@github.com:"}) {
			t.Fatalf("on %q the git settings are %v", machine, s.Git)
		}
	}
}

// A seat drops a token gh would take before its folder, and the not-connected one drops a carried author; neither reaches GitHub over
// ssh, whose command refuses it with the line that says why.
func TestASeatDropsCarriedTokensAndRefusesSSH(t *testing.T) {
	home := t.TempDir()
	connect(t, home, "p2", Who{ID: 42, Login: "kim-gh"})
	on, err := SeatOf(home, "p2", "p1")
	if err != nil {
		t.Fatal(err)
	}
	off, err := SeatOf(home, "p3", "p1")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []Seat{on, off} {
		if !slices.Contains(s.Unset, "GH_TOKEN") || !slices.Contains(s.Unset, "GITHUB_TOKEN") || !slices.Contains(s.Unset, "GIT_CONFIG_PARAMETERS") {
			t.Fatalf("unset %v", s.Unset)
		}
		cmd := exec.Command("sh", "-c", s.Env["GIT_SSH_COMMAND"]+` "$@"`, "ssh", "git@github.com", "git-upload-pack 'a/b.git'")
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), SSHLine) {
			t.Fatalf("ssh to GitHub: %v %s", err, out)
		}
	}
	if !slices.Contains(off.Unset, "GIT_AUTHOR_EMAIL") || slices.Contains(on.Unset, "GIT_AUTHOR_EMAIL") {
		t.Fatalf("authors unset: %v / %v", off.Unset, on.Unset)
	}
}

// A seat of a person who has not connected GitHub, on another person's machine, gets no GitHub credential: git's helpers for GitHub,
// the machine's among them, are cleared and the one left says why and stops git; gh gets a folder holding no token. On their own machine, or one
// whose person is not known, nothing is set.
func TestANotConnectedSeatPushesAsNoOne(t *testing.T) {
	home := t.TempDir()
	s, err := SeatOf(home, "p2", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := fill(t, s, "https://github.com/a/b.git", "push"); err == nil || !strings.Contains(out, NotConnectedLine) || strings.Contains(out, "machine-token") {
		t.Fatalf("a push's credential: %v\n%s", err, out)
	}
	if out, err := fill(t, s, "git@github.com:a/b.git", "push"); err == nil || !strings.Contains(out, NotConnectedLine) {
		t.Fatalf("a push to an ssh remote: %v\n%s", err, out)
	}
	if out, err := fill(t, s, "https://github.com/a/b.git", "fetch"); err == nil || strings.Contains(out, "machine-token") {
		t.Fatalf("a fetch GitHub asks credentials for: %v\n%s", err, out)
	}
	if out, err := fill(t, s, "https://gitlab.com/a/b.git", "push"); err != nil || !strings.Contains(out, "password=machine-token") {
		t.Fatalf("another host is the machine's as before: %v\n%s", err, out)
	}
	hosts, err := os.ReadFile(filepath.Join(s.Env["GH_CONFIG_DIR"], hostsFile))
	if err != nil || string(hosts) != notConnectedHosts {
		t.Fatalf("the not-connected folder's hosts.yml: %q %v", hosts, err)
	}
	if s.Env["GIT_AUTHOR_EMAIL"] != "" {
		t.Fatalf("a not-connected seat's commits carry %q", s.Env["GIT_AUTHOR_EMAIL"])
	}
	for _, machine := range []string{"p2", ""} {
		if s, err := SeatOf(home, "p2", machine); err != nil || s.Env != nil || s.Git != nil {
			t.Fatalf("on %q: %+v %v", machine, s, err)
		}
	}
	if s, err := SeatOf(home, "a5", "p1"); err != nil || s.Env != nil { // no person
		t.Fatalf("an agent key: %+v %v", s, err)
	}
}

// fill is the credential git asks its helpers for when it fetches or pushes remote in seat s: the URL git would use, after the seat's
// rewrites, handed to git credential fill.
func fill(t *testing.T, s Seat, remote, how string) (string, error) {
	t.Helper()
	repo := t.TempDir()
	env := gitEnv(t, s)
	run := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env, cmd.Stdin = env, strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("", "init", "-q"); err != nil {
		t.Fatal(out)
	}
	if out, err := run("", "remote", "add", "origin", remote); err != nil {
		t.Fatal(out)
	}
	args := []string{"remote", "get-url", "origin"}
	if how == "push" {
		args = append(args, "--push")
	}
	url, err := run("", args...)
	if err != nil {
		t.Fatal(url)
	}
	return run("url="+strings.TrimSpace(url)+"\n\n", "credential", "fill")
}

// Without the seat's settings the machine's helper answers a push: the test's stand-in for the Mac owner's login is real.
func TestTheMachinesHelperAnswersWithoutASeat(t *testing.T) {
	if out, err := fill(t, Seat{}, "https://github.com/a/b.git", "push"); err != nil || !strings.Contains(out, "password=machine-token") {
		t.Fatalf("git credential fill: %v\n%s", err, out)
	}
}

// A connected seat's credential comes from gh, in the person's folder, and never from the machine's helper.
func TestAConnectedSeatsCredentialIsGhs(t *testing.T) {
	home := t.TempDir()
	connect(t, home, "p2", Who{ID: 42, Login: "kim-gh"})
	s, err := SeatOf(home, "p2", "p1")
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range s.Git { // a stand-in for gh, which answers the folder it is given
		if c.Value == "!gh auth git-credential" {
			s.Git[i].Value = "!f() { echo username=gh; echo password=from-$GH_CONFIG_DIR; }; f"
		}
	}
	for _, remote := range []string{"https://github.com/a/b.git", "git@github.com:a/b.git"} {
		for _, how := range []string{"fetch", "push"} {
			if out, err := fill(t, s, remote, how); err != nil || !strings.Contains(out, "password=from-"+Dir(home, "p2")) {
				t.Fatalf("%s %s: %v\n%s", how, remote, err, out)
			}
		}
	}
}

// A seat may not read another person's folder nor a login under way, nor the folder of a person who has not connected yet. Dropping a
// person's connection leaves their folder holding no token, so a seat of theirs still running reaches GitHub as no one.
func TestOthersAndDrop(t *testing.T) {
	home := t.TempDir()
	connect(t, home, "p2", Who{ID: 42, Login: "kim-gh"})
	connect(t, home, "p3", Who{ID: 43, Login: "lee-gh"})
	if _, err := SeatOf(home, "p4", "p1"); err != nil { // makes the not-connected folder
		t.Fatal(err)
	}
	pending, err := Pending(home, "p3")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{pending, filepath.Join(Root(home), ".p5-login"), Dir(home, "p3"), Dir(home, "p5")}
	if got := Others(home, "p2", []string{"p2", "p3", "p5"}); !slices.Equal(got, want) {
		t.Fatalf("hidden from p2: %v", got)
	}
	if got := Connections(home); len(got) != 2 || got["p3"].Login != "lee-gh" {
		t.Fatalf("connections: %v", got)
	}
	if err := Drop(home, "p3"); err != nil {
		t.Fatal(err)
	}
	if _, ok := Connected(home, "p3"); ok {
		t.Fatal("p3 is still connected")
	}
	if b, err := os.ReadFile(filepath.Join(Dir(home, "p3"), hostsFile)); err != nil || string(b) != notConnectedHosts {
		t.Fatalf("p3's token file: %q %v", b, err)
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatalf("p3's login folder: %v", err)
	}
	if Dir(home, "../p3") != "" || Drop(home, "..") != nil {
		t.Fatal("a key that is no person's names a folder")
	}
}
