package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHlExeFallsBackToLocalBinWithoutPath(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(bin, "hl")
	if err := os.WriteFile(want, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HANDLINE_BIN", "")
	if got := HlExe(); got != want {
		t.Fatalf("HlExe() = %q, want %q", got, want)
	}
}
