// Package projectdir makes a project's folder on the machine it runs on: a new folder under the projects folder, git init with a first
// commit, and a clone. The master runs it for its own machine and a runner for its own (runner.project).
package projectdir

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
)

// Refusal is a request this machine will not do; Field names the parameter at fault, "" for the folder's state.
type Refusal struct{ Why, Field string }

func (r *Refusal) Error() string { return r.Why }

func refuse(field, format string, a ...any) *Refusal {
	return &Refusal{Why: fmt.Sprintf(format, a...), Field: field}
}

// secretExcludes keep secrets out of the first commit and of every later add; they go to .git/info/exclude, never to a file of the folder.
var secretExcludes = []string{".env", ".env.*", "!.env.example", "*.pem", "*.p12", "id_rsa*", "id_ed25519*", ".DS_Store"}

const (
	InitLimit  = 4 * time.Minute // git add and commit of a big folder
	CloneLimit = 7 * time.Minute // under hl's deadline for the call (hlclient.Timeout)
)

// CloneProtocols are the transports a clone may use (GIT_ALLOW_PROTOCOL): never ext::, which runs a command, nor a local path. A test adds
// file to clone from a folder.
var CloneProtocols = []string{"https", "ssh", "git"}

// Make is a new project's folder under projects: <name>, or <name>-2 and so on past one that holds anything or is taken (a project's
// folder already); made says it was made here. projects inside a git checkout is refused: the checkout's top would be the project's
// folder, not the one made. machine is the name of this machine, which a refusal says.
func Make(projects, name, machine string, taken func(dir string) (bool, error)) (top string, made bool, err error) {
	if projects == "" {
		return "", false, refuse("folder", "the user on %s has no home folder to make a project's folder in: give folder", machine)
	}
	for i := 1; i < 1000; i++ {
		dir := filepath.Join(projects, name)
		if i > 1 {
			dir = fmt.Sprintf("%s-%d", dir, i)
		}
		if ents, err := os.ReadDir(dir); err == nil && len(ents) > 0 {
			continue
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			continue // a file, or a folder it cannot read
		}
		if held, err := taken(dir); err != nil {
			return "", false, err
		} else if held {
			continue
		}
		_, statErr := os.Stat(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", false, refuse("", "could not make %s: %v", dir, err)
		}
		made = errors.Is(statErr, os.ErrNotExist)
		top := topOf(dir)
		if top == filepath.Clean(dir) {
			return top, made, nil
		}
		if made {
			os.Remove(dir)
		}
		return top, made, refuse("", "%s is inside the git checkout %s: give folder", projects, top)
	}
	return "", false, refuse("", "no free folder for %s in %s", name, projects)
}

// topOf is dir's git checkout top, dir itself in none.
func topOf(dir string) string {
	r := gitrun.Run(dir, "rev-parse", "--show-toplevel")
	if r.RC != 0 {
		return filepath.Clean(dir)
	}
	return filepath.Clean(strings.TrimSpace(r.Stdout))
}

// Undo takes back what a failed create did to path: the .git made, when made, and the folder made, when empty. Best effort.
func Undo(path string, gitMade, folderMade bool) {
	if gitMade {
		os.RemoveAll(filepath.Join(path, ".git"))
	}
	if folderMade {
		os.Remove(path) // Remove takes no folder with anything else in it
	}
}

// Init makes path, a folder in no git repository, one: git init and a first commit of what it holds, secrets excluded. It waits for git
// until ctx ends. All or nothing: the .git made is removed when it fails. why says why not; the home folder and the folders above it are
// refused, and so is a folder holding a .git already (a broken one: git says no repository), which is not this call's.
func Init(ctx context.Context, path string) (branch, why string) {
	if _, err := os.Lstat(filepath.Join(path, ".git")); !errors.Is(err, os.ErrNotExist) {
		return "", "it holds a .git already that git reads as no repository: repair or remove it"
	}
	if home := paths.UserHome(); home != "" && isOrAbove(path, home) {
		return "", "it holds the home folder: choose a project folder inside it"
	}
	branch, why = firstCommit(ctx, path)
	if why != "" {
		if err := os.RemoveAll(filepath.Join(path, ".git")); err != nil {
			why += "; its .git could not be removed: " + err.Error()
		}
	}
	return branch, why
}

// firstCommit runs git init and commits what the folder holds, secrets excluded; it answers the branch, or why it failed.
func firstCommit(ctx context.Context, path string) (branch, why string) {
	args := []string{"init", "-q"}
	if gitrun.Run(path, "config", "--get", "init.defaultBranch").RC != 0 { // not a repository yet: system and global config
		args = append(args, "--initial-branch="+gitrun.IntegrationBranch)
	}
	if err := RunGit(ctx, path, nil, args...); err != nil {
		return "", "git init failed: " + err.Error()
	}
	exclude := filepath.Join(path, ".git", "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		return "", err.Error()
	}
	f, err := os.OpenFile(exclude, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err.Error()
	}
	_, err = f.WriteString("\n# secrets Handline keeps out of commits\n" + strings.Join(secretExcludes, "\n") + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err.Error()
	}
	if err := RunGit(ctx, path, nil, "add", "-A"); err != nil {
		return "", "git add failed: " + err.Error()
	}
	commit := append(identity(path), "-c", "commit.gpgsign=false", "commit", "-q", "--no-verify", "--allow-empty", "-m", "First commit")
	if err := RunGit(ctx, path, nil, gitrun.WithoutAutoMaintenance(commit...)...); err != nil {
		return "", "git commit failed: " + err.Error()
	}
	return strings.TrimSpace(gitrun.Run(path, "branch", "--show-current").Stdout), ""
}

// identity is the machine's user as the committer when git has no user.name or user.email: git would refuse the commit otherwise.
func identity(path string) []string {
	login, name := "handline", ""
	if u, err := user.Current(); err == nil { // no user record: the fallback names stand
		login, name = u.Username, u.Name
	}
	if name == "" {
		name = login
	}
	var out []string
	if gitrun.Run(path, "config", "--get", "user.name").RC != 0 {
		out = append(out, "-c", "user.name="+name)
	}
	if gitrun.Run(path, "config", "--get", "user.email").RC != 0 {
		host, err := os.Hostname()
		if err != nil || host == "" {
			host = "localhost"
		}
		out = append(out, "-c", "user.email="+login+"@"+host)
	}
	return out
}

// CheckURL refuses a clone source that is no https, ssh or git address.
func CheckURL(src string) error {
	if src == "" || strings.HasPrefix(src, "-") || textsafe.HasUnsafe(src) || !slices.Contains(CloneProtocols, Transport(src)) {
		return refuse("url", "url is a repository's https, ssh or git address")
	}
	return nil
}

// CloneDest is where src is cloned when no path is given: its repository's name under projects. machine is the name of this machine,
// which a refusal says.
func CloneDest(src, projects, machine string) (string, error) {
	name := RepoName(src)
	if name == "" {
		return "", refuse("url", "url ends in no repository name to call its folder: give path")
	}
	if projects == "" {
		return "", refuse("path", "the user on %s has no home folder to clone under: give path", machine)
	}
	return filepath.Join(projects, name), nil
}

// Clone clones src (checked by CheckURL) into path, absolute and missing or an empty folder, until ctx ends.
func Clone(ctx context.Context, src, path string) error {
	if !filepath.IsAbs(path) {
		return refuse("path", "path is an absolute path")
	}
	path = filepath.Clean(path)
	if ents, err := os.ReadDir(path); err == nil && len(ents) > 0 {
		return refuse("", "%s already exists and is not empty: choose another folder", path)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return refuse("", "%s exists and is not an empty folder: choose another folder", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return refuse("", "%v", err)
	}
	// git clones into a folder of its own beside path, renamed to path when done: a failure removes only that, and a rename onto a
	// folder another call filled meanwhile fails instead of mixing the two.
	tmp, err := os.MkdirTemp(filepath.Dir(path), "."+filepath.Base(path)+".clone-")
	if err != nil {
		return refuse("", "%v", err)
	}
	defer os.RemoveAll(tmp)
	into := filepath.Join(tmp, "repo")
	if err := RunGit(ctx, "", NoPrompts(), "clone", "-q", "--", src, into); err != nil {
		return refuse("", "git clone failed: %v", err)
	}
	os.Remove(path) // the empty folder given, if any: os.Rename takes no folder's place, and Remove takes no folder that is not empty
	if err := os.Rename(into, path); err != nil {
		return refuse("", "%s was filled while the clone ran: choose another folder", path)
	}
	return nil
}

// NoPrompts is gitrun.NoPrompts with the transports a clone may use.
func NoPrompts() []string { return gitrun.NoPrompts(CloneProtocols) }

// RunGit runs git in its own process group, so a stop also stops the helpers it started (git-remote-https, index-pack); the error is
// git's last line.
func RunGit(ctx context.Context, dir string, env []string, args ...string) error {
	cmd := gitrun.Command(ctx, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return errors.New("stopped before it ended")
	}
	if line := lastLine(stderr.String()); line != "" {
		return errors.New(line)
	}
	return err
}

// Transport is the protocol git would clone src over: the scheme of scheme://, the helper of helper::, ssh for user@host:path, file for a
// local path.
func Transport(src string) string {
	if i := strings.Index(src, "://"); i > 0 {
		return strings.ToLower(src[:i])
	}
	if i := strings.Index(src, "::"); i > 0 {
		return strings.ToLower(src[:i])
	}
	if colon := strings.IndexByte(src, ':'); colon > 0 && !strings.Contains(src[:colon], "/") {
		return "ssh"
	}
	return "file"
}

// Shown is the url with any user and password taken out, to be said and kept.
func Shown(src string) string {
	if u, err := url.Parse(src); err == nil && u.User != nil {
		u.User = nil
		return u.String()
	}
	return src
}

// RepoName is the url's last part less .git: the folder name git clone would choose.
func RepoName(src string) string {
	s := strings.TrimRight(src, "/")
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(s, ".git")
	if s == "" || s == "." || s == ".." {
		return ""
	}
	return s
}

// isOrAbove: path is dir or one of its parents.
func isOrAbove(path, dir string) bool {
	rel, err := filepath.Rel(path, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Remote is another machine's projectdir, reached over runner.project.
type Remote interface {
	// Project runs op ("check", "make", "init", "clone", "undo") there with p, waiting up to wait.
	Project(op string, p map[string]any, wait time.Duration) (map[string]any, error)
	// Name is the machine's name, as people read it.
	Name() string
}

// Origin is the URL another machine clones folder's repo from: its origin's, with any password taken out and, but over ssh, the user
// too (a token often stands there); "" when it has none or names a place only this machine reaches (a local path, file://). read is
// false when git could not say (a timeout, a folder it cannot read): whoever keeps it keeps what it had.
func Origin(ctx context.Context, folder string) (url string, read bool) {
	out, err := gitrun.Command(ctx, "-C", folder, "remote", "get-url", "origin").Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return Cloneable(strings.TrimSpace(string(out))), true
	case errors.As(err, &exit) && exit.ExitCode() == 2 && ctx.Err() == nil: // git's "No such remote"
		return "", true
	}
	return "", false
}

// Origins is Origin of each folder, by folder, read within 5 seconds: a folder not read is left out, so whoever keeps them keeps
// what it had for it.
func Origins(folders []string) map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out := make(map[string]string, len(folders))
	for _, f := range folders {
		if url, read := Origin(ctx, f); read {
			out[f] = url
		}
	}
	return out
}

// Cloneable is src as Origin keeps it: "" for a local one. The user part is cut by hand, never by a URL parser, which gives up on
// a malformed URL that may still carry a token.
func Cloneable(src string) string {
	if src == "" || Transport(src) == "file" {
		return ""
	}
	scheme, rest, ok := strings.Cut(src, "://")
	if !ok {
		return src
	}
	host, path, _ := strings.Cut(rest, "/")
	at := strings.LastIndexByte(host, '@')
	if at < 0 {
		return src
	}
	user := host[:at]
	host = host[at+1:]
	if strings.EqualFold(scheme, "ssh") {
		user, _, _ = strings.Cut(user, ":")
		host = user + "@" + host
	}
	if path == "" && !strings.Contains(rest, "/") {
		return scheme + "://" + host
	}
	return scheme + "://" + host + "/" + path
}
