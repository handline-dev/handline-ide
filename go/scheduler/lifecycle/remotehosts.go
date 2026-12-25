package lifecycle

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/handline/handline/go/data/team"
)

// scpRemote is the short ssh form of a git remote: [user@]host:path.
var scpRemote = regexp.MustCompile(`^(?:[\w.-]+@)?([\w.-]+):[^/\\]`)

// RemoteHosts are the hosts a worktree's git remotes name (`git remote -v` lines), each one a sandbox host entry: the sandbox lets a
// session push and open a pull request to its own repository's host without an ask. github.com brings api.github.com, which the GitHub
// tool reaches. A remote that is a local path, or names no host a sandbox can allow, adds nothing.
func RemoteHosts(remotes string) []string {
	var out []string
	add := func(host string) {
		host = strings.ToLower(host)
		if team.SandboxEntryProblem(team.SandboxHost, host) != "" {
			return
		}
		for _, h := range out {
			if h == host {
				return
			}
		}
		out = append(out, host)
	}
	for _, line := range strings.Split(remotes, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		address, host := fields[1], ""
		if strings.Contains(address, "://") {
			if u, err := url.Parse(address); err == nil {
				host = u.Hostname()
			}
		} else if m := scpRemote.FindStringSubmatch(address); m != nil {
			host = m[1]
		}
		add(host)
		if strings.ToLower(host) == "github.com" {
			add("api.github.com")
		}
	}
	return out
}

// remoteHosts are the hosts of the remotes of the git repository worktree is in.
func (l *Launcher) remoteHosts(worktree string) []string {
	if worktree == "" {
		return nil
	}
	return RemoteHosts(l.git(worktree, "remote", "-v"))
}
