package opencode

import (
	"slices"
	"strings"
	"testing"
)

func TestSandboxEnvironKeepsOnlyWhatTheSessionNeeds(t *testing.T) {
	environ := []string{"HOME=/h", "USER=u", "PATH=/bin", "LC_ALL=C", "XDG_DATA_HOME=/d", "HANDLINE_AGENT=a", "HANDLINE_HOME=/hh", "OPENCODE_DISABLE_AUTOUPDATE=1",
		"OPENROUTER_API_KEY=k", "CUSTOM_KEY=c", "AWS_SECRET_ACCESS_KEY=s", "GITHUB_TOKEN=g", "ANTHROPIC_API_KEY=x", "HANDLINE_SECRET=z"}
	kept := sandboxEnviron(environ, `{"model":"openrouter/some","provider":{"p":{"options":{"apiKey":"{env:CUSTOM_KEY}"}}}}`)
	for _, want := range []string{"HOME=/h", "USER=u", "PATH=/bin", "LC_ALL=C", "XDG_DATA_HOME=/d", "HANDLINE_AGENT=a", "HANDLINE_HOME=/hh", "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENROUTER_API_KEY=k", "CUSTOM_KEY=c"} {
		if !slices.Contains(kept, want) {
			t.Fatalf("%s dropped: %v", want, kept)
		}
	}
	for _, entry := range kept {
		if strings.HasPrefix(entry, "AWS_") || strings.HasPrefix(entry, "GITHUB_") || strings.HasPrefix(entry, "ANTHROPIC_") || strings.HasPrefix(entry, "HANDLINE_SECRET") {
			t.Fatalf("%s kept", entry)
		}
	}
	if kept = sandboxEnviron(environ, `{"model":"anthropic/claude"}`); !slices.Contains(kept, "ANTHROPIC_API_KEY=x") {
		t.Fatalf("the provider's own key dropped: %v", kept)
	}
}
