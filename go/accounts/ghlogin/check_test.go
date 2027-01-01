package ghlogin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGitHubCheckNeedsAnHTTPAnswerFromGitHub(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ncat \"$HOME/response\"\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ output, want string }{
		{"HTTP/2.0 200 OK\nX-GitHub-Request-Id: id\n\n{\"id\":1,\"login\":\"one\"}", "taken"},
		{"HTTP/2.0 401 Unauthorized\nX-GitHub-Request-Id: id\n\n{}", "refused"},
		{"HTTP/2.0 401 Unauthorized\n\n{}", ""},
		{"HTTP/2.0 403 Forbidden\nX-GitHub-Request-Id: id\n\n{}", ""},
		{"HTTP/2.0 500 Error\nX-GitHub-Request-Id: id\n\n{}", ""},
		{"network unavailable", ""},
	} {
		if err := os.WriteFile(filepath.Join(home, "response"), []byte(test.output), 0o600); err != nil {
			t.Fatal(err)
		}
		got, _ := checkAccount(context.Background(), bin, home)
		if got != test.want {
			t.Errorf("%q: %q, want %q", test.output, got, test.want)
		}
	}
}

func TestAccountCommandCannotStartKeychainHelper(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the Keychain helper is specific to macOS")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "gh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n/usr/bin/security help >/dev/null 2>&1\nexit $?\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := accountCommand(context.Background(), bin).Run(); err == nil {
		t.Fatal("Keychain helper started inside the account check")
	}
}
