package compose

import (
	"strings"
	"testing"
)

// A launch with no report of the runner's CLIs is refused, never built on this machine's binaries.
func TestARunnerLaunchWithNoCLIReportIsRefused(t *testing.T) {
	_, err := (&Lifecycle{}).runnerLaunch("box", "Build Mac", "ann", map[string]any{"cwd": "/work"})
	if err == nil || !strings.Contains(err.Error(), "update Handline on Build Mac") {
		t.Fatalf("launch with no CLI report: %v", err)
	}
}
