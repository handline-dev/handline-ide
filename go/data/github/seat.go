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
	if Dir(home, person) == "" {
		return Seat{}, nil
	}
	if w, ok := Connected(home, person); ok {
		return Seat{
			Env: map[string]string{
				"GH_CONFIG_DIR":   Dir(home, person),
				"GIT_AUTHOR_NAME": w.Author(), "GIT_AUTHOR_EMAIL": w.Email(),
				"GIT_COMMITTER_NAME": w.Author(), "GIT_COMMITTER_EMAIL": w.Email(),
				"GIT_SSH_COMMAND": noSSH,
			},
			Unset: overrides,
			Git:   overGitHub("!gh auth git-credential"),
		}, nil
	}
	if machine == "" || machine == person {
		return Seat{}, nil
	}
	dir, err := ensureNotConnected(home)
	if err != nil {
		return Seat{}, err
	}
	return Seat{
		Env:   map[string]string{"GH_CONFIG_DIR": dir, "GIT_SSH_COMMAND": noSSH},
		Unset: append(slices.Clone(overrides), Authors...),
		Git:   overGitHub(`!f() { echo "` + NotConnectedLine + `" >&2; echo quit=1; }; f`),
	}, nil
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

// ensureNotConnected is the not-connected folder, written when missing or changed.
func ensureNotConnected(home string) (string, error) {
	dir := filepath.Join(Root(home), notConnectedDir)
	f := filepath.Join(dir, hostsFile)
	if b, err := os.ReadFile(f); err == nil && string(b) == notConnectedHosts {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, os.WriteFile(f, []byte(notConnectedHosts), 0o600)
}
