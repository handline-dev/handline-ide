package projectdir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noGitConfig(t *testing.T) {
	t.Helper()
	empty := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func TestRepoNameIsWhatGitCloneWouldCallTheFolder(t *testing.T) {
	cases := [][2]string{{"https://github.com/o/repo.git", "repo"}, {"git@github.com:o/repo.git", "repo"}, {"https://h/o/repo/", "repo"},
		{"host:repo", "repo"}, {"https://h/", "h"}, {"https://h/.git", ""}}
	for _, c := range cases {
		if got := RepoName(c[0]); got != c[1] {
			t.Errorf("%s: %q, want %q", c[0], got, c[1])
		}
	}
}

func TestCloneSaysNoPasswordAndAsksNothing(t *testing.T) {
	if got := Shown("https://me:tok@github.com/o/r.git"); got != "https://github.com/o/r.git" { // local-ref-ok: a made-up password to take out
		t.Fatal(got)
	}
	if got := Shown("git@github.com:o/r.git"); got != "git@github.com:o/r.git" {
		t.Fatal(got)
	}
	noGitConfig(t)
	t.Setenv("GIT_SSH_COMMAND", "")
	if env := strings.Join(NoPrompts(), "\n"); !strings.Contains(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes") || !strings.Contains(env, "GIT_TERMINAL_PROMPT=0") {
		t.Fatal(env)
	}
	t.Setenv("GIT_SSH_COMMAND", "mine")
	if env := strings.Join(NoPrompts(), "\n"); strings.Contains(env, "GIT_SSH_COMMAND") {
		t.Fatal("the person's own ssh command stands")
	}
}

func TestGitRunsNoCommandAUrlNames(t *testing.T) {
	made := filepath.Join(t.TempDir(), "made")
	ext := "ext::sh -c touch% " + made
	// git itself refuses it too, should a url get past the check
	err := RunGit(t.Context(), "", NoPrompts(), "-c", "protocol.ext.allow=always", "clone", "-q", "--", ext, filepath.Join(t.TempDir(), "c"))
	if err == nil || !strings.Contains(err.Error(), "transport 'ext' not allowed") {
		t.Fatalf("git: %v", err)
	}
	if _, err := os.Stat(made); !os.IsNotExist(err) {
		t.Fatal("the command ran")
	}
	cases := [][2]string{{"https://h/r", "https"}, {"HTTPS://h/r", "https"}, {"git@h:o/r.git", "ssh"}, {"ssh://h/r", "ssh"},
		{"git://h/r", "git"}, {"h:r", "ssh"}, {"/a:b", "file"}, {"ext::x", "ext"}}
	for _, c := range cases {
		if got := Transport(c[0]); got != c[1] {
			t.Errorf("%s: %s, want %s", c[0], got, c[1])
		}
	}
}

func TestCloneableKeepsNoSecretAndNoLocalPlace(t *testing.T) {
	cases := [][2]string{
		{"https://tok:pw@example.com/o/r.git", "https://example.com/o/r.git"},
		{"https://token@example.com/o/r.git", "https://example.com/o/r.git"},
		{"ssh://git:pw@host/o/r.git", "ssh://git@host/o/r.git"},
		{"git@github.com:o/r.git", "git@github.com:o/r.git"},
		{"https://token@example.com:abc/r.git", "https://example.com:abc/r.git"},
		{"https://user:pa%zz@example.com/r.git", "https://example.com/r.git"},
		{"https://example.com/o/r.git", "https://example.com/o/r.git"},
		{"/srv/repo", ""}, {"file:///srv/r.git", ""}, {"../r", ""}, {"", ""},
	}
	for _, c := range cases {
		if got := Cloneable(c[0]); got != c[1] {
			t.Errorf("%s: %q, want %q", c[0], got, c[1])
		}
	}
}
