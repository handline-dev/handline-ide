package cliupdate

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/handline/handline/go/agentctl/agent"
)

// Installable reports the vendor installers this device can run without an interactive terminal.
func Installable() map[string]bool {
	out := map[string]bool{}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return out
	}
	_, shellErr := exec.LookPath("bash")
	_, curlErr := exec.LookPath("curl")
	for _, tool := range agent.Tools() {
		if tool.Vendor == "claude" || tool.Vendor == "codex" {
			out[tool.Vendor] = tool.Fix != "" && shellErr == nil && curlErr == nil
		}
	}
	return out
}

// Install runs the vendor's declared installer and verifies that the daemon can resolve its CLI afterward.
func Install(ctx context.Context, tool agent.Tool, resolve func() string, run Run) Result {
	if run == nil {
		run = execRun
	}
	if filepath.IsAbs(resolve()) {
		return Result{}
	}
	if tool.Fix == "" || (tool.Vendor != "claude" && tool.Vendor != "codex") {
		return Result{Failed: true, Reason: "That tool cannot be installed here"}
	}
	shell, err := exec.LookPath("bash")
	if err != nil {
		return Result{Failed: true, Reason: "The installer needs bash"}
	}
	result := Result{Command: tool.Fix}
	ctx, cancel := context.WithTimeout(ctx, Limit)
	defer cancel()
	output, runErr := run(ctx, []string{shell, "-o", "pipefail", "-c", tool.Fix})
	result.Output = Clean(output)
	if filepath.IsAbs(resolve()) {
		return result
	}
	result.Failed = true
	switch {
	case ctx.Err() != nil:
		result.Reason = "The install took too long"
	case runErr != nil && needsPassword(output):
		result.Reason = "Needs a password"
	case runErr != nil:
		result.Reason = "The install command failed"
	default:
		result.Reason = "The installed tool could not be found"
	}
	return result
}
