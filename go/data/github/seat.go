package github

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

// Commit is the name and email a seat's commits carry: its person's typed author, else the default of their sign-in.
type Commit struct{ Name, Email string }

func (c Commit) valid() bool { return c.Name != "" && c.Email != "" }

// env is the four variables that name a commit's author and committer as c.
func (c Commit) env() map[string]string {
	return map[string]string{"GIT_AUTHOR_NAME": c.Name, "GIT_AUTHOR_EMAIL": c.Email, "GIT_COMMITTER_NAME": c.Name, "GIT_COMMITTER_EMAIL": c.Email}
}

// SeatOf is what a session of person's seat runs as on this machine: person connected GitHub here, its git and gh reach GitHub only
// as that account; else the machine's own git and gh are used. Its commits carry author (Commit), the one the person set or their
// sign-in gives, whichever it is; a zero author keeps the account's own while connected, else what the launch carries.
func SeatOf(home, person string, author Commit) Seat {
	w, ok := Connected(home, person)
	return SeatAs(home, person, w, ok, author)
}

// SeatAs is SeatOf on a machine where person is connected as w (connected) or not, as its heartbeat tells: a runner's, its folders
// named under home as the master names them for its swap to the runner's own.
func SeatAs(home, person string, w Who, connected bool, author Commit) Seat {
	if Dir(home, person) == "" {
		return Seat{}
	}
	env := map[string]string{}
	if author.valid() {
		env = author.env()
	}
	if connected && w.valid() {
		if !author.valid() {
			env = Commit{w.Author(), w.Email()}.env()
		}
		env["GH_CONFIG_DIR"], env["GIT_SSH_COMMAND"] = Dir(home, person), noSSH
		return Seat{Env: env, Unset: overrides, Git: overGitHub("!gh auth git-credential")}
	}
	if len(env) == 0 {
		return Seat{}
	}
	return Seat{Env: env}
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
