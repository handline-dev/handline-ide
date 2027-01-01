package runner

import (
	"os"
	"path/filepath"
	"testing"

	_ "github.com/handline/handline/go/agentctl/agent/vendors"
)

func TestRunnerInstallsAndResolvesItsCLI(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	script := "#!/bin/sh\nprintf '#!/bin/sh\\necho 1.2.3\\n' > '" + filepath.Join(bin, "claude") + "'\nchmod +x '" + filepath.Join(bin, "claude") + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "bash"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{AccountsHome: t.TempDir(), Log: t.Logf}, stop: make(chan struct{}), beatNow: make(chan struct{}, 1)}
	got, err := r.serve("runner.cli.install", map[string]any{"vendor": "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if result := got.(map[string]any); result["failed"] != false {
		t.Fatalf("install: %v", result)
	}
	if _, err := os.Stat(filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
}
