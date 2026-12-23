package opencode

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The command runs under the real profile: it may write its worktree and nothing beside it, and cannot reach the network directly.
func TestSandboxedCommandConfinesTheSession(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); runtime.GOOS != "darwin" || err != nil {
		t.Skip("needs sandbox-exec")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	worktree, home, cache := filepath.Join(root, "wt"), filepath.Join(root, "home"), filepath.Join(root, "cache")
	for _, dir := range []string{worktree, home} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	realHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(realHome, ".sandbox-escape-probe-"+filepath.Base(root))
	t.Cleanup(func() { os.Remove(escape) })
	script := filepath.Join(root, "opencode")
	body := "#!/bin/sh\nif [ \"$1\" = debug ]; then echo '[]'; exit 0; fi\n" +
		"echo ok > \"$OPENCODE_WT/inside\"\necho no > \"$OPENCODE_ESCAPE\" 2>/dev/null; echo $? > \"$OPENCODE_WT/escape_code\"\n" +
		"/usr/bin/curl -s --noproxy '*' -m 3 http://93.184.216.34/ >/dev/null 2>&1; echo $? > \"$OPENCODE_WT/curl_code\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	environ := []string{"HOME=" + home, "PATH=/usr/bin:/bin", "OPENCODE_WT=" + worktree, "OPENCODE_ESCAPE=" + escape}
	command, err := NewSandboxedCommand(script, SandboxLaunch{Worktree: worktree, GitDir: worktree, Cache: cache, Socket: filepath.Join(root, "d.sock")}, "", environ, "{}")
	if err != nil {
		t.Fatal(err)
	}
	defer command.Close()
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(worktree, "inside")); err != nil {
		t.Fatal("the worktree was not writable")
	}
	if _, err := os.Stat(escape); err == nil {
		t.Fatal("wrote outside the worktree")
	}
	if code, err := os.ReadFile(filepath.Join(worktree, "curl_code")); err != nil || string(code) == "0\n" {
		t.Fatalf("the network probe: %q %v", code, err)
	}
}
