package worktreesetup

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestProposeRunsEachLockfilesInstall(t *testing.T) {
	for lockfile, script := range map[string]string{
		"pnpm-lock.yaml": "pnpm install", "package-lock.json": "npm ci", "yarn.lock": "yarn install", "uv.lock": "uv sync",
		"Gemfile.lock": "bundle install", "go.mod": "",
	} {
		repo := t.TempDir()
		noErr(t, os.WriteFile(filepath.Join(repo, lockfile), nil, 0o644))
		if got := Propose(repo); got.Script != script || len(got.Copy) != 0 {
			t.Errorf("%s: proposed %+v, want script %q and no copy", lockfile, got, script)
		}
	}
	repo := t.TempDir()
	noErr(t, os.WriteFile(filepath.Join(repo, "uv.lock"), nil, 0o644))
	noErr(t, os.WriteFile(filepath.Join(repo, "pnpm-lock.yaml"), nil, 0o644))
	if got := Propose(repo).Script; got != "pnpm install && uv sync" {
		t.Errorf("two lockfiles proposed %q, want both in a fixed order", got)
	}
}

func TestProposeCopiesTheEnvFilesGitIgnores(t *testing.T) {
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	for name, body := range map[string]string{".gitignore": ".env\n.env.local\n", ".env": "A=1", ".env.local": "B=2", ".env.example": "A="} {
		noErr(t, os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644))
	}
	noErr(t, os.Mkdir(filepath.Join(repo, ".envrc.d"), 0o755)) // a folder is no env file
	if got := Propose(repo).Copy; !reflect.DeepEqual(got, []string{".env", ".env.local"}) {
		t.Fatalf("copy %v, want the two ignored env files, not the tracked example", got)
	}
}

// noErr fails the test on err: a fixture that cannot be written tests nothing.
func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
