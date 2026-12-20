package worktreesetup

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// installs is the install command each lockfile asks for, in the order a script runs them. A go.mod needs none: go fetches on build.
var installs = []struct{ lockfile, script string }{
	{"pnpm-lock.yaml", "pnpm install"},
	{"package-lock.json", "npm ci"},
	{"yarn.lock", "yarn install"},
	{"uv.lock", "uv sync"},
	{"Gemfile.lock", "bundle install"},
}

// Propose is the setup repo's own files suggest: the install command of each lockfile at its top, and the .env files there that git
// ignores, copied. It only reads the repo; saving it is the person's (repo.set).
func Propose(repo string) Setup {
	var scripts []string
	for _, in := range installs {
		if fi, err := os.Stat(filepath.Join(repo, in.lockfile)); err == nil && fi.Mode().IsRegular() {
			scripts = append(scripts, in.script)
		}
	}
	return Setup{Script: strings.Join(scripts, " && "), Copy: ignoredEnvs(repo)}
}

// ignoredEnvs is the .env files at repo's top that git ignores, by name: a tracked one (.env.example) is in every worktree already.
func ignoredEnvs(repo string) []string {
	matches, _ := filepath.Glob(filepath.Join(repo, ".env*"))
	var names []string
	for _, m := range matches {
		if fi, err := os.Lstat(m); err == nil && fi.Mode().IsRegular() {
			names = append(names, filepath.Base(m))
		}
	}
	if len(names) == 0 {
		return []string{}
	}
	r := gitrun.Run(repo, append([]string{"-c", "core.quotePath=false", "check-ignore", "--"}, names...)...)
	ignored := []string{}
	for _, name := range strings.Split(r.Stdout, "\n") {
		if name != "" {
			ignored = append(ignored, name)
		}
	}
	sort.Strings(ignored)
	return ignored
}
