package opencode

import (
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/term"
)

// Driver launches an opencode ACP session under the Handline bridge.
type Driver struct {
	Account
	agent.Host
}

func (Driver) AlwaysSandboxed() bool { return true }

func init() {
	agent.RegisterAgent("opencode", func(host agent.Host) agent.Agent { return Driver{Host: host} })
}

func (Driver) Binary() string                                  { path, _ := exec.LookPath("opencode"); return path }
func (Driver) IsResume(extra []string) bool                    { return len(extra) >= 2 && extra[0] == "--resume" }
func (Driver) ResumeArgv(session string) []string              { return []string{"--resume", session} }
func (Driver) ResumeFile(string, string) string                { return "" }
func (Driver) Screen() term.Driver                             { return nil }
func (Driver) Hooks() agent.Hooks                              { return nil }
func (Driver) AutoModeArgv() []string                          { return nil }
func (Driver) PermissionModeArgv(string) []string              { return nil }
func (Driver) LaunchEnv(agent.LaunchEnvArgs) map[string]string { return nil }
func (Driver) PromptArgv(prompt string) []string               { return []string{"--", prompt} }
func (Driver) TranscriptDir(string, string) (string, bool)     { return "", false }
func (Driver) Deliver(agent.DeliverEnv) agent.Port             { return noTerminalPort{} }

type noTerminalPort struct{}

func (noTerminalPort) Structured(string) bool { return true }
func (noTerminalPort) Live(string) bool       { return false }
func (noTerminalPort) Send(string, string, string, delivery.Delivery) (delivery.Receipt, error) {
	return delivery.Receipt{}, agent.ErrNoSession
}
func (noTerminalPort) Withdraw(string, string) (delivery.Receipt, bool, error) {
	return delivery.Receipt{}, false, agent.ErrNoSession
}
func (noTerminalPort) Promote(string, string) (delivery.Receipt, error) {
	return delivery.Receipt{}, agent.ErrNoSession
}

func (driver Driver) LaunchArgv(exe string, options agent.LaunchArgs) []string {
	bash := map[string]string{"*": "ask"}
	for _, rule := range options.AlwaysAllow {
		if pattern, ok := strings.CutPrefix(rule, "Bash("); ok && strings.HasSuffix(pattern, ":*)") {
			command := strings.TrimSuffix(pattern, ":*)")
			bash[command] = "allow"
			bash[command+" *"] = "allow"
		}
	}
	if options.LandPush != "" && !strings.ContainsAny(options.LandPush, " *?[]()\\\n\r\t") {
		bash["git push origin HEAD:"+options.LandPush] = "allow"
	}
	permissions := map[string]any{"bash": bash, "edit": "allow", "question": "deny", "webfetch": "deny"}
	for _, denied := range strings.Split(options.Disallowed, ",") {
		if denied = strings.TrimSpace(denied); denied != "" {
			permissions[strings.ToLower(denied)] = "deny"
		}
	}
	config := map[string]any{"permission": permissions}
	if options.Model != "" {
		config["model"] = options.Model
	}
	encoded, _ := json.Marshal(config)
	sandbox, _ := json.Marshal(SandboxLaunch{Worktree: options.Cwd, GitDir: options.GitDir, Cache: options.CacheDir, Socket: driver.Socket, Model: options.Model,
		ReadAllow: options.ReadAllow, AddDirs: options.AddDirs, AllowWrite: options.AllowWrite, AllowDomains: options.AllowDomains})
	command := "hl"
	if len(driver.Commands) > 0 {
		command = driver.Commands[0]
	}
	return []string{command, "opencode-chat", "--exe=" + exe, "--config=" + string(encoded), "--preamble=" + options.Preamble, "--sandbox=" + string(sandbox)}
}

func (Driver) ChatArgv(argv []string) []string { return argv }
