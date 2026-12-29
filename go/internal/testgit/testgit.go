// Package testgit runs git for test fixtures.
package testgit

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// Run commits as a test identity: a machine such as a CI runner has none configured.
func Run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out := gitrun.RunTimeout(dir, time.Minute, append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out.RC != 0 {
		t.Fatalf("git %v: %s", args, out.Stderr)
	}
	return strings.TrimSpace(out.Stdout)
}
