package procload

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestConfigInUseChecksTheVendorsConfigPath(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("process environments are not available here")
	}
	dir := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(executable, "-test.run=^TestConfigInUseChild$")
	child.Env = []string{"CODEX_HOME=" + dir, "HANDLINE_CONFIG_USE_CHILD=1"}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	// Give the scanner only the fixture's process, with the vendor executable name.
	bin := t.TempDir()
	ps := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' '%d %d S /fixture/codex'\n", os.Geteuid(), child.Process.Pid)
	if err := os.WriteFile(filepath.Join(bin, "ps"), []byte(ps), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if !ConfigInUse("CODEX_HOME", dir) {
		t.Fatal("a vendor process using the retired path was missed")
	}
	if ConfigInUse("CODEX_HOME", filepath.Join(dir, "other")) {
		t.Fatal("a different login's path was reported as in use")
	}
}

func TestConfigInUseChild(t *testing.T) {
	if os.Getenv("HANDLINE_CONFIG_USE_CHILD") == "1" {
		time.Sleep(30 * time.Second)
	}
}
