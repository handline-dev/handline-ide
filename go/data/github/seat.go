package github

import (
	"os"
	"path/filepath"
	"slices"
)

// GitConfig is one git setting a seat's environment carries (GIT_CONFIG_KEY_n, GIT_CONFIG_VALUE_n): the clone's config is never written.
type GitConfig struct{ Key, Value string }

// Seat is what a session's git and gh run as: the variables its environment gets, those it must not carry from whoever launched it,
// and git settings added after any it carries.
type Seat struct {
	Env   map[string]string
	Unset []string
	Git   []GitConfig
}

// overrides is what a seat that sets GH_CONFIG_DIR drops from what it carries: a token gh and its git helper take before the folder,
// and git settings read after the seat's own.
var overrides = []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GH_HOST", "GIT_CONFIG_PARAMETERS"}

// Authors is the variables that name a commit's author and committer.
var Authors = []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"}

// NotConnectedLine is what a push, or a fetch GitHub asks credentials for, says in a seat whose person has not connected GitHub.
const NotConnectedLine = "Handline: the person this agent works for has not connected their GitHub account, so git does not reach GitHub as anyone else; they connect it in Handline"

// notConnectedDir is the gh config folder of a seat whose person has not connected GitHub.
const notConnectedDir = "not-connected"

// placeholder stands where a token would be in the not-connected folder's hosts.yml: gh sends it and GitHub refuses it, so gh never
// falls back to the keychain. It is no secret.
const placeholder = "github-not-connected-in-handline"

const notConnectedHosts = `github.com:
    oauth_token: ` + placeholder + `
    git_protocol: https
    user: github-not-connected
    users:
        github-not-connected:
            oauth_token: ` + placeholder + `
`

// SeatOf is what a session of person's seat runs as on this machine, whose person is machine ("" for none known). A person who
// connected GitHub here commits as that account, and git and gh reach GitHub only as it. One who did not, on a machine not theirs,
// commits as today but reaches GitHub as no one: git's only credential helper for it says so and quits, so a push, or a fetch GitHub
// asks credentials for, stops there; and gh gets a folder with no token. On their own machine, or on one whose person is not known,
// the machine's own git and gh are theirs: nothing is set.
func SeatOf(home, person, machine string) (Seat, error) {
	w, ok := Connected(home, person)
	seat := SeatAs(home, person, machine, w, ok)
	if seat.Env["GH_CONFIG_DIR"] == notConnected(home) {
		if err := EnsureNotConnected(home); err != nil {
			return Seat{}, err
		}
	}
	return seat, nil
}

// SeatAs is SeatOf on a machine where person is connected as w (connected) or not, as its heartbeat tells: a runner's, its folders
// named under home as the master names them for its swap to the runner's own, and its not-connected folder written there
// (EnsureNotConnected).
func SeatAs(home, person, machine string, w Who, connected bool) Seat {
	if Dir(home, person) == "" {
		return Seat{}
	}
	if connected && w.valid() {
		return Seat{
			Env: map[string]string{
				"GH_CONFIG_DIR":   Dir(home, person),
				"GIT_AUTHOR_NAME": w.Author(), "GIT_AUTHOR_EMAIL": w.Email(),
				"GIT_COMMITTER_NAME": w.Author(), "GIT_COMMITTER_EMAIL": w.Email(),
				"GIT_SSH_COMMAND": noSSH,
			},
			Unset: overrides,
			Git:   overGitHub("!gh auth git-credential"),
		}
	}
	if machine == "" || machine == person {
		return Seat{}
	}
	return Seat{
		Env:   map[string]string{"GH_CONFIG_DIR": notConnected(home), "GIT_SSH_COMMAND": noSSH},
		Unset: append(slices.Clone(overrides), Authors...),
		Git:   overGitHub(`!f() { echo "` + NotConnectedLine + `" >&2; echo quit=1; }; f`),
	}
}

// noSSH is the ssh a seat's git runs: GitHub refused, with the line that says why, so the machine's ssh key never reaches it whatever
// the machine's git config rewrites a remote to; any other host as ssh would. A host alias in ~/.ssh/config is not seen.
const noSSH = `f() { for a; do case "$a" in *github.com*) echo "` + SSHLine + `" >&2; exit 1;; esac; done; exec ssh "$@"; }; f`

// SSHLine is what a seat's git says when it would reach GitHub over ssh.
const SSHLine = "Handline: an agent reaches GitHub over https as the person it works for, never with a local ssh key"

// overGitHub makes helper the only credential helper for GitHub, the empty value first clearing those set before (the Mac's keychain,
// gh's own setup) for GitHub only, and sends GitHub's ssh remotes over https.
func overGitHub(helper string) []GitConfig {
	return []GitConfig{
		{"credential.https://github.com.helper", ""},
		{"credential.https://github.com.helper", helper},
		{"url.https://github.com/.insteadOf", "git@github.com:"},
		{"url.https://github.com/.insteadOf", "ssh://git@github.com/"},
	}
}

// OverHTTPS is base (KEY=value entries) with GitHub's ssh remotes sent over https, as a connected person's seat has them.
func OverHTTPS(base []string) []string {
	return Seat{Unset: overrides, Git: overGitHub("")}.Environ(base)
}

func notConnected(home string) string { return filepath.Join(Root(home), notConnectedDir) }

// NotConnected is the folder every seat whose person has not connected GitHub shares: read by their gh, written by no session.
func NotConnected(home string) string { return notConnected(home) }

// EnsureNotConnected writes the not-connected folder of home, when missing or changed.
func EnsureNotConnected(home string) error {
	f := filepath.Join(notConnected(home), hostsFile)
	if b, err := os.ReadFile(f); err == nil && string(b) == notConnectedHosts {
		return nil
	}
	if err := os.MkdirAll(notConnected(home), 0o700); err != nil {
		return err
	}
	return os.WriteFile(f, []byte(notConnectedHosts), 0o600)
}
