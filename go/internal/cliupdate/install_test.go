package cliupdate

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

func TestInstallNeedsTheResolvedCLIAndCleansFailure(t *testing.T) {
	tool := agent.Tool{Vendor: "claude", Fix: "install-command"}
	resolved := ""
	resolve := func() string { return resolved }
	run := func(_ context.Context, argv []string) (string, error) {
		if len(argv) != 5 || argv[1] != "-o" || argv[2] != "pipefail" || argv[3] != "-c" || argv[4] != "install-command" {
			t.Fatalf("argv %v", argv)
		}
		return "contact a.person@example.com", nil
	}
	result := Install(context.Background(), tool, resolve, run)
	if !result.Failed || result.Reason != "The installed tool could not be found" || strings.Contains(result.Output, "a.person@example.com") {
		t.Fatalf("result %+v", result)
	}
	result = Install(context.Background(), tool, resolve, func(context.Context, []string) (string, error) {
		resolved = "/opt/bin/claude"
		return "", errors.New("exit status")
	})
	if result.Failed {
		t.Fatalf("resolved after command: %+v", result)
	}
	result = Install(context.Background(), tool, resolve, func(context.Context, []string) (string, error) { t.Fatal("already installed"); return "", nil })
	if result.Failed {
		t.Fatalf("already resolved: %+v", result)
	}
}
