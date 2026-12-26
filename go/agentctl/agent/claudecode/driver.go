// Package claude is the Claude Code vendor as a launch uses it: the
// command line a terminal agent is started with, and the shared settings file that carries Handline's hooks.
package claudecode

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/term"
)

// Driver is the Claude vendor for one program.
type Driver struct{ agent.Host }

var _ agent.Agent = Driver{}

func (Driver) Name() string { return "claude" }

// IsResume is whether the extra arguments resume a session, in any of its three spellings.
func (Driver) IsResume(extra []string) bool {
	for _, x := range extra {
		if x == "--resume" || strings.HasPrefix(x, "--resume=") || x == "-r" {
			return true
		}
	}
	return false
}

func (Driver) ResumeArgv(session string) []string { return []string{"--resume", session} }

// ResumeFile is <configDir>/projects/<project>/<session>.jsonl.
func (Driver) ResumeFile(configDir, session string) string {
	return agent.FindTranscriptPath(configDir, session, filepath.Join("projects", "*", session+".jsonl"), agent.FirstTranscript)
}

// Binary is the claude on PATH, "" when there is none.
// Screen is Claude Code's wording of its screen.
func (Driver) Screen() term.Driver { return Screen{} }

// ScreenFor is the screen driver for any handle: every terminal agent here runs Claude Code. It is the lookup term.New takes.
func ScreenFor(string) term.Driver { return Screen{} }

var _ term.Driver = Screen{}

func (Driver) Binary() string {
	p, err := exec.LookPath("claude")
	if err != nil {
		return ""
	}
	return p
}

func (d Driver) Hooks() agent.Hooks { return Hooks(d) }

func (Driver) AutoModeArgv() []string { return []string{"--permission-mode", "auto"} }

func (Driver) PermissionModeArgv(mode string) []string {
	switch mode {
	case "default", "acceptEdits", "plan":
		return []string{"--permission-mode", mode}
	}
	return nil
}

// LaunchEnv turns off, when asked, the reminder Claude Code adds after five turns with no text; unset leaves Claude Code's own choice.
func (Driver) LaunchEnv(o agent.LaunchEnvArgs) map[string]string {
	if o.NoSilenceReminder {
		return map[string]string{"CLAUDE_CODE_SILENT_TURN_REMINDER": "0"}
	}
	return map[string]string{}
}

// PromptArgv ends the options first, so a prompt that starts with a dash is read as the prompt and not as an unknown option.
func (Driver) PromptArgv(prompt string) []string { return []string{"--", prompt} }

var notAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// plainBranch is a branch name a permission rule can carry as it is: nothing in it closes the rule or widens it.
var plainBranch = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)

// TranscriptDir is where the sessions run in worktree are recorded: claude names the folder after the path, every
// character that is not a letter or digit becoming a dash.
func (Driver) TranscriptDir(configDir, worktree string) (string, bool) {
	return filepath.Join(configDir, "projects", notAlnum.ReplaceAllString(worktree, "-")), true
}

// leanTools are the tools a lean prompt leaves out beside the denied ones: no agent calls them, and their schemas are in every request.
var leanTools = []string{"Workflow", "ListAgents"}

// modelLadder is the Claude model families, lowest first, each with the aliases that name it.
var modelLadder = [][]string{{"haiku"}, {"sonnet"}, {"opus"}, {"fable", "mythos"}}

// modelsUpTo lists the aliases of model's family and every family below it, lowest first; nil for a model of no known
// family. An id or a suffixed name counts as its family (claude-opus-5-5, opus[1m]).
func modelsUpTo(model string) []string {
	m := strings.ToLower(model)
	top := -1
	for i, fam := range modelLadder {
		for _, a := range fam {
			if strings.Contains(m, a) {
				top = i
			}
		}
	}
	var out []string
	for _, fam := range modelLadder[:top+1] {
		out = append(out, fam...)
	}
	return out
}

// LaunchArgv is the command line a session starts with. Every setting goes in one --settings object, since a second
// one would replace the first.
func (Driver) LaunchArgv(exe string, o agent.LaunchArgs) []string {
	argv := []string{exe}
	if o.Model != "" {
		argv = append(argv, "--model", o.Model)
	}
	disallowed := o.Disallowed
	if o.LeanPrompt {
		disallowed = strings.Join(append(strings.FieldsFunc(disallowed, func(r rune) bool { return r == ',' }), leanTools...), ",")
	}
	argv = append(argv, "--disallowedTools", disallowed, "--effort", o.Effort)
	if o.Chrome {
		argv = append(argv, "--chrome")
	} else {
		argv = append(argv, "--no-chrome")
	}
	argv = append(argv, o.MCPArgs...)
	for _, d := range o.AddDirs {
		argv = append(argv, "--add-dir", d)
	}
	if o.Preamble != "" {
		argv = append(argv, "--append-system-prompt", o.Preamble)
	}
	settings := NewObject()
	if o.MemoryDir != "" {
		settings.Set("autoMemoryDirectory", o.MemoryDir)
	}
	writable := append(append([]string{}, o.AllowWrite...), o.AddDirs...)
	if o.CacheDir != "" {
		writable = append(writable, o.CacheDir)
	}
	denyWrite := slices.Concat(o.NoWrite, o.NoWriteDirs, o.DenyWrite)
	if len(o.Hide) > 0 || len(denyWrite) > 0 || len(writable) > 0 || len(o.AllowDomains) > 0 {
		fs := NewObject()
		if len(o.Hide) > 0 {
			fs.Set("denyRead", o.Hide)
		}
		if len(denyWrite) > 0 {
			fs.Set("denyWrite", denyWrite)
		}
		if len(writable) > 0 {
			fs.Set("allowWrite", writable) // a working directory is readable; Bash may write it only when it is named here
		}
		sb := NewObject()
		sb.Set("filesystem", fs)
		if len(o.AllowDomains) > 0 {
			net := NewObject()
			net.Set("allowedDomains", o.AllowDomains)
			sb.Set("network", net)
		}
		settings.Set("sandbox", sb)
	}
	// Said either way, so the shared settings never decide it. Off, commands run unsandboxed; the Read/Edit denies below
	// are permissions, not the sandbox, and stay.
	settings.setDefault("sandbox", NewObject()).(*Object).Set("enabled", !o.SandboxOff)
	if o.WeakerNetwork {
		settings.block("sandbox").Set("enableWeakerNetworkIsolation", true)
	}
	if len(o.Excluded) > 0 {
		settings.block("sandbox").Set("excludedCommands", o.Excluded)
	}
	if o.CacheDir != "" {
		env := NewObject()
		for _, kv := range CacheEnv(o.CacheDir) {
			env.Set(kv[0], kv[1])
		}
		settings.Set("env", env)
	}
	// go clean drops the cache every worktree builds from, and their builds fail on files that vanish under them.
	deny := []string{"Bash(go clean:*)"}
	var ask []string
	for _, p := range o.Hide {
		rule := "Read(/" + strings.TrimRight(p, "/") + "/**)" // denyRead binds Bash; the Read tool is a permission
		if slices.Contains(o.AskRead, p) {
			ask = append(ask, rule)
		} else {
			deny = append(deny, rule)
		}
	}
	for _, p := range o.NoWrite {
		deny = append(deny, "Edit(/"+p+")") // Claude Code matches only Edit rules for the file tools, and they cover Write
	}
	for _, p := range o.NoWriteDirs {
		deny = append(deny, "Edit(/"+strings.TrimRight(p, "/")+"/**)")
	}
	allow := append([]string{}, boardCommandRules...)
	for _, p := range o.ReadAllow {
		p = strings.TrimRight(p, "/")
		allow = append(allow, "Read(/"+p+")", "Read(/"+p+"/**)") // a file outside the worktree asks, unless a rule allows it
	}
	allow = append(allow, o.AlwaysAllow...)
	if plainBranch.MatchString(o.LandPush) {
		// By exact text, so --force, another branch or a compound command still asks; the land guard still runs on it.
		allow = append(allow, "Bash(git push origin HEAD:"+o.LandPush+")")
	}
	perms := NewObject()
	if len(allow) > 0 {
		perms.Set("allow", allow)
	}
	if len(ask) > 0 {
		perms.Set("ask", ask)
	}
	perms.Set("deny", deny)
	settings.Set("permissions", perms)
	if len(o.Trusted) > 0 {
		// The classifier reads autoMode from --settings; "$defaults" keeps the built-in entries.
		auto := NewObject()
		auto.Set("environment", append([]string{"$defaults"}, o.Trusted...))
		settings.Set("autoMode", auto)
	}
	if o.LeanPrompt {
		const disableAccountConnectors = true
		settings.Set("disableBundledSkills", true) // the skills that ship with Claude Code; the account's and the workspace's stay
		settings.Set("syncClaudeAiSkills", false)  // the claude.ai skills synced to the account (anthropic-skills:*)
		settings.Set("disableClaudeAiConnectors", disableAccountConnectors)
	}
	if models := modelsUpTo(o.Model); len(models) > 0 {
		// A subagent may run on the agent's own model or a lower one; Claude Code runs a pick above it on the agent's own.
		settings.Set("availableModels", models)
	}
	if settings.Len() > 0 {
		argv = append(argv, "--settings", Dumps(settings, 0, true))
	}
	return argv
}

// cacheVars are the variables the common build tools read their cache folder from, each with its folder in a session's cache folder.
// Cargo and Gradle have one folder for the cache and the person's own settings of the tool, so a sandboxed session has neither.
var cacheVars = [][2]string{
	{"GOCACHE", "go-build"}, {"GOMODCACHE", "go-mod"}, {"GOPATH", "go-path"},
	{"npm_config_cache", "npm"}, {"npm_config_store_dir", "pnpm-store"}, {"npm_config_cache_dir", "pnpm-cache"},
	{"npm_config_state_dir", "pnpm-state"}, {"YARN_GLOBAL_FOLDER", "yarn"}, {"BUN_INSTALL_CACHE_DIR", "bun"}, {"DENO_DIR", "deno"},
	{"PIP_CACHE_DIR", "pip"}, {"UV_CACHE_DIR", "uv"}, {"POETRY_CACHE_DIR", "poetry"},
	{"CARGO_HOME", "cargo"}, {"BUNDLE_USER_CACHE", "bundle"}, {"COMPOSER_CACHE_DIR", "composer"},
	{"GRADLE_USER_HOME", "gradle"}, {"NUGET_PACKAGES", "nuget"}, {"PUB_CACHE", "pub"},
}

// CacheEnv is the build tools' caches of a sandboxed session (cacheVars), in its own folder: a cache the sandbox may write is one an
// unsandboxed build reads from, so the shared ones stay out of its reach.
func CacheEnv(dir string) [][2]string {
	env := make([][2]string, len(cacheVars))
	for i, kv := range cacheVars {
		env[i] = [2]string{kv[0], dir + "/" + kv[1]}
	}
	return env
}

// boardCommandRules let every agent's board-only hl commands run without a classifier request. Each is a narrow prefix: never
// Bash(hl:*), because hl use heavy -- <cmd> runs any command, and a compound command (a && b) still goes to the classifier.
var boardCommandRules = []string{
	"Bash(hl task comment:*)",
	"Bash(hl task done:*)",
	"Bash(hl task handoff:*)",
	"Bash(hl task new:*)",
	"Bash(hl say:*)",
	"Bash(hl progress:*)",
	"Bash(hl propose run:*)",
}
