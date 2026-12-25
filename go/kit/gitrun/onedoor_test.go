package gitrun

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agentstart/standin"
)

// Git that daemon code starts any other way than Command runs a repository's hooks and filters under the app's own name for macOS.
// hl's own git runs in an agent's terminal, under the helper already; testfiles and livetest are tests' helpers.
func TestDaemonCodeStartsGitOnlyThroughCommand(t *testing.T) {
	top := filepath.Join("..", "..")
	skip := []string{"cmd/hl/", "kit/gitrun/", "kit/testfiles/", "accounts/livetest/"}
	direct := regexp.MustCompile(`exec\.Command(Context)?\([^"\n]*"(/[^"]*/)?git[" ]`)
	var found []string
	err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(top, p)
		for _, s := range skip {
			if strings.HasPrefix(filepath.ToSlash(rel), s) {
				return nil
			}
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if direct.MatchString(line) {
				found = append(found, rel+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("git started around gitrun.Command:\n%s", strings.Join(found, "\n"))
	}
}

func TestGitStartsThroughTheAgentHelper(t *testing.T) {
	started := standin.Use(t)
	if r := Run(t.TempDir(), "--version"); r.RC != 0 || !strings.HasPrefix(r.Stdout, "git version") {
		t.Fatalf("%+v", r)
	}
	if b, _ := os.ReadFile(started); string(b) != "git -c core.fsmonitor=false --version\n" {
		t.Fatalf("started %q", b)
	}
}

func TestAGitTheHelperCouldNotStartIsNoAnswerOfGits(t *testing.T) {
	standin.Use(t)
	t.Setenv("PATH", t.TempDir())
	if r := Run(t.TempDir(), "--version"); r.RC != -1 {
		t.Fatalf("no git: %+v", r)
	}
}
