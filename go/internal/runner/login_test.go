package runner

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder a login makes for another vendor than claude records it, so the folder's config is looked for where the login put it; one
// that records a vendor already, and a claude one, are left as they are.
func TestALoginFolderKeepsItsVendor(t *testing.T) {
	dir := t.TempDir()
	if err := keepVendor(dir, "codex"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "vendor")); string(b) != "codex\n" {
		t.Fatalf("%q", b)
	}
	if err := keepVendor(dir, "opencode"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "vendor")); string(b) != "codex\n" {
		t.Fatalf("a recorded vendor was changed: %q", b)
	}
	claude := t.TempDir()
	if err := keepVendor(claude, "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(claude, "vendor")); err == nil {
		t.Fatal("a claude folder was given a vendor file")
	}
}
