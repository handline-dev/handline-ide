package reads

import (
	"context"
	"encoding/json"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/termchan"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
)

// MissingTool is DaemonStatus.missing_tools' item: a tool agents are run with that this machine lacks, and the shell command that installs it.
type MissingTool struct {
	Tool    string                `json:"tool"`
	Fix     string                `json:"fix"`
	Install *termchan.ToolInstall `json:"install,omitempty"`
}

// missingTools is DaemonStatus.missing_tools: none when the daemon runs no agent side. Another vendor's CLI is listed only while
// an account or an agent uses it, so a founder who never picked it never sees it missing.
func (e *Env) missingTools(vendors []VendorStatus) []MissingTool {
	if e.Claude == "" {
		return nil
	}
	out := append(MissingTools(e.Claude), e.githubTool()...)
	var inUse map[string]bool
	for _, v := range vendors {
		if v.Vendor == team.DefaultVendor || v.Installed {
			continue
		}
		if inUse == nil {
			inUse = e.vendorsInUse()
		}
		if inUse[v.Vendor] {
			out = append(out, MissingTool{Tool: v.Binary, Fix: v.Fix})
		}
	}
	return out
}

// VendorStatus is DaemonStatus.vendors' item: a vendor agents can run on, its command, whether that is on PATH and how to install it.
type VendorStatus struct {
	Vendor    string                `json:"vendor"`
	Binary    string                `json:"binary"`
	Installed bool                  `json:"installed"`
	Fix       string                `json:"fix"`
	Install   *termchan.ToolInstall `json:"install,omitempty"`
}

// vendors is DaemonStatus.vendors: every registered vendor CLI, read at each call; claude at the path agents are run with.
func (e *Env) vendors() []VendorStatus {
	var out []VendorStatus
	for _, t := range agent.Tools() {
		look := t.Command
		if t.Vendor == team.DefaultVendor && e.Claude != "" {
			look = e.Claude
		}
		_, err := exec.LookPath(look)
		out = append(out, VendorStatus{Vendor: t.Vendor, Binary: t.Command, Installed: err == nil, Fix: t.Fix})
	}
	return out
}

// vendorsInUse is the vendors an account or an agent runs on.
func (e *Env) vendorsInUse() map[string]bool {
	in := map[string]bool{}
	for _, acct := range paths.ListAccounts(e.Home) {
		in[team.AccountVendor(e.Home, acct)] = true
	}
	roster := team.NewRosterOn(e.DB, e.Home)
	for _, a := range e.listAgents() {
		if cfg, err := roster.Read(a); err == nil {
			v, _, _ := team.Parts(cfg)
			in[v] = true
		}
	}
	return in
}

// MissingTools are the tools agents are run with that this machine lacks: claude, git and tmux.
// The daemon still starts without them, so the app can show what to install.
func MissingTools(claude string) []MissingTool {
	stub := ""
	if runtime.GOOS == "darwin" {
		stub = macGitStub
	}
	return missingTools(claude, stub, hasDevTools)
}

// macGitStub is the git every Mac has, which only forwards to the command line tools: without them it is no git.
const macGitStub = "/usr/bin/git"

// hasDevTools is whether the command line tools are installed. It never runs the stub, which would raise Apple's install dialog.
func hasDevTools() bool { return exec.Command("xcode-select", "-p").Run() == nil }

// missingTools is MissingTools with the git stub's path ("" for none) and the check for what it forwards to.
func missingTools(claude, stub string, devTools func() bool) []MissingTool {
	var out []MissingTool
	for _, m := range []struct{ name, tool, fix string }{
		{claude, "claude", "curl -fsSL https://claude.ai/install.sh | bash"}, // Claude Code's native installer
		{"git", "git", "xcode-select --install"},                             // git comes with the command line tools
		{"tmux", "tmux", "brew install tmux"},
	} {
		p, err := exec.LookPath(m.name)             // a path is checked as it is, a name on PATH
		if err != nil || p == stub && !devTools() { // only git can be the stub
			out = append(out, MissingTool{Tool: m.tool, Fix: m.fix})
		}
	}
	return out
}

// Installable is each fix tools.install may run, by its tool: missing_tools and every vendor not installed (codex before an account uses it).
func (e *Env) Installable() map[string]string {
	out := map[string]string{}
	if e.Claude == "" {
		return out
	}
	for _, v := range e.vendors() {
		if !v.Installed {
			out[v.Binary] = v.Fix
		}
	}
	for _, m := range append(MissingTools(e.Claude), e.githubTool()...) {
		out[m.Tool] = m.Fix
	}
	return out
}

// withInstalls puts on each missing tool and each vendor not installed its install window, while tools.install keeps one.
func (e *Env) withInstalls(vendors []VendorStatus, missing []MissingTool) {
	if e.Installs == nil || len(missing) == 0 && !slices.ContainsFunc(vendors, func(v VendorStatus) bool { return !v.Installed }) {
		return
	}
	runs := e.Installs()
	for i := range vendors {
		if r, ok := runs[vendors[i].Binary]; ok && !vendors[i].Installed {
			vendors[i].Install = &r
		}
	}
	for i := range missing {
		if r, ok := runs[missing[i].Tool]; ok {
			missing[i].Install = &r
		}
	}
}

// githubTool is gh as a missing tool, only while a workspace folder has a GitHub remote (the default landing rule opens a pull request
// with it) and no gh is on PATH: a GitLab or no-remote repository is never nagged. Its fix downloads GitHub's own release into the home's
// tools folder, so no Homebrew and no admin password are needed.
func (e *Env) githubTool() []MissingTool {
	if _, err := exec.LookPath("gh"); err == nil || !e.hasGitHubRemote() {
		return nil
	}
	return []MissingTool{{Tool: "gh", Fix: GitHubToolFix(paths.ToolsBin(e.Home))}}
}

// workspaceFolders is every folder of every workspace. A row that cannot be read only leaves its folders out, so the GitHub tool's nag is
// held back, never raised.
func (e *Env) workspaceFolders() []string {
	if e.DB == nil {
		return nil
	}
	rs, err := e.DB.QueryContext(context.Background(), `SELECT folder, added_folders FROM workspaces`)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var folders []string
	for rs.Next() {
		var folder, added string
		if rs.Scan(&folder, &added) != nil {
			break
		}
		var more []string
		_ = json.Unmarshal([]byte(added), &more)
		folders = append(folders, append([]string{folder}, more...)...)
	}
	if rs.Err() != nil {
		return nil
	}
	return folders
}

// hasGitHubRemote is whether any folder of any workspace has a remote on github.com.
func (e *Env) hasGitHubRemote() bool {
	for _, f := range e.workspaceFolders() {
		if f == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		out, err := gitrun.Command(ctx, "-C", f, "remote", "-v").Output()
		cancel()
		if err == nil && onGitHub(string(out)) {
			return true
		}
	}
	return false
}

// ghVersion is the GitHub tool release tools.install downloads; its checksums come from the same release.
const ghVersion = "2.105.0"

// GitHubToolFix is the shell command that installs the GitHub tool into bin: the zip for this Mac's architecture from GitHub's release,
// checked against the release's published checksums before it is unpacked, the binary moved in place, and the folder put on this window's PATH so the proof (gh --version) finds it.
func GitHubToolFix(bin string) string {
	q := "'" + strings.ReplaceAll(bin, "'", `'\''`) + "'"
	base := "https://github.com/cli/cli/releases/download/v" + ghVersion + "/"
	return "v=" + ghVersion + "; a=$(uname -m); [ \"$a\" = arm64 ] || a=amd64; z=gh_${v}_macOS_$a.zip; t=$(mktemp -d) && cd \"$t\" && " +
		"curl -fsSLO " + base + "$z && curl -fsSLO " + base + "gh_${v}_checksums.txt && " +
		"grep -F \"  $z\" gh_${v}_checksums.txt | shasum -a 256 -c - && unzip -q $z && " +
		"mkdir -p " + q + " && cp gh_${v}_macOS_$a/bin/gh " + q + "/gh.new && chmod +x " + q + "/gh.new && mv " + q + "/gh.new " + q + "/gh && cd / && rm -rf \"$t\" && export PATH=\"$PATH\":" + q
}

// onGitHub is whether a `git remote -v` listing has a remote on github.com, over https, git or ssh (url or scp form).
func onGitHub(remotes string) bool {
	for _, line := range strings.Split(remotes, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		address := strings.ToLower(fields[1])
		if _, rest, ok := strings.Cut(address, "://"); ok {
			address = rest
		}
		address = address[strings.Index(address, "@")+1:] // -1 + 1: no user part
		if address == "github.com" || strings.HasPrefix(address, "github.com/") || strings.HasPrefix(address, "github.com:") {
			return true
		}
	}
	return false
}
