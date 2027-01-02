// Package agent is what the daemon asks of an agent CLI (Claude Code, later opencode): the interface and its shared types. The
// implementations are in the packages below it; the packages that start sessions import this one and never an implementation.
package agent

import "github.com/handline/handline/go/agentctl/term"

// Agent is one agent CLI as the daemon starts it: its binary, the line that launches a session and the hooks that report its state. The
// terminal it runs in is term.Backend's.
type Agent interface {
	Account
	IsResume(extra []string) bool
	// ResumeArgv is this CLI's spelling of resuming session, which a launch is asked for as --resume <session>.
	ResumeArgv(session string) []string
	// ResumeFile is the file under configDir a resume of session reads, "" when it is not there.
	ResumeFile(configDir, session string) string
	Binary() string
	// Screen is how this agent CLI's screen is read and answered: its wording, for the terminal code that knows how to read and press.
	Screen() term.Driver
	// Hooks is the vendor's state hooks, nil when it has none.
	Hooks() Hooks
	AutoModeArgv() []string
	PermissionModeArgv(mode string) []string
	LaunchArgv(exe string, o LaunchArgs) []string
	LaunchEnv(o LaunchEnvArgs) map[string]string
	PromptArgv(prompt string) []string
	// TranscriptDir is where a session in worktree keeps its transcripts under a config directory.
	TranscriptDir(configDir, worktree string) (string, bool)
	// Deliver is the port that gets messages into this CLI's sessions. A CLI with no inbox may type a message into its terminal, but it
	// settles that as unknown (written, the sender told it may have arrived), never as delivered: typing cannot be confirmed.
	Deliver(env DeliverEnv) Port
}

// AlwaysSandboxed reports whether a runtime requires isolation regardless of the agent setting.
func AlwaysSandboxed(driver Agent) bool {
	required, ok := driver.(interface{ AlwaysSandboxed() bool })
	return ok && required.AlwaysSandboxed()
}

// SandboxRefusal is why a runtime's binary cannot hold the sandbox, "" when it can. reported is the version said by the machine that
// runs it; nil reads it on this one.
func SandboxRefusal(driver Agent, exe string, reported *string) string {
	checker, ok := driver.(interface {
		SandboxRefusal(exe string, reported *string) string
	})
	if !ok {
		return ""
	}
	return checker.SandboxRefusal(exe, reported)
}

// LaunchEnvArgs are what a vendor's launch environment is built from.
type LaunchEnvArgs struct {
	// NoSilenceReminder: the CLI does not remind the model, after turns with no text, to tell the person what it is doing; nobody reads
	// the terminal.
	NoSilenceReminder bool
	Disallowed        []string
}

// LaunchArgs are what a vendor's launch line is built from.
type LaunchArgs struct {
	// Cwd is the worktree the session starts in.
	Cwd    string
	GitDir string
	// BinaryVersion is the version reported by the machine that will run the binary. Nil asks the local driver to check.
	BinaryVersion             *string
	Model, Effort, Disallowed string
	MCPArgs                   []string
	Preamble                  string
	// DenyWrite is folders a sandboxed session's commands may not write, beside NoWrite's files; its file tools are kept out by Hide.
	Hide, NoWrite, DenyWrite []string
	MemoryDir                string
	Trusted                  []string // nil: not asked for
	Chrome                   bool
	SandboxOff               bool
	// NoWriteDirs is folders neither its commands nor its file tools may write.
	NoWriteDirs []string
	// ReadAllow are files and folders the session may read with its file tools without asking: the attachments folder.
	ReadAllow []string
	// AlwaysAllow are the tool rules (Tool(content)) the founder always allows the agent: its session starts with them allowed.
	AlwaysAllow []string
	// LandPush is the default branch of the repository the session starts in, for the workspace's land_by agent: it may run
	// `git push origin HEAD:<LandPush>` without asking. "" for anyone else.
	LandPush string
	// AskRead is the part of Hide whose Read tool asks the founder instead of refusing; Bash is refused all of Hide.
	AskRead []string
	// AllowWrite and AllowDomains are what a sandboxed session may write beyond its worktrees and reach on the network.
	AllowWrite, AllowDomains []string
	// CacheDir is a sandboxed session's own build caches (claude.CacheEnv), which it may write too.
	CacheDir string
	// AddDirs are the other folders of the agent's workspace, which the session gets beside its own (--add-dir), to read and write.
	AddDirs []string
	// WeakerNetwork (the macOS certificate check) and Excluded (commands run outside the sandbox) are what the founder allowed the
	// agent's sandboxed sessions (team.SandboxAllowances).
	WeakerNetwork bool
	Excluded      []string
	// LeanPrompt: the session leaves out of its fixed prompt the tools and skills no agent uses; which they are is the vendor's.
	LeanPrompt bool
}

// Hooks is a vendor's state hooks, which launch keeps current.
type Hooks interface {
	EnsureShared() error
	// Missing is whether a wanted event is not installed.
	Missing() bool
	Install(exe string) error
	AllowHomeSocket() error
}
