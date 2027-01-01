// Package cliupdate updates a vendor's CLI on a device the way it was installed there, for every vendor through one path. The way is read from
// where the binary Handline starts really is; a vendor declares only its command, its npm package, where its own installer puts it, and its
// command for updating itself (agent.Tool). Success is a newer version read back, never an exit code or what the tool printed.
package cliupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
)

// Way is how a CLI was installed on a device.
type Way string

// The ways a CLI is found installed. Anything else (pnpm, bun, a copy built by hand) is Unknown: Handline does not update it from here.
const (
	Homebrew Way = "homebrew"
	Npm      Way = "npm"
	Own      Way = "own" // the vendor's own installer, which also updates itself
	Unknown  Way = "unknown"
)

// Source is the way a binary was installed and what finding the command for it needs: the Homebrew prefix and the cask or formula it is under,
// or the npm global prefix.
type Source struct {
	Way      Way
	Prefix   string // Homebrew's or npm's prefix: the folder whose bin holds the brew or npm that owns the binary
	Cask     string // the Homebrew cask the binary is under, "" for a formula
	Formula  string // the Homebrew formula the binary is under, "" for a cask
	Binary   string // the binary as Handline starts it: the path a person runs by hand, not the version's folder an update replaces
	Resolved string // where it really is
}

// WayOf reads how tool's binary at path was installed, from where it really is (the link resolved). home is the user's home, under which a
// vendor's own installer puts it or keeps what the command links to: a link into pnpm or a copy built by hand is not that, whatever folder
// the link is in.
func WayOf(path, home string, tool agent.Tool) Source {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		real = path
	}
	s := Source{Way: Unknown, Binary: path, Resolved: real}
	if prefix, rest, ok := strings.Cut(real, "/Caskroom/"); ok {
		s.Way, s.Prefix, s.Cask = Homebrew, prefix, strings.SplitN(rest, "/", 2)[0]
		return s
	}
	if prefix, rest, ok := strings.Cut(real, "/Cellar/"); ok {
		s.Way, s.Prefix, s.Formula = Homebrew, prefix, strings.SplitN(rest, "/", 2)[0]
		return s
	}
	if prefix, _, ok := strings.Cut(real, "/lib/node_modules/"); ok && tool.NpmPackage != "" {
		s.Way, s.Prefix = Npm, prefix
		return s
	}
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	for _, dir := range append(slices.Clone(tool.InstallDirs), tool.DataDirs...) {
		if home != "" && strings.HasPrefix(real, filepath.Join(home, dir)+string(filepath.Separator)) {
			s.Way = Own
			return s
		}
	}
	return s
}

// Available reports whether Handline can run the installed CLI's update here.
func Available(home string) map[string]bool {
	out := map[string]bool{}
	for _, tool := range agent.Tools() {
		driver, ok := agent.New(tool.Vendor, agent.Host{})
		if !ok {
			continue
		}
		binary := driver.Binary()
		if !filepath.IsAbs(binary) {
			continue
		}
		if _, err := os.Stat(binary); err != nil {
			continue
		}
		out[tool.Vendor] = canUpdate(binary, home, tool)
	}
	return out
}

func canUpdate(binary, home string, tool agent.Tool) bool {
	return len(WayOf(binary, home, tool).Argv(tool)) != 0
}

// Argv is the command that updates the binary the way it was installed, with the full path of the tool that runs it so no other copy is
// reached; empty for a way Handline does not update (Unknown), or when the tool that owns it is not there.
func (s Source) Argv(tool agent.Tool) []string {
	switch s.Way {
	case Homebrew:
		brew := filepath.Join(s.Prefix, "bin", "brew")
		if _, err := os.Stat(brew); err != nil {
			return nil
		}
		if s.Cask != "" {
			return []string{brew, "upgrade", "--cask", s.Cask}
		}
		return []string{brew, "upgrade", s.Formula}
	case Npm:
		npm := filepath.Join(s.Prefix, "bin", "npm")
		if _, err := os.Stat(npm); err != nil {
			// a global folder a person set with npm's prefix setting holds the tool and not npm: the one on PATH installs into it
			if npm, err = exec.LookPath("npm"); err != nil {
				return nil
			}
		}
		return []string{npm, "install", "-g", "--prefix", s.Prefix, tool.NpmPackage + "@latest"}
	case Own:
		if len(tool.Update) == 0 {
			return nil
		}
		return append([]string{s.Binary}, tool.Update...)
	}
	return nil
}

// Run is argv as it is run: npm starts with #!/usr/bin/env node, so the folder of the npm chosen goes first on PATH for the run and it finds
// its own node. Argv is what a person runs by hand, where their shell has a PATH.
func (s Source) Run(argv []string) []string {
	if s.Way != Npm || len(argv) == 0 {
		return argv
	}
	return append([]string{"/usr/bin/env", "PATH=" + filepath.Dir(argv[0]) + string(os.PathListSeparator) + os.Getenv("PATH")}, argv...)
}
