package agent

import (
	"context"
	"os/exec"
	"sort"
	"sync"
	"time"
)

// Account is what an agent CLI decides about an account of its own: where its config and credential live and how a login is told.
type Account interface {
	Name() string
	// ConfigDirName is the folder under an account that ConfigDirEnv names.
	ConfigDirName() string
	// ConfigDirEnv is the variable that moves the credential.
	ConfigDirEnv() string
	// LoginArgv is the command a human runs to log in.
	LoginArgv() []string
	// LogoutArgv is the CLI's own logout, run with ConfigDirEnv set: it removes the credential, Handline never touches it.
	LogoutArgv() []string
	// WebLoginArgv is the command the daemon runs for a login the web page drives, with no terminal; ok is false for a CLI with none.
	WebLoginArgv() (argv []string, ok bool)
	// CredentialPresent is whether the config dir holds a login; known is false when this process cannot tell (a sandboxed one
	// cannot see the keychain).
	CredentialPresent(configDir string) (present, known bool)
	// CredentialModified is when the credential last changed, as epoch seconds, never its content; nil when it cannot be told.
	CredentialModified(configDir string) *float64
}

// Sharable is an Account whose login is one file another config dir can link to (codex's auth.json); a CLI whose login is keyed by
// its config dir (claude's keychain entry) is not one.
type Sharable interface {
	CredentialFile() string
}

// SessionRecords is an Account whose CLI keeps the record of each running session, <pid>.json with its cwd, sessionId, status and
// updatedAt (ms), in a folder of its config dir other than "sessions", where Claude Code keeps its own.
type SessionRecords interface {
	SessionRecordsDir() string
}

// DeviceCodeLogin is an Account whose web login prints a one-time code after its URL for the person to type there, and takes nothing
// back: the login ends when the CLI exits.
type DeviceCodeLogin interface {
	DeviceCodeLogin() bool
}

// BrowserLogin is an Account whose web login opens its own sign-in page in the browser of the machine it runs on, a page that returns
// to the CLI on localhost and ends the login with no code; the URL it prints is the fallback page, which gives a code to bring back.
type BrowserLogin interface {
	WebLoginOpensBrowser() bool
}

var (
	accountsMu sync.Mutex
	accounts   = map[string]Account{}
)

// Register makes a CLI's account facts findable by its name; each implementation does so as it loads.
func Register(a Account) {
	accountsMu.Lock()
	accounts[a.Name()] = a
	accountsMu.Unlock()
}

// Lookup is the account facts of the CLI named name.
func Lookup(name string) (Account, bool) {
	accountsMu.Lock()
	defer accountsMu.Unlock()
	a, ok := accounts[name]
	return a, ok
}

// Names is the registered CLIs, sorted.
func Names() []string {
	accountsMu.Lock()
	defer accountsMu.Unlock()
	out := make([]string, 0, len(accounts))
	for n := range accounts {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Tool is a vendor's CLI as the install check and an update read it: the command looked up on PATH, the shell command that installs it, the
// npm package it is published as, the folders under the user's home its own installer puts the command in (InstallDirs) or keeps the
// files the command links to (DataDirs), and the arguments of its own command for updating itself. Nothing else about how it was installed is the vendor's to say: the way is read from where its binary is.
type Tool struct {
	Vendor, Command, Fix string
	NpmPackage           string
	InstallDirs          []string
	DataDirs             []string
	Update               []string
}

var tools = map[string]Tool{} // under accountsMu

// RegisterTool makes a vendor's CLI one the install check lists; each vendor a founder may pick does so as it loads.
func RegisterTool(t Tool) {
	accountsMu.Lock()
	tools[t.Vendor] = t
	accountsMu.Unlock()
}

// Tools is the registered vendors' CLIs, by vendor.
func Tools() []Tool {
	accountsMu.Lock()
	defer accountsMu.Unlock()
	out := make([]Tool, 0, len(tools))
	for _, t := range tools {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Vendor < out[j].Vendor })
	return out
}

// Run is a subprocess's exit code (-1 when it could not run) and output (stdout, then a failed run's stderr), with a limit. env nil is
// this process's.
func Run(limit time.Duration, env []string, argv ...string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = RunDir()
	if env != nil {
		cmd.Env = env
	}
	out, err := cmd.Output()
	if err == nil {
		return 0, string(out)
	}
	if ee, ok := err.(*exec.ExitError); ok && ctx.Err() == nil {
		return ee.ExitCode(), string(out) + string(ee.Stderr)
	}
	return -1, string(out)
}

var (
	agentsMu sync.Mutex
	agents   = map[string]func(Host) Agent{}
)

// RegisterAgent makes a CLI's launchable Agent findable by its name; each implementation does so as it loads.
func RegisterAgent(name string, make func(Host) Agent) {
	agentsMu.Lock()
	agents[name] = make
	agentsMu.Unlock()
}

// New is the Agent of the CLI named vendor for the program h; ok is false when that CLI cannot be launched.
func New(vendor string, h Host) (Agent, bool) {
	agentsMu.Lock()
	make, ok := agents[vendor]
	agentsMu.Unlock()
	if !ok {
		return nil, false
	}
	return make(h), true
}
