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

// A seat of a person who connected GitHub asks gh, in their own folder, for git's credentials; its commits carry the author set for
// the person, else their GitHub account's own.
func TestAConnectedSeatRunsAsItsPerson(t *testing.T) {
	home := t.TempDir()
	connect(t, home, "p2", Who{ID: 42, Login: "kim-gh", Name: "Kim"})
	typed := Commit{Name: "Kim L", Email: "kim@example.com"}
	for _, c := range []struct {
		author      Commit
		name, email string
	}{{Commit{}, "Kim", "42+kim-gh@users.noreply.github.com"}, {typed, "Kim L", "kim@example.com"}} {
		s := SeatOf(home, "p2", c.author)
		if s.Env["GH_CONFIG_DIR"] != Dir(home, "p2") || s.Env["GIT_AUTHOR_NAME"] != c.name || s.Env["GIT_COMMITTER_NAME"] != c.name ||
			s.Env["GIT_AUTHOR_EMAIL"] != c.email || s.Env["GIT_COMMITTER_EMAIL"] != c.email {
			t.Fatalf("%+v: %v", c.author, s.Env)
		}
		if s.Git[0] != (GitConfig{"credential.https://github.com.helper", ""}) || s.Git[1] != (GitConfig{"credential.https://github.com.helper", "!gh auth git-credential"}) ||
			!slices.Contains(s.Git, GitConfig{"url.https://github.com/.insteadOf", "git@github.com:"}) {
			t.Fatalf("the git settings are %v", s.Git)
		}
	}
}

// A connected seat drops a token gh would take before its folder and refuses ssh to GitHub, whose command says why.
func TestAConnectedSeatDropsCarriedTokensAndRefusesSSH(t *testing.T) {
	home := t.TempDir()
	connect(t, home, "p2", Who{ID: 42, Login: "kim-gh"})
	s := SeatOf(home, "p2", Commit{})
	if !slices.Contains(s.Unset, "GH_TOKEN") || !slices.Contains(s.Unset, "GITHUB_TOKEN") || !slices.Contains(s.Unset, "GIT_CONFIG_PARAMETERS") {
		t.Fatalf("unset %v", s.Unset)
	}
	cmd := exec.Command("sh", "-c", s.Env["GIT_SSH_COMMAND"]+` "$@"`, "ssh", "git@github.com", "git-upload-pack 'a/b.git'")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), SSHLine) {
		t.Fatalf("ssh to GitHub: %v %s", err, out)
	}
}

// A seat of a person who has not connected GitHub uses the machine's own git and gh, and carries only their author: nothing at all
// when none is known.
func TestANotConnectedSeatKeepsTheMachinesGitWithItsPersonsAuthor(t *testing.T) {
	home := t.TempDir()
	s := SeatOf(home, "p2", Commit{Name: "Lee", Email: "lee@example.com"})
	if s.Env["GIT_AUTHOR_NAME"] != "Lee" || s.Env["GIT_COMMITTER_EMAIL"] != "lee@example.com" || s.Env["GH_CONFIG_DIR"] != "" || s.Git != nil || s.Unset != nil {
		t.Fatalf("%+v", s)
	}
	if out, err := fill(t, s, "https://github.com/a/b.git", "push"); err != nil || !strings.Contains(out, "password=machine-token") {
		t.Fatalf("a push's credential is the machine's: %v\n%s", err, out)
	}
	if s := SeatOf(home, "p2", Commit{}); s.Env != nil || s.Git != nil {
		t.Fatalf("no author known: %+v", s)
	}
	if s := SeatOf(home, "a5", Commit{Name: "Lee", Email: "lee@example.com"}); s.Env != nil { // no person
		t.Fatalf("an agent key: %+v", s)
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
	s := SeatOf(home, "p2", Commit{})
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
