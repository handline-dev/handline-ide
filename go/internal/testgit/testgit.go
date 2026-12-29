// Package testgit runs git for test fixtures.
package testgit

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

func Run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out := gitrun.RunTimeout(dir, time.Minute, args...)
	if out.RC != 0 {
		t.Fatalf("git %v: %s", args, out.Stderr)
	}
	return strings.TrimSpace(out.Stdout)
}
