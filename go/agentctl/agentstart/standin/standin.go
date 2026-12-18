// Package standin puts a stand-in helper in use for a test: a script that writes each command it is asked to start, a line each,
// and runs it.
package standin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/agentstart"
)

// Use puts a stand-in helper in use until the test ends and is the file it writes the commands it started to.
func Use(t testing.TB) (started string) {
	t.Helper()
	carried, home := t.TempDir(), t.TempDir()
	started = filepath.Join(t.TempDir(), "started")
	app := filepath.Join(carried, agentstart.Bundle, "Contents")
	if err := os.MkdirAll(filepath.Join(app, "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := "<plist><dict><key>CFBundleVersion</key><string>test</string></dict></plist>"
	// as the helper does, a command it cannot find is its own failure, told on a line of its own
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + started + "'\n" +
		"command -v \"$1\" >/dev/null || { echo \"agent-start: $1: No such file or directory\" >&2; exit 127; }\nexec \"$@\"\n"
	if err := os.WriteFile(filepath.Join(app, "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "MacOS", "agent-start"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if at, err := agentstart.Use(carried, home); at == "" || err != nil {
		t.Fatalf("the stand-in helper is not in use: %q %v", at, err)
	}
	t.Cleanup(agentstart.Stop)
	return started
}
